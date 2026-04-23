package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/Falcon50012/delayed-notifier/internal/model"
)

const schema = `
CREATE TABLE IF NOT EXISTS notifications (
    id               VARCHAR(36)  PRIMARY KEY,
    channel          VARCHAR(20)  NOT NULL DEFAULT 'log',
    recipient        VARCHAR(255) NOT NULL,
    subject          VARCHAR(500),
    message          TEXT         NOT NULL,
    scheduled_at     TIMESTAMPTZ  NOT NULL,
    status           VARCHAR(20)  NOT NULL DEFAULT 'pending',
    attempts         INT          NOT NULL DEFAULT 0,
    max_attempts     INT          NOT NULL DEFAULT 5,
    error_msg        TEXT,
    next_retry_at    TIMESTAMPTZ,
    processing_token VARCHAR(36),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

ALTER TABLE notifications
    ADD COLUMN IF NOT EXISTS processing_token VARCHAR(36);

CREATE INDEX IF NOT EXISTS idx_notifications_due
    ON notifications(status, scheduled_at, next_retry_at);
`

type Postgres struct {
	db *sql.DB
}

func NewPostgres(dsn string) (*Postgres, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	return &Postgres{db: db}, nil
}

func (p *Postgres) Migrate() error {
	_, err := p.db.Exec(schema)
	return err
}

func (p *Postgres) Close() error {
	return p.db.Close()
}

func (p *Postgres) Create(ctx context.Context, n *model.Notification) error {
	const q = `
		INSERT INTO notifications
			(id, channel, recipient, subject, message, scheduled_at,
			 status, attempts, max_attempts, error_msg, next_retry_at, processing_token, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`

	_, err := p.db.ExecContext(ctx, q,
		n.ID, string(n.Channel), n.Recipient, nullString(n.Subject), n.Message,
		n.ScheduledAt, string(n.Status), n.Attempts, n.MaxAttempts,
		nullString(n.ErrorMsg), n.NextRetryAt, nullString(n.ProcessingToken), n.CreatedAt, n.UpdatedAt,
	)
	return err
}

func (p *Postgres) GetByID(ctx context.Context, id string) (*model.Notification, error) {
	const q = `
		SELECT id, channel, recipient, subject, message, scheduled_at,
		       status, attempts, max_attempts, error_msg, next_retry_at, processing_token, created_at, updated_at
		FROM notifications WHERE id = $1`

	row := p.db.QueryRowContext(ctx, q, id)
	return scanRow(row)
}

func (p *Postgres) Update(ctx context.Context, n *model.Notification) error {
	const q = `
		UPDATE notifications
		   SET channel=$1, recipient=$2, subject=$3, message=$4, scheduled_at=$5,
		       status=$6, attempts=$7, max_attempts=$8, error_msg=$9,
		       next_retry_at=$10, processing_token=$11, updated_at=$12
		 WHERE id=$13`

	res, err := p.db.ExecContext(ctx, q,
		string(n.Channel), n.Recipient, nullString(n.Subject), n.Message, n.ScheduledAt,
		string(n.Status), n.Attempts, n.MaxAttempts, nullString(n.ErrorMsg),
		n.NextRetryAt, nullString(n.ProcessingToken), n.UpdatedAt, n.ID,
	)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (p *Postgres) Cancel(ctx context.Context, id string) (*model.Notification, error) {
	n, err := p.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	switch n.Status {
	case model.StatusSent:
		return nil, model.ErrAlreadySent
	case model.StatusCancelled:
		return nil, model.ErrAlreadyCancelled
	case model.StatusProcessing, model.StatusDelivering:
		return nil, model.ErrAlreadyProcessing
	}

	now := time.Now().UTC()
	const q = `
		UPDATE notifications
		SET status='cancelled', updated_at=$1
		WHERE id=$2 AND status='pending'`

	res, err := p.db.ExecContext(ctx, q, now, id)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		current, rerr := p.GetByID(ctx, id)
		if rerr != nil {
			return nil, rerr
		}
		switch current.Status {
		case model.StatusSent:
			return nil, model.ErrAlreadySent
		case model.StatusCancelled:
			return nil, model.ErrAlreadyCancelled
		case model.StatusProcessing, model.StatusDelivering:
			return nil, model.ErrAlreadyProcessing
		default:
			return nil, model.ErrNotFound
		}
	}
	n.Status = model.StatusCancelled
	n.UpdatedAt = now
	return n, nil
}

func (p *Postgres) FetchDue(ctx context.Context, limit int) ([]*model.Notification, error) {
	now := time.Now().UTC()

	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch due begin tx: %w", err)
	}
	defer tx.Rollback()

	const selectQ = `
		SELECT id, channel, recipient, subject, message, scheduled_at,
		       status, attempts, max_attempts, error_msg, next_retry_at, processing_token, created_at, updated_at
		FROM notifications
		WHERE id IN (
			SELECT id FROM notifications
			WHERE status = 'pending'
			  AND scheduled_at <= $1
			  AND (next_retry_at IS NULL OR next_retry_at <= $2)
			ORDER BY scheduled_at
			LIMIT $3
			FOR UPDATE SKIP LOCKED
		)`

	rows, err := tx.QueryContext(ctx, selectQ, now, now, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch due select: %w", err)
	}
	defer rows.Close()

	var out []*model.Notification
	for rows.Next() {
		n, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		n.Status = model.StatusProcessing
		n.UpdatedAt = now
		n.ProcessingToken = uuid.NewString()
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	const claimQ = `
		UPDATE notifications
		SET status='processing', processing_token=$1, updated_at=$2
		WHERE id=$3 AND status='pending'`
	for _, n := range out {
		res, err := tx.ExecContext(ctx, claimQ, n.ProcessingToken, now, n.ID)
		if err != nil {
			return nil, fmt.Errorf("fetch due claim %s: %w", n.ID, err)
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			return nil, fmt.Errorf("fetch due claim %s: lost pending state", n.ID)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("fetch due commit: %w", err)
	}
	return out, nil
}

func (p *Postgres) StartDelivery(ctx context.Context, id, token string) (*model.Notification, error) {
	const q = `
		UPDATE notifications
		SET status='delivering', updated_at=$1
		WHERE id=$2 AND status='processing' AND processing_token=$3
		RETURNING id, channel, recipient, subject, message, scheduled_at,
		          status, attempts, max_attempts, error_msg, next_retry_at, processing_token, created_at, updated_at`

	row := p.db.QueryRowContext(ctx, q, time.Now().UTC(), id, token)
	return scanRow(row)
}

func (p *Postgres) MarkSent(ctx context.Context, id, token string, now time.Time) error {
	const q = `
		UPDATE notifications
		SET status='sent', next_retry_at=NULL, error_msg=NULL, processing_token=NULL, updated_at=$1
		WHERE id=$2 AND status='delivering' AND processing_token=$3`

	res, err := p.db.ExecContext(ctx, q, now, id, token)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (p *Postgres) MarkFailed(ctx context.Context, n *model.Notification, token string) error {
	const q = `
		UPDATE notifications
		SET attempts=$1, error_msg=$2, status='failed', next_retry_at=NULL, processing_token=NULL, updated_at=$3
		WHERE id=$4 AND status='delivering' AND processing_token=$5`

	res, err := p.db.ExecContext(ctx, q, n.Attempts, nullString(n.ErrorMsg), n.UpdatedAt, n.ID, token)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (p *Postgres) ScheduleRetry(ctx context.Context, n *model.Notification, token string) error {
	const q = `
		UPDATE notifications
		SET attempts=$1, error_msg=$2, status='pending', next_retry_at=$3, processing_token=NULL, updated_at=$4
		WHERE id=$5 AND status='delivering' AND processing_token=$6`

	res, err := p.db.ExecContext(ctx, q, n.Attempts, nullString(n.ErrorMsg), n.NextRetryAt, n.UpdatedAt, n.ID, token)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (p *Postgres) ResetToPendingAfterPublishFailure(ctx context.Context, id, token string, now time.Time) error {
	const q = `
		UPDATE notifications
		SET status='pending', processing_token=NULL, updated_at=$1
		WHERE id=$2 AND status='processing' AND processing_token=$3`

	res, err := p.db.ExecContext(ctx, q, now, id, token)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (p *Postgres) List(ctx context.Context) ([]*model.Notification, error) {
	const q = `
		SELECT id, channel, recipient, subject, message, scheduled_at,
		       status, attempts, max_attempts, error_msg, next_retry_at, processing_token, created_at, updated_at
		FROM notifications ORDER BY created_at DESC LIMIT 200`

	rows, err := p.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.Notification
	for rows.Next() {
		n, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func scanRow(row *sql.Row) (*model.Notification, error) {
	var (
		n         model.Notification
		ch, st    string
		subj      sql.NullString
		errMsg    sql.NullString
		nextRetry sql.NullTime
		token     sql.NullString
	)
	err := row.Scan(
		&n.ID, &ch, &n.Recipient, &subj, &n.Message,
		&n.ScheduledAt, &st, &n.Attempts, &n.MaxAttempts,
		&errMsg, &nextRetry, &token, &n.CreatedAt, &n.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return applyNullables(&n, ch, st, subj, errMsg, nextRetry, token), nil
}

func scanRows(rows *sql.Rows) (*model.Notification, error) {
	var (
		n         model.Notification
		ch, st    string
		subj      sql.NullString
		errMsg    sql.NullString
		nextRetry sql.NullTime
		token     sql.NullString
	)
	if err := rows.Scan(
		&n.ID, &ch, &n.Recipient, &subj, &n.Message,
		&n.ScheduledAt, &st, &n.Attempts, &n.MaxAttempts,
		&errMsg, &nextRetry, &token, &n.CreatedAt, &n.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return applyNullables(&n, ch, st, subj, errMsg, nextRetry, token), nil
}

func applyNullables(
	n *model.Notification,
	ch, st string,
	subj, errMsg sql.NullString,
	nextRetry sql.NullTime,
	token sql.NullString,
) *model.Notification {
	n.Channel = model.Channel(ch)
	n.Status = model.Status(st)
	n.Subject = subj.String
	n.ErrorMsg = errMsg.String
	n.ProcessingToken = token.String
	if nextRetry.Valid {
		t := nextRetry.Time
		n.NextRetryAt = &t
	}
	return n
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
