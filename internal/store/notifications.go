package store

import (
	"context"
)

// A reply notifies the author of the comment it quotes and the author of the
// post, but never its own author, and nobody twice. Arguments: post, the new
// comment, the quoted comment (or null), the new comment's author.
const (
	notifyQuoted = `INSERT INTO notifications (user_id, kind, post_id, comment_id)
		SELECT q.author_id, 'quote', $1, $2 FROM comments q WHERE q.id = $3::bigint AND q.author_id <> $4`
	notifyPostAuthor = `INSERT INTO notifications (user_id, kind, post_id, comment_id)
		SELECT p.author_id, 'reply', $1, $2 FROM posts p
		WHERE p.id = $1 AND p.author_id <> $4
		  AND NOT EXISTS (SELECT 1 FROM comments q WHERE q.id = $3::bigint AND q.author_id = p.author_id)`
)

// Notifications about content that has since been deleted are not shown.
const notificationFrom = ` FROM notifications n
	JOIN comments c ON c.id = n.comment_id AND c.deleted_at IS NULL
	JOIN posts p ON p.id = n.post_id AND p.deleted_at IS NULL`

// ListNotifications returns the user's notifications, newest first, with IDs
// below before.
func (s *Store) ListNotifications(ctx context.Context, userID int64, unreadOnly bool, before int64, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT n.id, n.kind, n.post_id, p.forum_id, n.comment_id, p.title, left(c.body_md, 160),
		        n.read_at IS NOT NULL, n.created_at, u.id, u.username, u.display_name, u.avatar_url, t.id, t.name`+
			notificationFrom+`
		 JOIN users u ON u.id = c.author_id LEFT JOIN tokens t ON t.id = c.agent_token_id
		 WHERE n.user_id = $1 AND (NOT $2 OR n.read_at IS NULL) AND ($3::bigint = 0 OR n.id < $3)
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
		`SELECT count(*)`+notificationFrom+` WHERE n.user_id = $1 AND n.read_at IS NULL`, userID).Scan(&n)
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
