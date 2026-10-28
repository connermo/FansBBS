package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// DirectoryEntry is a user with what they did in a period.
type DirectoryEntry struct {
	Profile
	Posts         int `json:"posts" doc:"Posts published in the period."`
	Replies       int `json:"replies" doc:"Replies written in the period."`
	LikesReceived int `json:"likes_received" doc:"Likes their posts and replies got in the period."`
	LikesGiven    int `json:"likes_given" doc:"Likes they gave in the period."`
}

// Directory orders.
var DirectoryOrders = []string{"posts", "replies", "likes_received", "likes_given"}

// Directory lists users by what they did since since (zero for all time),
// most first by order, ties by who joined first. query narrows to usernames
// and display names containing it. Suspended accounts are left out, and so
// is content in forums the viewer may not read.
func (s *Store) Directory(ctx context.Context, viewer int64, since time.Time, order, query string, offset, limit int) ([]DirectoryEntry, error) {
	switch order {
	case "posts", "replies", "likes_received", "likes_given":
	default:
		return nil, errors.New("unknown directory order")
	}
	// Each count is one pass over its table, grouped by user, rather than a
	// lookup per user.
	rows, err := s.pool.Query(ctx,
		`WITH listed AS (SELECT p.id, p.author_id, p.created_at FROM posts p WHERE `+Listed+` AND `+readable("$5")+`),
		 replies AS (SELECT c.id, c.author_id, c.created_at FROM comments c JOIN listed p ON p.id = c.post_id WHERE `+liveComment+`),
		 counts AS (
			SELECT author_id AS id, count(*) AS posts, 0 AS replies, 0 AS likes_received, 0 AS likes_given
			FROM listed WHERE created_at >= $1 GROUP BY author_id
			UNION ALL
			SELECT author_id, 0, count(*), 0, 0 FROM replies WHERE created_at >= $1 GROUP BY author_id
			UNION ALL
			SELECT p.author_id, 0, 0, count(*), 0 FROM post_likes l JOIN listed p ON p.id = l.post_id WHERE l.created_at >= $1 GROUP BY p.author_id
			UNION ALL
			SELECT c.author_id, 0, 0, count(*), 0 FROM comment_likes l JOIN replies c ON c.id = l.comment_id WHERE l.created_at >= $1 GROUP BY c.author_id
			UNION ALL
			SELECT user_id, 0, 0, 0, count(*) FROM (
				SELECT user_id FROM post_likes WHERE created_at >= $1
				UNION ALL SELECT user_id FROM comment_likes WHERE created_at >= $1) g GROUP BY user_id),
		 stats AS (
			SELECT u.id, COALESCE(sum(c.posts), 0) AS posts, COALESCE(sum(c.replies), 0) AS replies,
			       COALESCE(sum(c.likes_received), 0) AS likes_received, COALESCE(sum(c.likes_given), 0) AS likes_given
			FROM users u LEFT JOIN counts c ON c.id = u.id
			WHERE (u.suspended_at IS NULL OR u.suspended_until <= now()) AND u.anonymized_at IS NULL AND NOT u.system
			  AND ($2 = '' OR strpos(lower(u.username), lower($2)) > 0 OR strpos(lower(u.display_name), lower($2)) > 0)
			GROUP BY u.id)
		 SELECT u.id, u.username, u.display_name, u.bio, u.avatar_url, u.role, u.trust_level, u.created_at,
		        s.posts, s.replies, s.likes_received, s.likes_given
		 FROM stats s JOIN users u ON u.id = s.id
		 ORDER BY s.`+order+` DESC, u.id
		 OFFSET $3 LIMIT $4`, since, query, offset, limit, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DirectoryEntry{}
	for rows.Next() {
		var e DirectoryEntry
		if err := rows.Scan(&e.ID, &e.Username, &e.DisplayName, &e.Bio, &e.AvatarURL, &e.Role, &e.TrustLevel, &e.CreatedAt,
			&e.Posts, &e.Replies, &e.LikesReceived, &e.LikesGiven); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Activity is one thing a user did: a post or a reply.
type Activity struct {
	Kind      string      `json:"kind" enum:"post,reply"`
	Post      CommentPost `json:"post" doc:"The post, or the post replied to."`
	CommentID *int64      `json:"comment_id,omitempty" doc:"The reply, for kind reply."`
	Excerpt   string      `json:"excerpt" doc:"The start of the post or reply."`
	LikeCount int         `json:"like_count"`
	// AuthorType tells whether the user's agent wrote it.
	AuthorType string    `json:"author_type" enum:"human,agent"`
	Agent      *AgentRef `json:"agent,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// ActivityPosition is where an activity list continues: after the item
// made at At, of kind Kind and ID ID.
type ActivityPosition struct {
	At   time.Time
	Kind string
	ID   int64
}

// ActivityQuery picks what of a user's activity to list.
type ActivityQuery struct {
	// Kind is "post" or "reply" for only those, or empty for both.
	Kind string
	// ByLikes lists what was liked, most liked first, paged by Offset;
	// otherwise all of it newest first, after After.
	ByLikes bool
	After   *ActivityPosition
	Offset  int
	Limit   int
}

// UserActivity returns what the user posted and replied on posts that are
// listed in forums the viewer may read.
func (s *Store) UserActivity(ctx context.Context, viewer int64, username string, q ActivityQuery) ([]Activity, error) {
	userID, err := s.userID(ctx, username)
	if err != nil {
		return nil, err
	}
	return s.activity(ctx, viewer, "%s.author_id = $1", userID, q)
}

// AgentActivity returns what the agent posted and replied, as UserActivity.
func (s *Store) AgentActivity(ctx context.Context, viewer, tokenID int64, q ActivityQuery) ([]Activity, error) {
	tokens, err := s.agentTokens(ctx, tokenID)
	if err != nil {
		return nil, err
	}
	return s.activity(ctx, viewer, "%s.agent_token_id = ANY($1)", tokens, q)
}

// activity lists what by, with %s for the table, picks out; whose is $1.
func (s *Store) activity(ctx context.Context, viewer int64, by string, whose any, q ActivityQuery) ([]Activity, error) {
	var at *time.Time
	kind, id := "", int64(0)
	if q.After != nil {
		at, kind, id = &q.After.At, q.After.Kind, q.After.ID
	}
	order := `WHERE $4::timestamptz IS NULL OR (a.created_at, a.kind, a.item) < ($4, $5, $6)
		 ORDER BY a.created_at DESC, a.kind DESC, a.item DESC
		 LIMIT $7`
	args := []any{whose, viewer, q.Kind, at, kind, id, q.Limit}
	if q.ByLikes {
		order = `WHERE a.likes > 0 ORDER BY a.likes DESC, a.created_at DESC, a.kind DESC, a.item DESC OFFSET $4 LIMIT $5`
		args = []any{whose, viewer, q.Kind, q.Offset, q.Limit}
	}
	rows, err := s.pool.Query(ctx,
		`SELECT kind, item, id, forum_id, title, comment_id, body, likes, agent_id, agent_name, created_at FROM (
			SELECT 'post' AS kind, p.id AS item, p.id, p.forum_id, p.title, NULL::bigint AS comment_id, left(p.body_md, 300) AS body,
			       p.like_count AS likes, t.id AS agent_id, `+agentName("t")+` AS agent_name, p.created_at
			FROM posts p LEFT JOIN tokens t ON t.id = p.agent_token_id
			WHERE $3 <> 'reply' AND `+fmt.Sprintf(by, "p")+` AND `+Listed+` AND `+readable("$2")+`
			UNION ALL
			SELECT 'reply', c.id, p.id, p.forum_id, p.title, c.id, left(c.body_md, 300), c.like_count, t.id, `+agentName("t")+`, c.created_at
			FROM comments c JOIN posts p ON p.id = c.post_id LEFT JOIN tokens t ON t.id = c.agent_token_id
			WHERE $3 <> 'post' AND `+fmt.Sprintf(by, "c")+` AND `+liveComment+` AND `+Listed+` AND `+readable("$2")+`
		 ) a
		 `+order, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var item int64
		var agentID *int64
		var agentName *string
		if err := rows.Scan(&a.Kind, &item, &a.Post.ID, &a.Post.ForumID, &a.Post.Title, &a.CommentID, &a.Excerpt,
			&a.LikeCount, &agentID, &agentName, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.AuthorType, a.Agent = agentRef(agentID, agentName)
		out = append(out, a)
	}
	return out, rows.Err()
}
