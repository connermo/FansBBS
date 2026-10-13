package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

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
