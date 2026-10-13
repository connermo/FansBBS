package store

import (
	"context"
	"time"
)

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
