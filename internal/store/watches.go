package store

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Watch levels.
const (
	WatchWatching = "watching"
	WatchNormal   = "normal"
	WatchMuted    = "muted"
)

// watchLevel is the level at which user uid follows the post aliased p: the
// post's own, else its forum's, else its parent forum's, else normal.
func watchLevel(uid string) string {
	return `COALESCE((SELECT w.level FROM post_watches w WHERE w.user_id = ` + uid + ` AND w.post_id = p.id),
		(SELECT w.level FROM forum_watches w WHERE w.user_id = ` + uid + ` AND w.forum_id = p.forum_id),
		(SELECT w.level FROM forum_watches w WHERE w.user_id = ` + uid + ` AND w.forum_id = ` + parentOf("p") + `), 'normal')`
}

// SetPostWatch sets how the user follows the post. An empty level removes
// the post's own level, so that the forum's applies again.
func (s *Store) SetPostWatch(ctx context.Context, userID, postID int64, level string) error {
	if err := s.livePost(ctx, postID); err != nil {
		return err
	}
	sql := `INSERT INTO post_watches (user_id, post_id, level) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, post_id) DO UPDATE SET level = EXCLUDED.level`
	args := []any{userID, postID, level}
	if level == "" {
		sql, args = `DELETE FROM post_watches WHERE user_id = $1 AND post_id = $2`, args[:2]
	}
	_, err := s.pool.Exec(ctx, sql, args...)
	return err
}

// SetForumWatch sets how the user follows the forum; normal removes the row.
func (s *Store) SetForumWatch(ctx context.Context, userID, forumID int64, level string) error {
	if _, err := s.GetForum(ctx, forumID, userID); err != nil {
		return err
	}
	sql := `INSERT INTO forum_watches (user_id, forum_id, level) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, forum_id) DO UPDATE SET level = EXCLUDED.level`
	args := []any{userID, forumID, level}
	if level == WatchNormal {
		sql, args = `DELETE FROM forum_watches WHERE user_id = $1 AND forum_id = $2`, args[:2]
	}
	_, err := s.pool.Exec(ctx, sql, args...)
	return err
}

// ForumWatches returns the forums the user watches or has muted.
func (s *Store) ForumWatches(ctx context.Context, userID int64) (map[int64]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT w.forum_id, w.level FROM forum_watches w JOIN forums f ON f.id = w.forum_id AND f.deleted_at IS NULL
		 WHERE w.user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	levels := map[int64]string{}
	for rows.Next() {
		var id int64
		var level string
		if err := rows.Scan(&id, &level); err != nil {
			return nil, err
		}
		levels[id] = level
	}
	return levels, rows.Err()
}

// maxMentions bounds how many people one text can notify.
const maxMentions = 20

var (
	fencedCode = regexp.MustCompile("(?ms)^ {0,3}(```|~~~).*?^ {0,3}(```|~~~)")
	inlineCode = regexp.MustCompile("`[^`\n]*`")
	mention    = regexp.MustCompile(`(?:^|[^A-Za-z0-9_@/.\-])@([A-Za-z0-9_-]{3,32})`)
)

// Mentions returns the usernames the Markdown text mentions with @, outside
// code, lowercased and each once.
func Mentions(md string) []string {
	md = fencedCode.ReplaceAllString(md, "")
	md = inlineCode.ReplaceAllString(md, "")
	var names []string
	seen := map[string]bool{}
	for _, m := range mention.FindAllStringSubmatch(md, -1) {
		name := strings.ToLower(m[1])
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
		if len(names) == maxMentions {
			break
		}
	}
	return names
}

// Who is notified of what. A user who muted the post, or its forum, is told
// of nothing in it. Of a reply, each user hears once, for the first reason
// that applies: a mention, then a quote, then a reply to their post, then
// watching the post. Arguments: $1 post, $2 comment (or null), $3 actor.
const notNotified = ` AND NOT EXISTS (SELECT 1 FROM notifications x WHERE x.comment_id = $2::bigint AND x.user_id = cand.id)`

// notify inserts notifications of kind for the candidates selected by from,
// a query yielding user rows aliased cand, for post $1 and comment $2.
func notify(ctx context.Context, tx pgx.Tx, kind, from string, conflict bool, args ...any) error {
	sql := `INSERT INTO notifications (user_id, kind, post_id, comment_id, actor_id)
		SELECT cand.id, '` + kind + `', p.id, $2::bigint, $3 FROM posts p, ` + from + `
		WHERE p.id = $1 AND cand.id <> $3 AND ` + watchLevel("cand.id") + ` <> 'muted'` + notNotified
	if conflict {
		sql += ` ON CONFLICT DO NOTHING`
	}
	_, err := tx.Exec(ctx, sql, args...)
	return err
}

// notifyMentions tells the users mentioned in text, once per post or
// comment however often it is edited.
func notifyMentions(ctx context.Context, tx pgx.Tx, postID int64, commentID *int64, actorID int64, text string) error {
	names := Mentions(text)
	if len(names) == 0 {
		return nil
	}
	return notify(ctx, tx, "mention", `LATERAL (SELECT id FROM users WHERE lower(username) = ANY($4) AND suspended_at IS NULL) cand`,
		true, postID, commentID, actorID, names)
}

// notifyReply tells everyone concerned of a new reply.
func notifyReply(ctx context.Context, tx pgx.Tx, postID, commentID int64, quoteID *int64, actorID int64, text string) error {
	if err := notifyMentions(ctx, tx, postID, &commentID, actorID, text); err != nil {
		return err
	}
	if quoteID != nil {
		if err := notify(ctx, tx, "quote", `LATERAL (SELECT author_id AS id FROM comments WHERE id = $4) cand`,
			false, postID, commentID, actorID, *quoteID); err != nil {
			return err
		}
	}
	if err := notify(ctx, tx, "reply", `LATERAL (SELECT p.author_id AS id) cand`, false, postID, commentID, actorID); err != nil {
		return err
	}
	return notify(ctx, tx, "watching", `LATERAL (
			SELECT user_id AS id FROM post_watches WHERE post_id = p.id AND level = 'watching'
			UNION SELECT user_id FROM forum_watches WHERE forum_id IN (p.forum_id, `+parentOf("p")+`) AND level = 'watching') cand`,
		false, postID, commentID, actorID)
}

// notifyNewPost tells who is mentioned in a new post, who follows its
// author and may read it, and who watches its forum.
func notifyNewPost(ctx context.Context, tx pgx.Tx, postID, actorID int64, text string) error {
	if err := notifyMentions(ctx, tx, postID, nil, actorID, text); err != nil {
		return err
	}
	if err := notify(ctx, tx, "following", `LATERAL (
			SELECT f.follower_id AS id FROM follows f WHERE f.followee_id = p.author_id
			  AND EXISTS (SELECT 1 FROM forum_permits(f.follower_id) a WHERE a.forum_id = p.forum_id AND a.view)
			  AND NOT EXISTS (SELECT 1 FROM notifications m WHERE m.post_id = p.id AND m.comment_id IS NULL AND m.user_id = f.follower_id)) cand`,
		false, postID, nil, actorID); err != nil {
		return err
	}
	return notify(ctx, tx, "new_post", `LATERAL (
			SELECT user_id AS id FROM forum_watches WHERE forum_id IN (p.forum_id, `+parentOf("p")+`) AND level = 'watching'
			  AND NOT EXISTS (SELECT 1 FROM notifications m WHERE m.post_id = p.id AND m.comment_id IS NULL AND m.user_id = forum_watches.user_id)) cand`,
		false, postID, nil, actorID)
}

// notifyLike tells the author of what was liked, once per liker.
func notifyLike(ctx context.Context, tx pgx.Tx, postID int64, commentID *int64, actorID int64) error {
	author := `LATERAL (SELECT p.author_id AS id) cand`
	if commentID != nil {
		author = `LATERAL (SELECT author_id AS id FROM comments WHERE id = $2) cand`
	}
	return notify(ctx, tx, "like", author, true, postID, commentID, actorID)
}
