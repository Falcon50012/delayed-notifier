package cache

import (
	"context"
	"encoding/json"
	"time"

	wbredis "github.com/wb-go/wbf/redis"
	"github.com/wb-go/wbf/retry"

	"github.com/Falcon50012/delayed-notifier/internal/model"
)

const ttl = 24 * time.Hour

type redisClient interface {
	GetWithRetry(ctx context.Context, strategy retry.Strategy, key string) (string, error)
	SetWithExpirationAndRetry(ctx context.Context, strategy retry.Strategy, key string, value any, expiration time.Duration) error
}

type Redis struct {
	client redisClient
	strat  retry.Strategy
}

func NewRedis(addr string) (*Redis, error) {
	client, err := wbredis.Connect(wbredis.Options{
		Address: addr,
	})
	if err != nil {
		return nil, err
	}
	return &Redis{
		client: client,
		strat:  retry.Strategy{Attempts: 3, Delay: 100 * time.Millisecond, Backoff: 2},
	}, nil
}

func (r *Redis) Set(ctx context.Context, n *model.Notification) error {
	data, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return r.client.SetWithExpirationAndRetry(ctx, r.strat, key(n.ID), string(data), ttl)
}

func (r *Redis) Get(ctx context.Context, id string) (*model.Notification, error) {
	val, err := r.client.GetWithRetry(ctx, r.strat, key(id))
	if err != nil {
		return nil, err
	}
	if val == "" {
		return nil, model.ErrNotFound
	}

	var n model.Notification
	if err := json.Unmarshal([]byte(val), &n); err != nil {
		return nil, err
	}
	return &n, nil
}

func key(id string) string {
	return "notif:" + id
}
