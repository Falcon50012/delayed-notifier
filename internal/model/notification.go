package model

import (
	"regexp"
	"strings"
	"time"
)

const (
	maxRecipientLen = 255
	maxSubjectLen   = 500
	maxMessageLen   = 10000
)

var telegramRecipientPattern = regexp.MustCompile(`^-?\d+$`)

type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusDelivering Status = "delivering"
	StatusSent       Status = "sent"
	StatusFailed     Status = "failed"
	StatusCancelled  Status = "cancelled"
)

type Channel string

const (
	ChannelLog      Channel = "log"
	ChannelTelegram Channel = "telegram"
)

type Notification struct {
	ID              string     `json:"id"`
	Channel         Channel    `json:"channel"`
	Recipient       string     `json:"recipient"`
	Subject         string     `json:"subject,omitempty"`
	Message         string     `json:"message"`
	ScheduledAt     time.Time  `json:"scheduled_at"`
	Status          Status     `json:"status"`
	Attempts        int        `json:"attempts"`
	MaxAttempts     int        `json:"max_attempts"`
	ErrorMsg        string     `json:"error,omitempty"`
	NextRetryAt     *time.Time `json:"next_retry_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ProcessingToken string     `json:"-"`
}

type CreateRequest struct {
	Channel     Channel   `json:"channel"`
	Recipient   string    `json:"recipient"`
	Subject     string    `json:"subject"`
	Message     string    `json:"message"`
	ScheduledAt time.Time `json:"scheduled_at"`
	MaxAttempts int       `json:"max_attempts"`
}

func (r *CreateRequest) Validate() error {
	if r.Recipient == "" {
		return ErrMissingRecipient
	}
	if r.Message == "" {
		return ErrMissingMessage
	}
	if len(r.Recipient) > maxRecipientLen {
		return ErrRecipientTooLong
	}
	if len(r.Subject) > maxSubjectLen {
		return ErrSubjectTooLong
	}
	if len(r.Message) > maxMessageLen {
		return ErrMessageTooLarge
	}
	if strings.ContainsAny(r.Recipient, "\r\n") || strings.ContainsAny(r.Subject, "\r\n") {
		return ErrInvalidRecipient
	}
	if r.ScheduledAt.IsZero() {
		return ErrMissingScheduledAt
	}
	if r.ScheduledAt.Before(time.Now()) {
		return ErrPastScheduledAt
	}
	switch r.Channel {
	case ChannelLog, ChannelTelegram:
	case "":
		r.Channel = ChannelLog
	default:
		return ErrInvalidChannel
	}
	if r.MaxAttempts <= 0 {
		r.MaxAttempts = 5
	}
	switch r.Channel {
	case ChannelTelegram:
		if !telegramRecipientPattern.MatchString(r.Recipient) {
			return ErrInvalidRecipient
		}
	}
	return nil
}
