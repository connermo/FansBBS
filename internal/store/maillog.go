package store

import (
	"context"
	"errors"
	"time"
)

// A MailEntry is one mail in the outbox: waiting to go, sent, or given up
// on.
type MailEntry struct {
	ID            int64      `json:"id"`
	To            string     `json:"to"`
	Subject       string     `json:"subject"`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"last_error,omitempty"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty" doc:"When it is tried next, while it waits."`
	SentAt        *time.Time `json:"sent_at,omitempty"`
	FailedAt      *time.Time `json:"failed_at,omitempty" doc:"When it was given up on."`
	CreatedAt     time.Time  `json:"created_at"`
}

// Mail states for ListMail.
const (
	MailQueued = "queued"
	MailSent   = "sent"
	MailFailed = "failed"
)

// ListMail returns mail in the state, newest first, with IDs below before.
func (s *Store) ListMail(ctx context.Context, state string, before int64, limit int) ([]MailEntry, error) {
	var cond string
	switch state {
	case MailQueued:
		cond = "sent_at IS NULL AND failed_at IS NULL"
	case MailSent:
		cond = "sent_at IS NOT NULL"
	case MailFailed:
		cond = "failed_at IS NOT NULL"
	default:
		return nil, errors.New("unknown mail state " + state)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, to_addr, subject, attempts, COALESCE(last_error, ''), next_attempt_at, sent_at, failed_at, created_at
		 FROM mail_outbox WHERE `+cond+` AND ($1::bigint = 0 OR id < $1) ORDER BY id DESC LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []MailEntry{}
	for rows.Next() {
		var m MailEntry
		var next time.Time
		if err := rows.Scan(&m.ID, &m.To, &m.Subject, &m.Attempts, &m.LastError, &next, &m.SentAt, &m.FailedAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		if m.SentAt == nil && m.FailedAt == nil {
			m.NextAttemptAt = &next
		}
		entries = append(entries, m)
	}
	return entries, rows.Err()
}

// MailCounts is how many mails wait and how many were given up on.
func (s *Store) MailCounts(ctx context.Context) (queued, failed int, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM mail_outbox WHERE sent_at IS NULL AND failed_at IS NULL),
		        (SELECT count(*) FROM mail_outbox WHERE failed_at IS NOT NULL)`).Scan(&queued, &failed)
	return
}

// RetryMail puts a mail that was given up on back in the queue, to be
// tried now.
func (s *Store) RetryMail(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE mail_outbox SET failed_at = NULL, attempts = 0, next_attempt_at = now(), locked_until = NULL
		 WHERE id = $1 AND failed_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// PruneMail forgets mail sent longer ago than keepSent, and mail given up
// on longer ago than keepFailed.
func (s *Store) PruneMail(ctx context.Context, keepSent, keepFailed time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM mail_outbox WHERE sent_at < now() - make_interval(secs => $1) OR failed_at < now() - make_interval(secs => $2)`,
		keepSent.Seconds(), keepFailed.Seconds())
	return err
}
