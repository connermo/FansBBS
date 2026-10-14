package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const webhookColumns = `id, user_id, url, secret, events, forum_id, active, position, failures, last_status, last_error,
	last_delivery_at, created_at`

func scanWebhook(row pgx.Row) (*Webhook, error) {
	var w Webhook
	err := row.Scan(&w.ID, &w.UserID, &w.URL, &w.Secret, &w.Events, &w.ForumID, &w.Active, &w.Position, &w.Failures,
		&w.LastStatus, &w.LastError, &w.LastDeliveryAt, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func scanWebhooks(rows pgx.Rows) ([]Webhook, error) {
	defer rows.Close()
	hooks := []Webhook{}
	for rows.Next() {
		w, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		hooks = append(hooks, *w)
	}
	return hooks, rows.Err()
}

// ErrTooMany is returned when a user already has as many of something as
// they may.
var ErrTooMany = errors.New("limit reached")

type NewWebhook struct {
	UserID  int64
	URL     string
	Secret  string
	Events  []string
	ForumID *int64
}

// CreateWebhook registers a webhook that starts with the next event. A user
// may have at most max of them.
func (s *Store) CreateWebhook(ctx context.Context, w NewWebhook, max int) (*Webhook, error) {
	if w.Events == nil {
		w.Events = []string{}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Serializes this user's registrations, so that the count holds.
	var count int
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, w.UserID).Scan(new(int64)); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM webhooks WHERE user_id = $1`, w.UserID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= max {
		return nil, ErrTooMany
	}
	if w.ForumID != nil {
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM forum_access($2) WHERE forum_id = $1 AND rank >= 1)`, *w.ForumID, w.UserID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrNotFound
		}
	}
	hook, err := scanWebhook(tx.QueryRow(ctx,
		`INSERT INTO webhooks (user_id, url, secret, events, forum_id, position)
		 VALUES ($1, $2, $3, $4, $5, (SELECT COALESCE(max(id), 0) FROM events)) RETURNING `+webhookColumns,
		w.UserID, w.URL, w.Secret, w.Events, w.ForumID))
	if err != nil {
		return nil, err
	}
	return hook, tx.Commit(ctx)
}

func (s *Store) ListWebhooks(ctx context.Context, userID int64) ([]Webhook, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+webhookColumns+` FROM webhooks WHERE user_id = $1 ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return scanWebhooks(rows)
}

func (s *Store) GetWebhook(ctx context.Context, userID, id int64) (*Webhook, error) {
	return scanWebhook(s.pool.QueryRow(ctx,
		`SELECT `+webhookColumns+` FROM webhooks WHERE id = $1 AND user_id = $2`, id, userID))
}

// SetWebhookActive pauses or resumes a webhook. Resuming starts from the
// present: what happened while it was off is not sent.
func (s *Store) SetWebhookActive(ctx context.Context, userID, id int64, active bool) (*Webhook, error) {
	return scanWebhook(s.pool.QueryRow(ctx,
		`UPDATE webhooks SET active = $3, failures = 0, next_attempt_at = now(),
		        position = CASE WHEN $3 AND NOT active THEN (SELECT COALESCE(max(id), 0) FROM events) ELSE position END
		 WHERE id = $1 AND user_id = $2 RETURNING `+webhookColumns, id, userID, active))
}

func (s *Store) DeleteWebhook(ctx context.Context, userID, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM webhooks WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClaimWebhooks hands out up to limit webhooks that have events waiting, and
// keeps other workers away from them for the length of lease. settle is as in
// EventsAfter.
func (s *Store) ClaimWebhooks(ctx context.Context, settle, lease time.Duration, limit int) ([]Webhook, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE webhooks SET next_attempt_at = now() + $2::interval
		 WHERE id IN (
		     SELECT id FROM webhooks
		     WHERE active AND next_attempt_at <= now()
		       AND position < (SELECT COALESCE(max(id), 0) FROM events WHERE created_at < clock_timestamp() - $1::interval)
		     ORDER BY next_attempt_at LIMIT $3 FOR UPDATE SKIP LOCKED)
		 RETURNING `+webhookColumns, settle, lease, limit)
	if err != nil {
		return nil, err
	}
	return scanWebhooks(rows)
}

// WebhookResult is the outcome of working through a webhook's waiting events.
type WebhookResult struct {
	// Position is the last event that was delivered or skipped.
	Position int64
	// Attempted is false when every waiting event was skipped.
	Attempted bool
	Status    int
	Error     string // empty when the last attempt succeeded
	// RetryAfter is how long to wait after a failure.
	RetryAfter time.Duration
	// Disable turns the webhook off: it has failed too many times in a row.
	Disable bool
}

func (s *Store) FinishWebhook(ctx context.Context, id int64, r WebhookResult) error {
	failed := r.Error != ""
	_, err := s.pool.Exec(ctx,
		`UPDATE webhooks SET position = GREATEST(position, $2),
		        failures = CASE WHEN $3 THEN failures + 1 WHEN $4 THEN 0 ELSE failures END,
		        next_attempt_at = now() + $5::interval,
		        active = active AND NOT $6,
		        last_status = CASE WHEN $4 THEN $7 ELSE last_status END,
		        last_error = CASE WHEN $4 THEN $8 ELSE last_error END,
		        last_delivery_at = CASE WHEN $4 THEN now() ELSE last_delivery_at END
		 WHERE id = $1`, id, r.Position, failed, r.Attempted, r.RetryAfter, r.Disable, r.Status, r.Error)
	return err
}
