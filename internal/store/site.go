package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Settings an administrator changes while the site runs.
const (
	SettingRegistration = "registration"
	RegistrationOpen    = "open"
	RegistrationInvite  = "invite"
)

// Setting returns a setting's value, or fallback when it was never set.
func (s *Store) Setting(ctx context.Context, key, fallback string) (string, error) {
	var value string
	err := s.pool.QueryRow(ctx, `SELECT value FROM site_settings WHERE key = $1`, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return fallback, nil
	}
	return value, err
}

// ListSettings returns every setting that was set.
func (s *Store) ListSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM site_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		set[k] = v
	}
	return set, rows.Err()
}

// DeleteSetting unsets a setting, so that its default applies again.
func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM site_settings WHERE key = $1`, key)
	return err
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO site_settings (key, value) VALUES ($1, $2)
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, value)
	return err
}

// SecretSetting returns a random secret kept under key, made on first use
// and the same for every instance of the server.
func (s *Store) SecretSetting(ctx context.Context, key string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO site_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`,
		key, hex.EncodeToString(raw)); err != nil {
		return "", err
	}
	return s.Setting(ctx, key, "")
}

type Invite struct {
	ID     int64  `json:"id"`
	Prefix string `json:"prefix" doc:"First characters of the code, for telling invites apart."`
	Note   string `json:"note"`
	// MaxUses 0 means the invite can be used any number of times.
	MaxUses   int        `json:"max_uses"`
	Uses      int        `json:"uses"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	Creator   string     `json:"creator" doc:"Username of who made the invite."`
}

const inviteColumns = `i.id, i.code_prefix, i.note, i.max_uses, i.uses, i.expires_at, i.revoked_at, i.created_at, u.username`

func scanInvite(row pgx.Row) (*Invite, error) {
	var i Invite
	err := row.Scan(&i.ID, &i.Prefix, &i.Note, &i.MaxUses, &i.Uses, &i.ExpiresAt, &i.RevokedAt, &i.CreatedAt, &i.Creator)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &i, nil
}

type NewInvite struct {
	Hash, Prefix string
	CreatedBy    int64
	Note         string
	MaxUses      int
	ExpiresAt    *time.Time
}

func (s *Store) CreateInvite(ctx context.Context, n NewInvite) (*Invite, error) {
	return scanInvite(s.pool.QueryRow(ctx,
		`WITH i AS (
			INSERT INTO invites (code_hash, code_prefix, created_by, note, max_uses, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING *)
		 SELECT `+inviteColumns+` FROM i JOIN users u ON u.id = i.created_by`,
		n.Hash, n.Prefix, n.CreatedBy, n.Note, n.MaxUses, n.ExpiresAt))
}

// ListInvites returns every invite, newest first.
func (s *Store) ListInvites(ctx context.Context) ([]Invite, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+inviteColumns+` FROM invites i JOIN users u ON u.id = i.created_by ORDER BY i.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invites := []Invite{}
	for rows.Next() {
		i, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		invites = append(invites, *i)
	}
	return invites, rows.Err()
}

func (s *Store) RevokeInvite(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE invites SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// An invite can be used while it is not revoked, not expired and not used up.
const inviteUsable = `revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now()) AND (max_uses = 0 OR uses < max_uses)`

// InviteUsable reports whether the code admits a registration right now.
func (s *Store) InviteUsable(ctx context.Context, codeHash string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM invites WHERE code_hash = $1 AND `+inviteUsable+`)`, codeHash).Scan(&ok)
	return ok, err
}
