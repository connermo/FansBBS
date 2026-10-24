package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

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

// Authenticate resolves a token hash to its session. Revoked and expired
// tokens are reported as ErrNotFound.
func (s *Store) Authenticate(ctx context.Context, tokenHash string) (*Session, error) {
	var sess Session
	var lastUsed *time.Time
	u := &sess.User
	err := s.pool.QueryRow(ctx,
		`SELECT t.id, t.kind, t.name, t.scopes, t.last_used_at,
		        u.id, u.username, u.email, u.email_verified_at IS NOT NULL, u.display_name, u.bio,
		        u.avatar_url, u.role, u.muted_until, u.mute_reason, u.suspended_at, u.suspended_until, u.suspend_reason, u.anonymized_at IS NOT NULL, u.trust_level, u.created_at,
		        u.website, u.github, u.location
		 FROM tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.token_hash = $1 AND t.revoked_at IS NULL
		   AND (t.expires_at IS NULL OR t.expires_at > now())`, tokenHash).
		Scan(append([]any{&sess.TokenID, &sess.Kind, &sess.Name, &sess.Scopes, &lastUsed}, u.fields()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if u.Suspended() {
		return nil, ErrSuspended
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
		`SELECT `+tokenColumns+` FROM tokens t WHERE user_id = $1 AND kind = 'agent'
		   AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.token_id = t.id) ORDER BY id DESC`, userID)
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
		`UPDATE tokens t SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1 AND user_id = $2
		   AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.token_id = t.id)`,
		tokenID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListAllAgentTokens returns every user's agent tokens, newest first, with
// IDs below before.
func (s *Store) ListAllAgentTokens(ctx context.Context, before int64, limit int) ([]OwnedToken, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT t.id, t.kind, t.name, t.token_prefix, t.scopes, t.expires_at, t.revoked_at, t.last_used_at, t.created_at,
		        u.id, u.username, u.display_name
		 FROM tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.kind = 'agent' AND ($1::bigint = 0 OR t.id < $1)
		 ORDER BY t.id DESC LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tokens := []OwnedToken{}
	for rows.Next() {
		var t OwnedToken
		if err := rows.Scan(&t.ID, &t.Kind, &t.Name, &t.Prefix, &t.Scopes, &t.ExpiresAt, &t.RevokedAt, &t.LastUsedAt, &t.CreatedAt,
			&t.Owner.ID, &t.Owner.Username, &t.Owner.DisplayName); err != nil {
			return nil, err
		}
		tokens = append(tokens, t)
	}
	return tokens, rows.Err()
}

// BanAgentToken revokes any user's agent token. It is the administrator's
// counterpart of RevokeToken.
func (s *Store) BanAgentToken(ctx context.Context, tokenID int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1 AND kind = 'agent'`, tokenID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
