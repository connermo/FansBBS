package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Notifications about content that has since been deleted are not shown,
// nor those about forums the user can no longer read.
const (
	notificationFrom = ` FROM notifications n
	JOIN posts p ON p.id = n.post_id AND p.deleted_at IS NULL
	LEFT JOIN comments c ON c.id = n.comment_id`
)

var notificationLive = ` (n.comment_id IS NULL OR c.deleted_at IS NULL) AND ` + readable("n.user_id")

// ListNotifications returns the user's notifications, newest first, with IDs
// below before. Who caused one is its actor, or for older rows the reply's
// author; the agent is the one that wrote what it points at, except for a
// like, which is the user's own.
func (s *Store) ListNotifications(ctx context.Context, userID int64, unreadOnly bool, before int64, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT n.id, n.kind, n.post_id, p.forum_id, n.comment_id, p.title, left(COALESCE(c.body_md, p.body_md), 160),
		        n.read_at IS NOT NULL, n.created_at, u.id, u.username, u.display_name, u.avatar_url, t.id, `+agentName("t")+``+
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

// NotificationKinds are every kind of notification, in the order settings
// show them.
var NotificationKinds = []string{"reply", "quote", "mention", "like", "watching", "new_post", "following"}

func (s *Store) MailKinds(ctx context.Context, userID int64) ([]string, error) {
	var kinds []string
	err := s.pool.QueryRow(ctx, `SELECT mail_kinds FROM users WHERE id = $1`, userID).Scan(&kinds)
	return kinds, err
}

func (s *Store) SetMailKinds(ctx context.Context, userID int64, kinds []string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET mail_kinds = $2 WHERE id = $1`, userID, kinds)
	return err
}

// MailableNotification is a notification to be told by mail.
type MailableNotification struct {
	Notification
	Email     string
	Recipient string // display name
}

// TakeMailable finds up to limit users with a notification made more than
// delay ago and not looked at yet, and returns all of those users' pending
// notifications that are to be mailed: unread, of a kind the user wants by
// mail, to a confirmed address of an account in good standing. Mailing the
// newer ones along saves a second mail moments later. All of them count as
// looked at afterwards.
func (s *Store) TakeMailable(ctx context.Context, delay time.Duration, limit int) ([]MailableNotification, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx,
		`WITH due AS (
			UPDATE notifications SET mail_checked_at = now()
			WHERE id IN (SELECT id FROM notifications
			             WHERE mail_checked_at IS NULL AND user_id IN (
			                 SELECT DISTINCT user_id FROM notifications
			                 WHERE mail_checked_at IS NULL AND created_at < now() - $1::interval LIMIT $2)
			             FOR UPDATE SKIP LOCKED)
			RETURNING *)
		 SELECT n.id, n.kind, n.post_id, p.forum_id, n.comment_id, p.title, left(COALESCE(c.body_md, p.body_md), 160),
		        n.created_at, a.id, a.username, a.display_name, a.avatar_url, t.id, `+agentName("t")+`, r.email, r.display_name
		 FROM due n
		 JOIN posts p ON p.id = n.post_id AND p.deleted_at IS NULL
		 LEFT JOIN comments c ON c.id = n.comment_id
		 JOIN users a ON a.id = COALESCE(n.actor_id, c.author_id)
		 LEFT JOIN tokens t ON t.id = CASE WHEN n.kind = 'like' THEN NULL WHEN n.comment_id IS NOT NULL THEN c.agent_token_id ELSE p.agent_token_id END
		 JOIN users r ON r.id = n.user_id
		 WHERE n.read_at IS NULL AND`+notificationLive+`
		   AND n.kind = ANY(r.mail_kinds) AND r.email_verified_at IS NOT NULL
		   AND (r.suspended_at IS NULL OR r.suspended_until <= now())
		 ORDER BY n.user_id, n.id`, delay, limit)
	if err != nil {
		return nil, err
	}
	var out []MailableNotification
	for rows.Next() {
		var m MailableNotification
		var agentID *int64
		var agentName *string
		if err := rows.Scan(&m.ID, &m.Kind, &m.PostID, &m.ForumID, &m.CommentID, &m.Title, &m.Excerpt,
			&m.CreatedAt, &m.Author.ID, &m.Author.Username, &m.Author.DisplayName, &m.Author.AvatarURL,
			&agentID, &agentName, &m.Email, &m.Recipient); err != nil {
			rows.Close()
			return nil, err
		}
		m.AuthorType, m.Agent = agentRef(agentID, agentName)
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// EnqueueMails adds mails to the outbox together.
func (s *Store) EnqueueMails(ctx context.Context, mails []Mail) error {
	batch := &pgx.Batch{}
	for _, m := range mails {
		batch.Queue(`INSERT INTO mail_outbox (to_addr, subject, body) VALUES ($1, $2, $3)`, m.To, m.Subject, m.Body)
	}
	return s.pool.SendBatch(ctx, batch).Close()
}
