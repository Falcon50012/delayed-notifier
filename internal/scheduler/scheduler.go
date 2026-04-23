package scheduler

import (
	"context"
	"time"

	"github.com/wb-go/wbf/rabbitmq"
	"github.com/wb-go/wbf/retry"
	"github.com/wb-go/wbf/zlog"

	"github.com/Falcon50012/delayed-notifier/internal/model"
	"github.com/Falcon50012/delayed-notifier/internal/queue"
	"github.com/Falcon50012/delayed-notifier/internal/storage"
)

const batchSize = 100

type Scheduler struct {
	store    *storage.Postgres
	pub      *rabbitmq.Publisher
	interval time.Duration
	pubRetry retry.Strategy
}

func New(store *storage.Postgres, client *rabbitmq.RabbitClient, interval time.Duration) *Scheduler {
	pub := rabbitmq.NewPublisher(client, queue.ExchangeName, "text/plain")
	return &Scheduler{
		store:    store,
		pub:      pub,
		interval: interval,
		pubRetry: retry.Strategy{Attempts: 3, Delay: 500 * time.Millisecond, Backoff: 2},
	}
}

func (s *Scheduler) Run(ctx context.Context) {
	zlog.Logger.Info().Str("interval", s.interval.String()).Msg("[scheduler] started")
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	s.tick(ctx)

	for {
		select {
		case <-ctx.Done():
			zlog.Logger.Info().Msg("[scheduler] stopped")
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	notifications, err := s.store.FetchDue(ctx, batchSize)
	if err != nil {
		zlog.Logger.Error().Err(err).Msg("[scheduler] fetch due error")
		return
	}
	if len(notifications) == 0 {
		return
	}

	zlog.Logger.Info().Int("count", len(notifications)).Msg("[scheduler] enqueuing notifications")

	for _, n := range notifications {
		if err := s.publishWithRetry(ctx, n); err != nil {
			zlog.Logger.Error().Err(err).Str("id", n.ID).Msg("[scheduler] failed to enqueue")
			if uerr := s.store.ResetToPendingAfterPublishFailure(ctx, n.ID, n.ProcessingToken, time.Now().UTC()); uerr != nil {
				zlog.Logger.Error().Err(uerr).Str("id", n.ID).Msg("[scheduler] reset status error")
			}
		}
	}
}

func (s *Scheduler) publishWithRetry(ctx context.Context, n *model.Notification) error {
	return retry.DoContext(ctx, s.pubRetry, func() error {
		body, err := queue.EncodeDeliveryMessage(n.ID, n.ProcessingToken)
		if err != nil {
			return err
		}
		return s.pub.Publish(ctx, body, queue.RoutingKey)
	})
}
