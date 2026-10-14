package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const userColumns = `id, username, email, email_verified_at IS NOT NULL, display_name, bio, avatar_url, role, muted_until, created_at`

// fields are where a row of userColumns is scanned to, in order.
func (u *User) fields() []any {
	return []any{&u.ID, &u.Username, &u.Email, &u.EmailVerified, &u.DisplayName, &u.Bio, &u.AvatarURL, &u.Role, &u.MutedUntil, &u.CreatedAt}
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CreateUser adds an account. Its email address counts as confirmed when
// verified is set, as on a site that sends no mail.
func (s *Store) CreateUser(ctx context.Context, username, email, displayName, passwordHash string, verified bool) (*User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`INSERT INTO users (username, email, display_name, password_hash, email_verified_at)
		 VALUES ($1, $2, $3, $4, CASE WHEN $5 THEN now() END) RETURNING `+userColumns,
		username, email, displayName, passwordHash, verified))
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
		Scan(append(u.fields(), &hash)...)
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

// lastUsedGranularity bounds how often a token's last_used_at is rewritten,
// so that a busy token does not cause a write on every request.
const lastUsedGranularity = time.Minute

// ProfilePatch changes what is set; nil fields stay as they are.
type ProfilePatch struct {
	DisplayName *string
	Bio         *string
	AvatarURL   *string
}

func (s *Store) UpdateProfile(ctx context.Context, userID int64, p ProfilePatch) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET display_name = COALESCE($2, display_name), bio = COALESCE($3, bio),
		        avatar_url = COALESCE($4, avatar_url)
		 WHERE id = $1 RETURNING `+userColumns, userID, p.DisplayName, p.Bio, p.AvatarURL))
}

func (s *Store) GetProfile(ctx context.Context, username string) (*Profile, error) {
	var p Profile
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, display_name, bio, avatar_url, role, created_at FROM users WHERE lower(username) = lower($1)`,
		username).Scan(&p.ID, &p.Username, &p.DisplayName, &p.Bio, &p.AvatarURL, &p.Role, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListUsers returns users whose username, display name or email contains
// query (all users when it is empty), newest first, with IDs below before.
func (s *Store) ListUsers(ctx context.Context, query string, before int64, limit int) ([]User, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+userColumns+` FROM users
		 WHERE ($1 = '' OR strpos(lower(username), lower($1)) > 0 OR strpos(lower(display_name), lower($1)) > 0
		        OR strpos(lower(email), lower($1)) > 0)
		   AND ($2::bigint = 0 OR id < $2)
		 ORDER BY id DESC LIMIT $3`, query, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}

type UserPatch struct {
	Role *string
	// SetMute changes the mute; MutedUntil nil then lifts it.
	SetMute    bool
	MutedUntil *time.Time
	// VerifyEmail marks the address confirmed.
	VerifyEmail bool
}

func (s *Store) UpdateUser(ctx context.Context, id int64, p UserPatch) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET role = COALESCE($2, role),
		        muted_until = CASE WHEN $3 THEN $4::timestamptz ELSE muted_until END,
		        email_verified_at = CASE WHEN $5 THEN COALESCE(email_verified_at, now()) ELSE email_verified_at END
		 WHERE id = $1 RETURNING `+userColumns, id, p.Role, p.SetMute, p.MutedUntil, p.VerifyEmail))
}
