package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) UpdateProfile(ctx context.Context, userID int64, displayName, bio *string) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET display_name = COALESCE($2, display_name), bio = COALESCE($3, bio)
		 WHERE id = $1 RETURNING `+userColumns, userID, displayName, bio))
}

func (s *Store) GetProfile(ctx context.Context, username string) (*Profile, error) {
	var p Profile
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, display_name, bio, role, created_at FROM users WHERE lower(username) = lower($1)`,
		username).Scan(&p.ID, &p.Username, &p.DisplayName, &p.Bio, &p.Role, &p.CreatedAt)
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
}

func (s *Store) UpdateUser(ctx context.Context, id int64, p UserPatch) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET role = COALESCE($2, role),
		        muted_until = CASE WHEN $3 THEN $4::timestamptz ELSE muted_until END
		 WHERE id = $1 RETURNING `+userColumns, id, p.Role, p.SetMute, p.MutedUntil))
}

// EventsAfter returns events with IDs above after, oldest first. Events
// younger than settle are held back: IDs are handed out before commit, so a
// slower transaction could otherwise surface behind a cursor that has
// already moved past it.
func (s *Store) EventsAfter(ctx context.Context, after int64, settle time.Duration, limit int) ([]Event, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, type, forum_id, post_id, comment_id, created_at FROM events
		 WHERE id > $1 AND created_at < clock_timestamp() - $2::interval
		 ORDER BY id LIMIT $3`, after, settle, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Type, &e.ForumID, &e.PostID, &e.CommentID, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *Store) LatestEventID(ctx context.Context) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM events`).Scan(&id)
	return id, err
}

// Prune drops events and audit entries older than the given ages.
func (s *Store) Prune(ctx context.Context, eventAge, auditAge time.Duration) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM events WHERE created_at < now() - $1::interval`, eventAge); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM audit_log WHERE created_at < now() - $1::interval`, auditAge)
	return err
}

type NewAuditEntry struct {
	TokenID int64
	UserID  int64
	Action  string
	Status  int
	At      time.Time
}

func (s *Store) InsertAudit(ctx context.Context, entries []NewAuditEntry) error {
	_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"audit_log"},
		[]string{"token_id", "user_id", "action", "status", "created_at"},
		pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
			e := entries[i]
			return []any{e.TokenID, e.UserID, e.Action, e.Status, e.At}, nil
		}))
	return err
}

// AuditFilter narrows an audit listing. Zero fields do not filter.
type AuditFilter struct {
	TokenID int64
	OwnerID int64
}

// ListAudit returns calls made with agent tokens, newest first, with IDs
// below before.
func (s *Store) ListAudit(ctx context.Context, f AuditFilter, before int64, limit int) ([]AuditEntry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, a.token_id, t.name, u.username, a.action, a.status, a.created_at
		 FROM audit_log a JOIN tokens t ON t.id = a.token_id JOIN users u ON u.id = a.user_id
		 WHERE ($1::bigint = 0 OR a.token_id = $1) AND ($2::bigint = 0 OR a.user_id = $2)
		   AND ($3::bigint = 0 OR a.id < $3)
		 ORDER BY a.id DESC LIMIT $4`, f.TokenID, f.OwnerID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.TokenID, &e.TokenName, &e.Owner, &e.Action, &e.Status, &e.CreatedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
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
