package store

import (
	"context"
)

// Notifications about content that has since been deleted are not shown.
const (
	notificationFrom = ` FROM notifications n
	JOIN posts p ON p.id = n.post_id AND p.deleted_at IS NULL
	LEFT JOIN comments c ON c.id = n.comment_id`
	notificationLive = ` (n.comment_id IS NULL OR c.deleted_at IS NULL)`
)

// ListNotifications returns the user's notifications, newest first, with IDs
// below before. Who caused one is its actor, or for older rows the reply's
// author; the agent is the one that wrote what it points at, except for a
// like, which is the user's own.
func (s *Store) ListNotifications(ctx context.Context, userID int64, unreadOnly bool, before int64, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT n.id, n.kind, n.post_id, p.forum_id, n.comment_id, p.title, left(COALESCE(c.body_md, p.body_md), 160),
		        n.read_at IS NOT NULL, n.created_at, u.id, u.username, u.display_name, u.avatar_url, t.id, t.name`+
			notificationFrom+`
		 JOIN users u ON u.id = COALESCE(n.actor_id, c.author_id)
		 LEFT JOIN tokens t ON t.id = CASE WHEN n.kind = 'like' THEN NULL WHEN n.comment_id IS NOT NULL THEN c.agent_token_id ELSE p.agent_token_id END
		 WHERE`+notificationLive+` AND n.user_id = $1 AND (NOT $2 OR n.read_at IS NULL) AND ($3::bigint = 0 OR n.id < $3)
		 ORDER BY n.id DESC LIMIT $4`, userID, unreadOnly, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var n Notification
		var agentID *int64
		var agentName *string
		if err := rows.Scan(&n.ID, &n.Kind, &n.PostID, &n.ForumID, &n.CommentID, &n.Title, &n.Excerpt,
			&n.Read, &n.CreatedAt, &n.Author.ID, &n.Author.Username, &n.Author.DisplayName, &n.Author.AvatarURL,
			&agentID, &agentName); err != nil {
			return nil, err
		}
		n.AuthorType, n.Agent = agentRef(agentID, agentName)
		items = append(items, n)
	}
	return items, rows.Err()
}

func (s *Store) UnreadNotifications(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*)`+notificationFrom+` WHERE`+notificationLive+` AND n.user_id = $1 AND n.read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkNotificationsRead marks the given notifications of the user as read,
// or all of them when ids is nil.
func (s *Store) MarkNotificationsRead(ctx context.Context, userID int64, ids []int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE notifications SET read_at = now()
		 WHERE user_id = $1 AND read_at IS NULL AND ($2::bigint[] IS NULL OR id = ANY($2))`, userID, ids)
	return err
}
