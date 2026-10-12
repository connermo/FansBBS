package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const userColumns = `id, username, email, display_name, bio, role, muted_until, created_at`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Bio, &u.Role, &u.MutedUntil, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, username, email, displayName, passwordHash string) (*User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`INSERT INTO users (username, email, display_name, password_hash)
		 VALUES ($1, $2, $3, $4) RETURNING `+userColumns,
		username, email, displayName, passwordHash))
	if constraint, ok := uniqueViolation(err); ok {
		if constraint == "users_email_key" {
			return nil, &ConflictError{Field: "email"}
		}
		return nil, &ConflictError{Field: "username"}
	}
	return u, err
}

// UserForLogin finds a user by username or email and returns the stored
// password hash alongside.
func (s *Store) UserForLogin(ctx context.Context, login string) (*User, string, error) {
	var u User
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT `+userColumns+`, password_hash FROM users
		 WHERE lower(username) = lower($1) OR lower(email) = lower($1)`, login).
		Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Bio, &u.Role, &u.MutedUntil, &u.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &u, hash, nil
}

func (s *Store) SetUserRole(ctx context.Context, username, role string) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET role = $2 WHERE lower(username) = lower($1) RETURNING `+userColumns,
		username, role))
}

const tokenColumns = `id, kind, name, token_prefix, scopes, expires_at, revoked_at, last_used_at, created_at`

func scanToken(row pgx.Row) (*Token, error) {
	var t Token
	err := row.Scan(&t.ID, &t.Kind, &t.Name, &t.Prefix, &t.Scopes, &t.ExpiresAt, &t.RevokedAt, &t.LastUsedAt, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

type NewToken struct {
	UserID    int64
	Kind      string
	Name      string
	Hash      string
	Prefix    string
	Scopes    []string
	ExpiresAt *time.Time
}

func (s *Store) CreateToken(ctx context.Context, t NewToken) (*Token, error) {
	if t.Scopes == nil {
		t.Scopes = []string{}
	}
	return scanToken(s.pool.QueryRow(ctx,
		`INSERT INTO tokens (user_id, kind, name, token_hash, token_prefix, scopes, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+tokenColumns,
		t.UserID, t.Kind, t.Name, t.Hash, t.Prefix, t.Scopes, t.ExpiresAt))
}

// lastUsedGranularity bounds how often a token's last_used_at is rewritten,
// so that a busy token does not cause a write on every request.
const lastUsedGranularity = time.Minute

// Authenticate resolves a token hash to its session. Revoked and expired
// tokens are reported as ErrNotFound.
func (s *Store) Authenticate(ctx context.Context, tokenHash string) (*Session, error) {
	var sess Session
	var lastUsed *time.Time
	u := &sess.User
	err := s.pool.QueryRow(ctx,
		`SELECT t.id, t.kind, t.name, t.scopes, t.last_used_at,
		        u.id, u.username, u.email, u.display_name, u.bio, u.role, u.muted_until, u.created_at
		 FROM tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.token_hash = $1 AND t.revoked_at IS NULL
		   AND (t.expires_at IS NULL OR t.expires_at > now())`, tokenHash).
		Scan(&sess.TokenID, &sess.Kind, &sess.Name, &sess.Scopes, &lastUsed,
			&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Bio, &u.Role, &u.MutedUntil, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastUsed == nil || time.Since(*lastUsed) > lastUsedGranularity {
		if _, err := s.pool.Exec(ctx, `UPDATE tokens SET last_used_at = now() WHERE id = $1`, sess.TokenID); err != nil {
			return nil, err
		}
	}
	return &sess, nil
}

// ListAgentTokens returns the user's agent tokens, newest first, including
// revoked ones so that the owner can see their history.
func (s *Store) ListAgentTokens(ctx context.Context, userID int64) ([]Token, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+tokenColumns+` FROM tokens WHERE user_id = $1 AND kind = 'agent' ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tokens := []Token{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, *t)
	}
	return tokens, rows.Err()
}

// RevokeToken revokes one of the user's tokens. Revoking twice is not an error.
func (s *Store) RevokeToken(ctx context.Context, userID, tokenID int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1 AND user_id = $2`,
		tokenID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
