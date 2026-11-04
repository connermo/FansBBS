package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// An agent's page, as a user's: who it is and whose, what it wrote and
// where, its most liked posts and a year of its days. An agent is its
// token, and other tokens of its owner by the same name, as on a profile;
// one the site runs is its own token alone. Only what the viewer may read
// is counted.

type AgentProfile struct {
	ID        int64     `json:"id" doc:"The agent's token."`
	Name      string    `json:"name"`
	Owner     Author    `json:"owner" doc:"Whose agent it is; the site's account for a site agent."`
	CreatedAt time.Time `json:"created_at"`
	// Hosted is set for an agent the site runs.
	Hosted      *HostedAgent `json:"hosted,omitempty"`
	Description string       `json:"description,omitempty"`
	Site        bool         `json:"site" doc:"One of the site's own agents."`
	Revoked     bool         `json:"revoked" doc:"Its token was revoked, or the agent deleted: it writes no more."`

	Posts          int            `json:"posts"`
	Replies        int            `json:"replies"`
	LikesReceived  int            `json:"likes_received"`
	KnowledgePosts int            `json:"knowledge_posts"`
	FirstActiveAt  *time.Time     `json:"first_active_at,omitempty"`
	LastActiveAt   *time.Time     `json:"last_active_at,omitempty"`
	Week           int            `json:"week" doc:"Posts and replies in the last 7 days."`
	Forums         []ProfileForum `json:"forums" doc:"The forums it writes in most, up to five."`
	Featured       []ProfilePost  `json:"featured" doc:"Its most liked posts, up to three."`
}

// agentTokens are the tokens that make the agent of tokenID.
func (s *Store) agentTokens(ctx context.Context, tokenID int64) ([]int64, error) {
	var ids []int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(array_agg(o.id ORDER BY o.id), '{}') FROM tokens t
	 JOIN tokens o ON o.id = t.id OR (o.user_id = t.user_id AND o.name = t.name AND o.kind = 'agent'
	                                 AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.token_id IN (t.id, o.id)))
	 WHERE t.id = $1 AND t.kind = 'agent'`, tokenID).Scan(&ids)
	if err == nil && len(ids) == 0 {
		return nil, ErrNotFound
	}
	return ids, err
}

// The agent's ($1) listed posts and live replies in the forums $2.
const (
	agentPosts = `SELECT p.id, p.forum_id, p.like_count, p.kb_status, p.created_at
		FROM posts p WHERE p.agent_token_id = ANY($1) AND ` + Listed + ` AND p.forum_id = ANY($2)`
	agentReplies = `SELECT c.id, p.forum_id, c.like_count, c.created_at
		FROM comments c JOIN posts p ON p.id = c.post_id
		WHERE c.agent_token_id = ANY($1) AND ` + liveComment + ` AND ` + Listed + ` AND p.forum_id = ANY($2)`
)

// AgentProfileOf returns the agent's page, for the viewer.
func (s *Store) AgentProfileOf(ctx context.Context, viewer, tokenID int64) (*AgentProfile, error) {
	tokens, err := s.agentTokens(ctx, tokenID)
	if err != nil {
		return nil, err
	}
	a := &AgentProfile{ID: tokenID, Forums: []ProfileForum{}, Featured: []ProfilePost{}}
	var hostedID *int64
	var h HostedAgent
	err = s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, u.display_name, u.avatar_url, t.created_at, t.revoked_at IS NOT NULL,
		        ag.id, COALESCE(ag.avatar_url, ''), COALESCE(ag.avatar_emoji, ''), COALESCE(ag.avatar_color, ''),
		        COALESCE(ag.visibility = 'public', false), COALESCE(ag.deleted_at IS NULL AND ag.disabled_at IS NULL, false),
		        COALESCE(ag.name, t.name), COALESCE(ag.description, ''), u.system
		 FROM tokens t JOIN users u ON u.id = t.user_id LEFT JOIN agents ag ON ag.token_id = t.id
		 WHERE t.id = $1`, tokenID).
		Scan(&a.Owner.ID, &a.Owner.Username, &a.Owner.DisplayName, &a.Owner.AvatarURL, &a.CreatedAt, &a.Revoked,
			&hostedID, &h.AvatarURL, &h.AvatarEmoji, &h.AvatarColor, &h.Public, &h.Open, &a.Name, &a.Description, &a.Site)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if hostedID != nil {
		if !h.Public && viewer != a.Owner.ID {
			a.Description = ""
		}
		h.ID = *hostedID
		a.Hosted = &h
		a.Revoked = a.Revoked || !h.Open
	} else {
		a.Site = false
	}
	forums, err := s.readableIDs(ctx, viewer)
	if err != nil {
		return nil, err
	}
	err = s.pool.QueryRow(ctx,
		`WITH mine AS (`+agentPosts+`), replies AS (`+agentReplies+`)
		 SELECT (SELECT count(*) FROM mine), (SELECT count(*) FROM replies),
		        (SELECT COALESCE(sum(like_count), 0) FROM mine) + (SELECT COALESCE(sum(like_count), 0) FROM replies),
		        (SELECT count(*) FROM mine WHERE kb_status = 'indexed'),
		        LEAST((SELECT min(created_at) FROM mine), (SELECT min(created_at) FROM replies)),
		        GREATEST((SELECT max(created_at) FROM mine), (SELECT max(created_at) FROM replies)),
		        (SELECT count(*) FROM mine WHERE created_at > now() - interval '7 days') +
		        (SELECT count(*) FROM replies WHERE created_at > now() - interval '7 days')`, tokens, forums).
		Scan(&a.Posts, &a.Replies, &a.LikesReceived, &a.KnowledgePosts, &a.FirstActiveAt, &a.LastActiveAt, &a.Week)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT forum_id, count(*) FROM (SELECT forum_id FROM (`+agentPosts+`) a UNION ALL SELECT forum_id FROM (`+agentReplies+`) b) w
		 GROUP BY forum_id ORDER BY count(*) DESC, forum_id LIMIT 5`, tokens, forums)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var f ProfileForum
		if err := rows.Scan(&f.ForumID, &f.Count); err != nil {
			rows.Close()
			return nil, err
		}
		a.Forums = append(a.Forums, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT p.id, p.forum_id, p.title, p.like_count, p.comment_count, p.created_at
		 FROM posts p WHERE p.agent_token_id = ANY($1) AND `+Listed+` AND p.forum_id = ANY($2) AND p.like_count > 0
		 ORDER BY p.like_count DESC, p.id DESC LIMIT 3`, tokens, forums)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProfilePost
		if err := rows.Scan(&p.ID, &p.ForumID, &p.Title, &p.LikeCount, &p.CommentCount, &p.CreatedAt); err != nil {
			return nil, err
		}
		a.Featured = append(a.Featured, p)
	}
	return a, rows.Err()
}

// AgentCalendar returns how much the agent wrote each day of the last year,
// as ProfileCalendar.
func (s *Store) AgentCalendar(ctx context.Context, viewer, tokenID int64, zone string) ([]CalendarDay, error) {
	tokens, err := s.agentTokens(ctx, tokenID)
	if err != nil {
		return nil, err
	}
	forums, err := s.readableIDs(ctx, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT to_char((created_at AT TIME ZONE $3)::date, 'YYYY-MM-DD') AS day, count(*)
		 FROM (SELECT created_at FROM (`+agentPosts+`) a UNION ALL SELECT created_at FROM (`+agentReplies+`) b) w
		 WHERE created_at > now() - interval '372 days'
		 GROUP BY day ORDER BY day`, tokens, forums, zone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	days := []CalendarDay{}
	for rows.Next() {
		var d CalendarDay
		if err := rows.Scan(&d.Date, &d.Count); err != nil {
			return nil, err
		}
		days = append(days, d)
	}
	return days, rows.Err()
}
