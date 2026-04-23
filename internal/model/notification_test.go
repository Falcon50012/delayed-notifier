package model_test

import (
	"testing"
	"time"

	"github.com/Falcon50012/delayed-notifier/internal/model"
)

func TestCreateRequest_Validate(t *testing.T) {
	future := time.Now().Add(time.Hour)

	tests := []struct {
		name    string
		req     model.CreateRequest
		wantErr error
	}{
		{
			name: "valid log notification",
			req: model.CreateRequest{
				Channel:     model.ChannelLog,
				Recipient:   "alice",
				Message:     "hello",
				ScheduledAt: future,
				MaxAttempts: 3,
			},
		},
		{
			name: "missing recipient",
			req: model.CreateRequest{
				Channel:     model.ChannelLog,
				Message:     "hello",
				ScheduledAt: future,
			},
			wantErr: model.ErrMissingRecipient,
		},
		{
			name: "missing message",
			req: model.CreateRequest{
				Channel:     model.ChannelLog,
				Recipient:   "alice",
				ScheduledAt: future,
			},
			wantErr: model.ErrMissingMessage,
		},
		{
			name: "missing scheduled_at",
			req: model.CreateRequest{
				Channel:   model.ChannelLog,
				Recipient: "alice",
				Message:   "hello",
			},
			wantErr: model.ErrMissingScheduledAt,
		},
		{
			name: "past scheduled_at",
			req: model.CreateRequest{
				Channel:     model.ChannelLog,
				Recipient:   "alice",
				Message:     "hello",
				ScheduledAt: time.Now().Add(-time.Hour),
			},
			wantErr: model.ErrPastScheduledAt,
		},
		{
			name: "invalid channel",
			req: model.CreateRequest{
				Channel:     "sms",
				Recipient:   "alice",
				Message:     "hello",
				ScheduledAt: future,
			},
			wantErr: model.ErrInvalidChannel,
		},
		{
			name: "invalid telegram recipient",
			req: model.CreateRequest{
				Channel:     model.ChannelTelegram,
				Recipient:   "chat-1",
				Message:     "hello",
				ScheduledAt: future,
			},
			wantErr: model.ErrInvalidRecipient,
		},
		{
			name: "empty channel defaults to log",
			req: model.CreateRequest{
				Recipient:   "alice",
				Message:     "hello",
				ScheduledAt: future,
			},
		},
		{
			name: "zero max_attempts defaults to 5",
			req: model.CreateRequest{
				Channel:     model.ChannelTelegram,
				Recipient:   "123456789",
				Message:     "hello",
				ScheduledAt: future,
				MaxAttempts: 0,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.req
			err := req.Validate()

			if tc.wantErr != nil {
				if err != tc.wantErr {
					t.Errorf("Validate() = %v, want %v", err, tc.wantErr)
				}
				return
			}

			if err != nil {
				t.Errorf("Validate() unexpected error: %v", err)
			}

			if req.Channel == "" {
				t.Error("channel should not be empty after Validate()")
			}
			if req.MaxAttempts <= 0 {
				t.Error("max_attempts should be > 0 after Validate()")
			}
		})
	}
}

func TestNotificationStatus(t *testing.T) {
	statuses := []model.Status{
		model.StatusPending,
		model.StatusProcessing,
		model.StatusDelivering,
		model.StatusSent,
		model.StatusFailed,
		model.StatusCancelled,
	}
	for _, s := range statuses {
		if string(s) == "" {
			t.Errorf("status %q must not be empty", s)
		}
	}
}
