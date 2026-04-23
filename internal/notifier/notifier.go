package notifier

import (
	"context"
	"fmt"

	"github.com/Falcon50012/delayed-notifier/internal/model"
)

type Notifier interface {
	Send(ctx context.Context, n *model.Notification) error
}

type Registry struct {
	notifiers map[string]Notifier
}

func NewRegistry() *Registry {
	return &Registry{notifiers: make(map[string]Notifier)}
}

func (r *Registry) Register(channel string, n Notifier) {
	r.notifiers[channel] = n
}

func (r *Registry) Get(channel string) (Notifier, error) {
	n, ok := r.notifiers[channel]
	if !ok {
		return nil, fmt.Errorf("%w: %s", model.ErrUnknownChannel, channel)
	}
	return n, nil
}
