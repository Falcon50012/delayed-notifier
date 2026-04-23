package model

import "errors"

var (
	ErrNotFound           = errors.New("notification not found")
	ErrAlreadySent        = errors.New("notification already sent")
	ErrAlreadyCancelled   = errors.New("notification already cancelled")
	ErrAlreadyProcessing  = errors.New("notification is already being processed")
	ErrMissingRecipient   = errors.New("recipient is required")
	ErrMissingMessage     = errors.New("message is required")
	ErrMissingScheduledAt = errors.New("scheduled_at is required")
	ErrPastScheduledAt    = errors.New("scheduled_at must be in the future")
	ErrInvalidChannel     = errors.New("invalid channel: use log or telegram")
	ErrUnknownChannel     = errors.New("no notifier registered for this channel")
	ErrMessageTooLarge    = errors.New("message is too large")
	ErrRecipientTooLong   = errors.New("recipient is too long")
	ErrSubjectTooLong     = errors.New("subject is too long")
	ErrInvalidRecipient   = errors.New("invalid recipient for selected channel")
)
