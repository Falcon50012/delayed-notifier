package worker

import (
	"context"
	"errors"
	"math"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/wb-go/wbf/rabbitmq"
	"github.com/wb-go/wbf/zlog"

	"github.com/Falcon50012/delayed-notifier/internal/cache"
	"github.com/Falcon50012/delayed-notifier/internal/model"
	"github.com/Falcon50012/delayed-notifier/internal/notifier"
	"github.com/Falcon50012/delayed-notifier/internal/queue"
	"github.com/Falcon50012/delayed-notifier/internal/storage"
)

const (
	baseDelay = 30 * time.Second
	maxDelay  = time.Hour
)

type Worker struct {
	store     *storage.Postgres
	cache     *cache.Redis
	consumer  *rabbitmq.Consumer
	notifiers *notifier.Registry
}

func New(
	store *storage.Postgres,
	c *cache.Redis,
	client *rabbitmq.RabbitClient,
	notifiers *notifier.Registry,
) *Worker {
	w := &Worker{
		store:     store,
		cache:     c,
		notifiers: notifiers,
	}

	cfg := rabbitmq.ConsumerConfig{
		Queue:         queue.QueueName,
		PrefetchCount: 1,
		Workers:       1,
	}

	w.consumer = rabbitmq.NewConsumer(client, cfg, w.handleDelivery)
	return w
}

func (w *Worker) Run(ctx context.Context) {
	zlog.Logger.Info().Msg("[worker] started")
	if err := w.consumer.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
		zlog.Logger.Error().Err(err).Msg("[worker] consumer error")
	}
	zlog.Logger.Info().Msg("[worker] stopped")
}

func (w *Worker) handleDelivery(ctx context.Context, d amqp.Delivery) error {
	msg, err := decodeMessageCompat(d.Body)
	if err != nil {
		zlog.Logger.Error().Err(err).Msg("[worker] invalid message payload")
		return nil
	}
	if err := w.process(ctx, msg.ID, msg.Token); err != nil {
		zlog.Logger.Error().Err(err).Str("id", msg.ID).Msg("[worker] process error — nack")
		return err
	}
	return nil
}

func (w *Worker) process(ctx context.Context, id, token string) error {
	if token == "" {
		zlog.Logger.Warn().Str("id", id).Msg("[worker] skip legacy message without token")
		return nil
	}

	n, err := w.store.StartDelivery(ctx, id, token)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			zlog.Logger.Warn().Str("id", id).Msg("[worker] notification already claimed or not found, skipping")
			return nil
		}
		return err
	}

	sender, err := w.notifiers.Get(string(n.Channel))
	if err != nil {
		if errors.Is(err, model.ErrUnknownChannel) {
			return w.markFailed(ctx, n, err)
		}
		return w.handleFailure(ctx, n, err)
	}

	if sendErr := sender.Send(ctx, n); sendErr != nil {
		return w.handleFailure(ctx, n, sendErr)
	}

	now := time.Now().UTC()

	if err := w.store.MarkSent(ctx, n.ID, token, now); err != nil {
		return err
	}
	n.Status = model.StatusSent
	n.UpdatedAt = now
	n.NextRetryAt = nil
	n.ErrorMsg = ""
	n.ProcessingToken = ""
	_ = w.cache.Set(ctx, n)
	zlog.Logger.Info().Str("id", id).Str("channel", string(n.Channel)).Msg("[worker] sent")
	return nil
}

func (w *Worker) markFailed(ctx context.Context, n *model.Notification, cause error) error {
	n.Attempts++
	n.ErrorMsg = cause.Error()
	n.Status = model.StatusFailed
	n.NextRetryAt = nil
	n.UpdatedAt = time.Now().UTC()
	zlog.Logger.Error().Err(cause).Str("id", n.ID).Msg("[worker] permanently failed")

	if err := w.store.MarkFailed(ctx, n, n.ProcessingToken); err != nil {
		return err
	}
	n.ProcessingToken = ""
	_ = w.cache.Set(ctx, n)
	return nil
}

func (w *Worker) handleFailure(ctx context.Context, n *model.Notification, sendErr error) error {
	n.Attempts++
	n.ErrorMsg = sendErr.Error()
	now := time.Now().UTC()
	token := n.ProcessingToken

	if n.Attempts >= n.MaxAttempts {
		n.Status = model.StatusFailed
		n.NextRetryAt = nil
		zlog.Logger.Error().Err(sendErr).
			Str("id", n.ID).Int("attempts", n.Attempts).
			Msg("[worker] permanently failed")
	} else {
		delay := retryDelay(n.Attempts)
		t := now.Add(delay)
		n.NextRetryAt = &t
		n.Status = model.StatusPending
		zlog.Logger.Warn().Err(sendErr).
			Str("id", n.ID).Int("attempt", n.Attempts).
			Str("retry_in", delay.String()).
			Msg("[worker] attempt failed, scheduled retry")
	}

	n.UpdatedAt = now

	if n.Status == model.StatusFailed {
		if err := w.store.MarkFailed(ctx, n, token); err != nil {
			return err
		}
		n.ProcessingToken = ""
	} else {
		if err := w.store.ScheduleRetry(ctx, n, token); err != nil {
			return err
		}
		n.ProcessingToken = ""
	}
	_ = w.cache.Set(ctx, n)
	return nil
}

func retryDelay(attempt int) time.Duration {
	d := min(time.Duration(math.Pow(2, float64(attempt-1)))*baseDelay, maxDelay)
	return d
}

func decodeMessageCompat(body []byte) (queue.DeliveryMessage, error) {
	msg, err := queue.DecodeDeliveryMessage(body)
	if err == nil && msg.ID != "" {
		return msg, nil
	}

	return queue.DeliveryMessage{ID: string(body)}, nil
}
