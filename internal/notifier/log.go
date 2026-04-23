package notifier

import (
	"context"

	"github.com/wb-go/wbf/zlog"

	"github.com/Falcon50012/delayed-notifier/internal/model"
)

type LogNotifier struct{}

func NewLogNotifier() *LogNotifier { return &LogNotifier{} }

func (l *LogNotifier) Send(_ context.Context, n *model.Notification) error {
	zlog.Logger.Info().
		Str("channel", "log").
		Str("id", n.ID).
		Str("recipient", n.Recipient).
		Str("subject", n.Subject).
		Str("message", n.Message).
		Msgf("[NOTIFY] log notification sent message: %s", n.Message)
	return nil
}
