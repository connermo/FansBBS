package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ErrSameUser is returned when an account is to be merged into itself.
var ErrSameUser = errors.New("same user")

// AnonymizedName is what a closed account is shown as.
const AnonymizedName = "已注销用户"

// AnonymizeUser closes an account. What it wrote stays, under a name that
// says nothing of the person; what was personal to it goes: address,
// password, picture, sessions and agent tokens, notifications, follows,
// bookmarks, read marks, memberships, webhooks and its place in private
// conversations. With deleteContent its posts and replies are deleted too.
func (s *Store) AnonymizeUser(ctx context.Context, id int64, deleteContent bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if deleteContent {
		if err := deleteUserContent(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := anonymize(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func anonymize(ctx context.Context, tx pgx.Tx, id int64) error {
	tag, err := tx.Exec(ctx,
		`UPDATE users SET username = 'deleted_' || id, email = 'deleted-' || id || '@deleted.invalid', password_hash = '',
		        display_name = $2, bio = '', avatar_url = '', website = '', github = '', location = '', role = 'user', email_verified_at = NULL,
		        muted_until = NULL, mute_reason = '', suspended_at = NULL, suspended_until = NULL, suspend_reason = '',
		        mail_kinds = '{}', anonymized_at = now()
		 WHERE id = $1 AND anonymized_at IS NULL`, id, AnonymizedName)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	for _, sql := range []string{
		`UPDATE tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE user_id = $1`,
		`DELETE FROM email_tokens WHERE user_id = $1`,
		`DELETE FROM notifications WHERE user_id = $1`,
		`DELETE FROM bookmarks WHERE user_id = $1`,
		`DELETE FROM post_reads WHERE user_id = $1`,
		`DELETE FROM read_marks WHERE user_id = $1`,
		`DELETE FROM post_watches WHERE user_id = $1`,
		`DELETE FROM forum_watches WHERE user_id = $1`,
		`DELETE FROM group_members WHERE user_id = $1`,
		`DELETE FROM forum_moderators WHERE user_id = $1`,
		`DELETE FROM webhooks WHERE user_id = $1`,
		`DELETE FROM conversation_users WHERE user_id = $1`,
		`DELETE FROM conversation_reads WHERE user_id = $1`,
		`DELETE FROM idempotency_keys WHERE user_id = $1`,
		`DELETE FROM profile_pins WHERE user_id = $1`,
		`DELETE FROM follows WHERE follower_id = $1 OR followee_id = $1`,
	} {
		if _, err := tx.Exec(ctx, sql, id); err != nil {
			return err
		}
	}
	return nil
}

// deleteUserContent deletes the user's posts and replies as their authors
// would, one change event each, and takes them out of the knowledge base.
func deleteUserContent(ctx context.Context, tx pgx.Tx, id int64) error {
	batch := []string{
		`INSERT INTO events (type, forum_id, post_id)
		 SELECT 'post.deleted', forum_id, id FROM posts WHERE author_id = $1 AND deleted_at IS NULL AND pending_at IS NULL ORDER BY id`,
		`DELETE FROM kb_chunks WHERE post_id IN (SELECT id FROM posts WHERE author_id = $1 AND deleted_at IS NULL)`,
		`DELETE FROM kb_jobs WHERE post_id IN (SELECT id FROM posts WHERE author_id = $1 AND deleted_at IS NULL)`,
		`UPDATE posts SET deleted_at = now() WHERE author_id = $1 AND deleted_at IS NULL`,
		`INSERT INTO events (type, forum_id, post_id, comment_id)
		 SELECT 'comment.deleted', p.forum_id, c.post_id, c.id FROM comments c JOIN posts p ON p.id = c.post_id
		 WHERE c.author_id = $1 AND c.deleted_at IS NULL AND c.pending_at IS NULL ORDER BY c.id`,
		// Posts that indexed a long reply of theirs are indexed again.
		`INSERT INTO kb_jobs (post_id)
		 SELECT DISTINCT c.post_id FROM comments c JOIN posts p ON p.id = c.post_id
		 WHERE c.author_id = $1 AND c.deleted_at IS NULL AND p.deleted_at IS NULL AND ` + longReply("c.body_md") + `
		 ON CONFLICT (post_id) DO UPDATE SET generation = kb_jobs.generation + 1, attempts = 0, next_attempt_at = now(), locked_until = NULL`,
		`WITH gone AS (UPDATE comments SET deleted_at = now() WHERE author_id = $1 AND deleted_at IS NULL RETURNING post_id, pending_at)
		 UPDATE posts p SET comment_count = p.comment_count - g.n
		 FROM (SELECT post_id, count(*) AS n FROM gone WHERE pending_at IS NULL GROUP BY post_id) g WHERE p.id = g.post_id`,
		`UPDATE messages SET deleted_at = now() WHERE author_id = $1 AND deleted_at IS NULL`,
	}
	for _, sql := range batch {
		if _, err := tx.Exec(ctx, sql, id); err != nil {
			return err
		}
	}
	return nil
}

// MergeUsers moves everything of the account from into the account into,
// then closes from. Likes and bookmarks both had count once.
func (s *Store) MergeUsers(ctx context.Context, from, into int64) error {
	if from == into {
		return ErrSameUser
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var n int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM users WHERE id IN ($1, $2) AND anonymized_at IS NULL`, from, into).Scan(&n); err != nil {
		return err
	}
	if n != 2 {
		return ErrNotFound
	}
	for _, sql := range []string{
		`UPDATE posts SET author_id = $2 WHERE author_id = $1`,
		`UPDATE comments SET author_id = $2 WHERE author_id = $1`,
		`UPDATE messages SET author_id = $2 WHERE author_id = $1`,
		`UPDATE conversations SET created_by = $2 WHERE created_by = $1`,
		`UPDATE uploads SET user_id = $2 WHERE user_id = $1`,
		`UPDATE reports SET reporter_id = $2 WHERE reporter_id = $1`,
		`UPDATE reports SET resolved_by = $2 WHERE resolved_by = $1`,
		`UPDATE invites SET created_by = $2 WHERE created_by = $1`,
		// A like is told once: where both accounts were told of the same
		// like, or both liked the same thing, one notice goes.
		`DELETE FROM notifications n WHERE n.user_id = $1 AND n.kind = 'like' AND EXISTS (SELECT 1 FROM notifications m
		     WHERE m.kind = 'like' AND m.user_id = $2 AND m.actor_id = n.actor_id AND m.post_id = n.post_id
		       AND COALESCE(m.comment_id, 0) = COALESCE(n.comment_id, 0))`,
		`UPDATE notifications SET user_id = $2 WHERE user_id = $1`,
		`DELETE FROM notifications n WHERE n.actor_id = $1 AND n.kind = 'like' AND EXISTS (SELECT 1 FROM notifications m
		     WHERE m.kind = 'like' AND m.actor_id = $2 AND m.user_id = n.user_id AND m.post_id = n.post_id
		       AND COALESCE(m.comment_id, 0) = COALESCE(n.comment_id, 0))`,
		`UPDATE notifications SET actor_id = $2 WHERE actor_id = $1`,
		`UPDATE webhooks SET user_id = $2 WHERE user_id = $1`,
		// Agent tokens go along; login sessions end with the account.
		`UPDATE tokens SET user_id = $2 WHERE user_id = $1 AND kind = 'agent'`,
		// Likes: one each, so the counts are taken again where both liked.
		`WITH twice AS (DELETE FROM post_likes l WHERE l.user_id = $1
		     AND EXISTS (SELECT 1 FROM post_likes k WHERE k.post_id = l.post_id AND k.user_id = $2) RETURNING post_id)
		 UPDATE posts p SET like_count = like_count - 1 FROM twice WHERE p.id = twice.post_id`,
		`UPDATE post_likes SET user_id = $2 WHERE user_id = $1`,
		`WITH twice AS (DELETE FROM comment_likes l WHERE l.user_id = $1
		     AND EXISTS (SELECT 1 FROM comment_likes k WHERE k.comment_id = l.comment_id AND k.user_id = $2) RETURNING comment_id)
		 UPDATE comments c SET like_count = like_count - 1 FROM twice WHERE c.id = twice.comment_id`,
		`UPDATE comment_likes SET user_id = $2 WHERE user_id = $1`,
		// Where both had something, the one of into stands.
		`INSERT INTO bookmarks (user_id, post_id, created_at) SELECT $2, post_id, created_at FROM bookmarks WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`INSERT INTO post_reads (user_id, post_id, read_at, marked_unread) SELECT $2, post_id, read_at, marked_unread FROM post_reads WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`INSERT INTO post_watches (user_id, post_id, level) SELECT $2, post_id, level FROM post_watches WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`INSERT INTO forum_watches (user_id, forum_id, level) SELECT $2, forum_id, level FROM forum_watches WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`INSERT INTO group_members (group_id, user_id) SELECT group_id, $2 FROM group_members WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`INSERT INTO forum_moderators (forum_id, user_id) SELECT forum_id, $2 FROM forum_moderators WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`INSERT INTO conversation_users (conversation_id, user_id) SELECT conversation_id, $2 FROM conversation_users WHERE user_id = $1 ON CONFLICT DO NOTHING`,
	} {
		if _, err := tx.Exec(ctx, sql, from, into); err != nil {
			return err
		}
	}
	if err := anonymize(ctx, tx, from); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CountAdmins counts the administrators whose accounts are open.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND anonymized_at IS NULL`).Scan(&n)
	return n, err
}

// UserByName returns an open account by its username.
func (s *Store) UserByName(ctx context.Context, username string) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(username) = lower($1) AND anonymized_at IS NULL`, username))
}

// GetUser returns an account by its ID.
func (s *Store) GetUser(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

// SearchUsers finds open accounts whose username or display name contains
// query: an exact username first, then usernames starting with it, then the
// rest, each by username.
func (s *Store) SearchUsers(ctx context.Context, query string, limit int) ([]Author, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, username, display_name, avatar_url FROM users
		 WHERE anonymized_at IS NULL AND (suspended_at IS NULL OR suspended_until <= now())
		   AND (strpos(lower(username), lower($1)) > 0 OR strpos(lower(display_name), lower($1)) > 0)
		 ORDER BY lower(username) = lower($1) DESC, starts_with(lower(username), lower($1)) DESC,
		          starts_with(lower(display_name), lower($1)) DESC, lower(username)
		 LIMIT $2`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Author{}
	for rows.Next() {
		var a Author
		if err := rows.Scan(&a.ID, &a.Username, &a.DisplayName, &a.AvatarURL); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
