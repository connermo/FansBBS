package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const PurposeVerifyEmail = "verify"

// Mail is a message for the outbox.
type Mail struct {
	To      string
	Subject string
	Body    string
}

type NewEmailToken struct {
	UserID    int64
	Purpose   string
	Email     string
	Hash      string
	ExpiresAt time.Time
}

// IssueEmailToken stores a link's token and queues the mails that carry or
// announce it, in one transaction. Links the user was sent earlier for the
// same purpose stop working.
func (s *Store) IssueEmailToken(ctx context.Context, t NewEmailToken, mails ...Mail) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	// Kept rather than deleted: they count towards how many were sent.
	batch.Queue(`UPDATE email_tokens SET used_at = now() WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`, t.UserID, t.Purpose)
	batch.Queue(`INSERT INTO email_tokens (user_id, purpose, email, token_hash, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		t.UserID, t.Purpose, t.Email, t.Hash, t.ExpiresAt)
	for _, m := range mails {
		batch.Queue(`INSERT INTO mail_outbox (to_addr, subject, body) VALUES ($1, $2, $3)`, m.To, m.Subject, m.Body)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// EmailTokensSince counts the links sent to the user for purpose since the
// given time, for limiting how often they can ask for one.
func (s *Store) EmailTokensSince(ctx context.Context, userID int64, purpose string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM email_tokens WHERE user_id = $1 AND purpose = $2 AND created_at > $3`,
		userID, purpose, since).Scan(&n)
	return n, err
}

// ConfirmEmail uses a verify link: the address it was sent to becomes the
// account's, confirmed. ErrNotFound means the link is unknown, used or
// expired.
func (s *Store) ConfirmEmail(ctx context.Context, tokenHash string) (*User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id, userID int64
	var email string
	err = tx.QueryRow(ctx,
		`SELECT id, user_id, email FROM email_tokens
		 WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()
		 FOR UPDATE`, tokenHash, PurposeVerifyEmail).Scan(&id, &userID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u, err := scanUser(tx.QueryRow(ctx,
		`UPDATE users SET email = $2, email_verified_at = now() WHERE id = $1 RETURNING `+userColumns, userID, email))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "email"}
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_tokens SET used_at = now() WHERE id = $1`, id); err != nil {
		return nil, err
	}
	return u, tx.Commit(ctx)
}

// PendingEmail is the address the user asked to change to and has not
// confirmed yet, or "".
func (s *Store) PendingEmail(ctx context.Context, userID int64) (string, error) {
	var email string
	err := s.pool.QueryRow(ctx,
		`SELECT t.email FROM email_tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.user_id = $1 AND t.purpose = $2 AND t.used_at IS NULL AND t.expires_at > now()
		   AND lower(t.email) <> lower(u.email)
		 ORDER BY t.id DESC LIMIT 1`, userID, PurposeVerifyEmail).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return email, err
}

// SetEmail changes the address at once, confirmed or not.
func (s *Store) SetEmail(ctx context.Context, userID int64, email string, verified bool) (*User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET email = $2, email_verified_at = CASE WHEN $3 THEN now() END
		 WHERE id = $1 RETURNING `+userColumns, userID, email, verified))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "email"}
	}
	return u, err
}

// EmailTaken reports whether another account has the address.
func (s *Store) EmailTaken(ctx context.Context, email string, userID int64) (bool, error) {
	var taken bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE lower(email) = lower($1) AND id <> $2)`, email, userID).Scan(&taken)
	return taken, err
}

func (s *Store) PasswordHash(ctx context.Context, userID int64) (string, error) {
	var hash string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return hash, err
}

// VerifyEmailByName marks a user's address confirmed, for an administrator
// vouching for it.
func (s *Store) VerifyEmailByName(ctx context.Context, username string) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET email_verified_at = COALESCE(email_verified_at, now())
		 WHERE lower(username) = lower($1) RETURNING `+userColumns, username))
}

// OutboxMail is a queued mail leased to a sender.
type OutboxMail struct {
	ID       int64
	Attempts int
	Mail
}

// EnqueueMail queues a mail on its own, outside any other change.
func (s *Store) EnqueueMail(ctx context.Context, m Mail) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO mail_outbox (to_addr, subject, body) VALUES ($1, $2, $3)`, m.To, m.Subject, m.Body)
	return err
}

// ClaimMail leases the next mail that is due for the given duration, or
// returns nil when none is.
func (s *Store) ClaimMail(ctx context.Context, lease time.Duration) (*OutboxMail, error) {
	var m OutboxMail
	err := s.pool.QueryRow(ctx,
		`UPDATE mail_outbox SET locked_until = now() + make_interval(secs => $1)
		 WHERE id = (
			SELECT id FROM mail_outbox
			WHERE failed_at IS NULL AND sent_at IS NULL AND next_attempt_at <= now() AND (locked_until IS NULL OR locked_until < now())
			ORDER BY next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		 RETURNING id, attempts, to_addr, subject, body`, lease.Seconds()).
		Scan(&m.ID, &m.Attempts, &m.To, &m.Subject, &m.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// MailSent marks a mail the mail server has accepted; it stays on record
// until pruned.
func (s *Store) MailSent(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE mail_outbox SET sent_at = now(), locked_until = NULL WHERE id = $1`, id)
	return err
}

// MailFailed records a failed attempt and schedules the next one, or gives
// the mail up.
func (s *Store) MailFailed(ctx context.Context, id int64, reason string, retryIn time.Duration, giveUp bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE mail_outbox SET attempts = attempts + 1, last_error = $2, locked_until = NULL,
		        next_attempt_at = now() + make_interval(secs => $3),
		        failed_at = CASE WHEN $4 THEN now() END
		 WHERE id = $1`, id, reason, retryIn.Seconds(), giveUp)
	return err
}

const PurposeResetPassword = "reset"

// ResetPassword uses a reset link: the account it was sent for gets the new
// password hash, and every login session it had is revoked, so whoever had
// the old password is logged out. Opening the link also proves the address,
// if it is still the account's. ErrNotFound means the link is unknown, used
// or expired.
func (s *Store) ResetPassword(ctx context.Context, tokenHash, passwordHash string) (*User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id, userID int64
	var email string
	err = tx.QueryRow(ctx,
		`SELECT id, user_id, email FROM email_tokens
		 WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()
		 FOR UPDATE`, tokenHash, PurposeResetPassword).Scan(&id, &userID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u, err := scanUser(tx.QueryRow(ctx,
		`UPDATE users SET password_hash = $2,
		        email_verified_at = CASE WHEN lower(email) = lower($3) THEN COALESCE(email_verified_at, now()) ELSE email_verified_at END
		 WHERE id = $1 RETURNING `+userColumns, userID, passwordHash, email))
	if err != nil {
		return nil, err
	}
	batch := &pgx.Batch{}
	batch.Queue(`UPDATE email_tokens SET used_at = now() WHERE id = $1`, id)
	batch.Queue(`UPDATE tokens SET revoked_at = now() WHERE user_id = $1 AND kind = $2 AND revoked_at IS NULL`, userID, TokenSession)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return nil, err
	}
	return u, tx.Commit(ctx)
}

// ChangePassword sets a new password hash and logs the user out everywhere
// but the session making the change.
func (s *Store) ChangePassword(ctx context.Context, userID int64, passwordHash string, keepTokenID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	batch.Queue(`UPDATE users SET password_hash = $2 WHERE id = $1`, userID, passwordHash)
	batch.Queue(`UPDATE tokens SET revoked_at = now()
	             WHERE user_id = $1 AND kind = $2 AND id <> $3 AND revoked_at IS NULL`, userID, TokenSession, keepTokenID)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
