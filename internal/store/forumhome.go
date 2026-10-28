package store

import (
	"context"
	"time"
)

// What a forum's home page shows beside its list of posts, and the site's
// beside the list of all of them: counts, its rules, pinned and lively
// posts, its sub-forums, who writes there, its tags and a calendar of its
// days. Only what the viewer may read is counted.

// SettingAbout is the site's own rules and introduction, as Markdown.
const SettingAbout = "about"

// MaxAbout is how long a forum's or the site's about may be, in characters.
const MaxAbout = 10000

type ForumSummary struct {
	About          string        `json:"about" doc:"Its rules and introduction, as Markdown; empty for none."`
	Posts          int           `json:"posts"`
	Replies        int           `json:"replies"`
	PostsThisWeek  int           `json:"posts_this_week" doc:"Posts in the last seven days."`
	KnowledgePosts int           `json:"knowledge_posts" doc:"Posts taken into the knowledge base."`
	Watchers       int           `json:"watchers" doc:"Users watching the forum; for the site, everyone signed up."`
	LastActiveAt   *time.Time    `json:"last_active_at,omitempty" doc:"When something was last posted or replied."`
	Pinned         []ForumPost   `json:"pinned" doc:"Its pinned posts; for the site, those pinned globally."`
	Hot            []ForumPost   `json:"hot" doc:"The most liked and replied to of the last 30 days, up to five."`
	Forums         []ForumCard   `json:"forums" doc:"Its sub-forums; for the site, the top-level forums."`
	People         []ForumPerson `json:"people" doc:"Who wrote most in the last 30 days, without their agents, up to five."`
	Agents         []ForumAgent  `json:"agents" doc:"The agents that wrote most in the last 30 days, up to five."`
	Tags           []TagCount    `json:"tags" doc:"The tags most used on its posts, up to ten."`
	Newcomers      []Author      `json:"newcomers" doc:"For the site, who signed up last, up to five; empty for a forum."`
}

type ForumPost struct {
	ID           int64     `json:"id"`
	ForumID      int64     `json:"forum_id"`
	Title        string    `json:"title"`
	Author       Author    `json:"author"`
	LikeCount    int       `json:"like_count"`
	CommentCount int       `json:"comment_count"`
	CreatedAt    time.Time `json:"created_at"`
}

type ForumCard struct {
	ID     int64       `json:"id"`
	Posts  int         `json:"posts" doc:"Its posts and its sub-forums'."`
	Latest *LatestPost `json:"latest,omitempty" doc:"Its post with the latest activity."`
}

type LatestPost struct {
	ID             int64     `json:"id"`
	Title          string    `json:"title"`
	LastActivityAt time.Time `json:"last_activity_at"`
}

type ForumPerson struct {
	Author
	Count int `json:"count" doc:"Posts and replies."`
}

type ForumAgent struct {
	ID     int64     `json:"id" doc:"The latest token of the name."`
	Name   string    `json:"name"`
	Owner  Author    `json:"owner"`
	Count  int       `json:"count" doc:"Posts and replies."`
	LastAt time.Time `json:"last_at"`
}

type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// forumScope returns the forums a forum's home counts, for the viewer: the
// forum and its sub-forums they may read, or for the site (0) every one.
func (s *Store) forumScope(ctx context.Context, viewer, forumID int64) ([]int64, error) {
	ids := []int64{}
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(array_agg(f.id), '{}') FROM forums f JOIN forum_permits($1) a ON a.forum_id = f.id
		 WHERE a.view AND f.deleted_at IS NULL AND ($2::bigint = 0 OR f.id = $2 OR f.parent_id = $2)`, viewer, forumID).Scan(&ids)
	return ids, err
}

// The listed posts and live replies in the forums $1.
const (
	scopePosts = `SELECT p.id, p.author_id, p.agent_token_id, p.created_at FROM posts p
		WHERE p.forum_id = ANY($1) AND ` + Listed
	scopeReplies = `SELECT c.id, c.author_id, c.agent_token_id, c.created_at FROM comments c JOIN posts p ON p.id = c.post_id
		WHERE p.forum_id = ANY($1) AND ` + liveComment + ` AND ` + Listed
	forumPostColumns = `p.id, p.forum_id, p.title, u.id, u.username, u.display_name, u.avatar_url, p.like_count, p.comment_count, p.created_at`
)

// ForumSummary returns what the home page of the forum, or of the site for
// 0, shows the viewer. The caller makes sure they may read the forum.
func (s *Store) ForumSummary(ctx context.Context, viewer, forumID int64) (*ForumSummary, error) {
	scope, err := s.forumScope(ctx, viewer, forumID)
	if err != nil {
		return nil, err
	}
	sum := &ForumSummary{Pinned: []ForumPost{}, Hot: []ForumPost{}, Forums: []ForumCard{}, People: []ForumPerson{},
		Agents: []ForumAgent{}, Tags: []TagCount{}, Newcomers: []Author{}}

	if forumID == 0 {
		sum.About, err = s.Setting(ctx, SettingAbout, "")
	} else {
		err = s.pool.QueryRow(ctx, `SELECT about FROM forums WHERE id = $1`, forumID).Scan(&sum.About)
	}
	if err != nil {
		return nil, err
	}

	err = s.pool.QueryRow(ctx,
		`WITH listed AS (SELECT p.comment_count, p.kb_status, p.created_at, p.last_activity_at FROM posts p WHERE p.forum_id = ANY($1) AND `+Listed+`)
		 SELECT (SELECT count(*) FROM listed), (SELECT COALESCE(sum(comment_count), 0) FROM listed),
		        (SELECT count(*) FROM listed WHERE created_at > now() - interval '7 days'),
		        (SELECT count(*) FROM listed WHERE kb_status = 'indexed'),
		        (SELECT max(last_activity_at) FROM listed),
		        CASE WHEN $2::bigint = 0 THEN (SELECT count(*) FROM users WHERE anonymized_at IS NULL AND NOT system)
		             ELSE (SELECT count(*) FROM forum_watches WHERE forum_id = $2 AND level = 'watching') END`, scope, forumID).
		Scan(&sum.Posts, &sum.Replies, &sum.PostsThisWeek, &sum.KnowledgePosts, &sum.LastActiveAt, &sum.Watchers)
	if err != nil {
		return nil, err
	}

	pin := `(p.pinned OR p.pinned_globally)`
	if forumID == 0 {
		pin = `p.pinned_globally`
	}
	if sum.Pinned, err = s.forumPosts(ctx,
		`SELECT `+forumPostColumns+` FROM posts p JOIN users u ON u.id = p.author_id
		 WHERE p.forum_id = ANY($1) AND `+Listed+` AND `+pin+` AND `+pinLasts+`
		 ORDER BY p.last_activity_at DESC, p.id DESC LIMIT 10`, scope); err != nil {
		return nil, err
	}
	if sum.Hot, err = s.forumPosts(ctx,
		`SELECT `+forumPostColumns+` FROM posts p JOIN users u ON u.id = p.author_id
		 WHERE p.forum_id = ANY($1) AND `+Listed+` AND p.created_at > now() - interval '30 days'
		   AND p.like_count + p.comment_count > 0
		 ORDER BY 2 * p.like_count + p.comment_count DESC, p.id DESC LIMIT 5`, scope); err != nil {
		return nil, err
	}

	// A card's count takes in its sub-forums the viewer may read.
	rows, err := s.pool.Query(ctx,
		`SELECT f.id, (SELECT count(*) FROM posts p WHERE (p.forum_id = f.id OR p.forum_id IN (SELECT c.id FROM forums c WHERE c.parent_id = f.id))
		                 AND p.forum_id = ANY($1) AND `+Listed+`),
		        l.id, l.title, l.last_activity_at
		 FROM forums f
		 LEFT JOIN LATERAL (SELECT p.id, p.title, p.last_activity_at FROM posts p
		      WHERE (p.forum_id = f.id OR p.forum_id IN (SELECT c.id FROM forums c WHERE c.parent_id = f.id))
		        AND p.forum_id = ANY($1) AND `+Listed+`
		      ORDER BY p.last_activity_at DESC, p.id DESC LIMIT 1) l ON true
		 WHERE f.id = ANY($1) AND CASE WHEN $2::bigint = 0 THEN f.parent_id IS NULL ELSE f.parent_id = $2 END
		 ORDER BY f.position, f.id`, scope, forumID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c ForumCard
		var id *int64
		var title *string
		var at *time.Time
		if err := rows.Scan(&c.ID, &c.Posts, &id, &title, &at); err != nil {
			rows.Close()
			return nil, err
		}
		if id != nil {
			c.Latest = &LatestPost{ID: *id, Title: *title, LastActivityAt: *at}
		}
		sum.Forums = append(sum.Forums, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// What was written in the last 30 days.
	recent := `(` + scopePosts + ` AND p.created_at > now() - interval '30 days'
		UNION ALL ` + scopeReplies + ` AND c.created_at > now() - interval '30 days') w`
	rows, err = s.pool.Query(ctx,
		`SELECT u.id, u.username, u.display_name, u.avatar_url, count(*)
		 FROM `+recent+` JOIN users u ON u.id = w.author_id
		 WHERE w.agent_token_id IS NULL AND u.anonymized_at IS NULL
		 GROUP BY u.id ORDER BY count(*) DESC, u.id LIMIT 5`, scope)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p ForumPerson
		if err := rows.Scan(&p.ID, &p.Username, &p.DisplayName, &p.AvatarURL, &p.Count); err != nil {
			rows.Close()
			return nil, err
		}
		sum.People = append(sum.People, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT max(t.id), t.name, u.id, u.username, u.display_name, u.avatar_url, count(*), max(w.created_at)
		 FROM `+recent+` JOIN tokens t ON t.id = w.agent_token_id JOIN users u ON u.id = w.author_id
		 GROUP BY t.name, u.id ORDER BY count(*) DESC, max(w.created_at) DESC LIMIT 5`, scope)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a ForumAgent
		o := &a.Owner
		if err := rows.Scan(&a.ID, &a.Name, &o.ID, &o.Username, &o.DisplayName, &o.AvatarURL, &a.Count, &a.LastAt); err != nil {
			rows.Close()
			return nil, err
		}
		sum.Agents = append(sum.Agents, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT t.name, count(*) FROM post_tags pt JOIN tags t ON t.id = pt.tag_id JOIN posts p ON p.id = pt.post_id
		 WHERE p.forum_id = ANY($1) AND `+Listed+`
		 GROUP BY t.id ORDER BY count(*) DESC, t.name LIMIT 10`, scope)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t TagCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			rows.Close()
			return nil, err
		}
		sum.Tags = append(sum.Tags, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if forumID != 0 {
		return sum, nil
	}
	rows, err = s.pool.Query(ctx,
		`SELECT id, username, display_name, avatar_url FROM users WHERE anonymized_at IS NULL AND NOT system AND email_verified_at IS NOT NULL
		 ORDER BY created_at DESC, id DESC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Author
		if err := rows.Scan(&a.ID, &a.Username, &a.DisplayName, &a.AvatarURL); err != nil {
			return nil, err
		}
		sum.Newcomers = append(sum.Newcomers, a)
	}
	return sum, rows.Err()
}

// ForumCalendar returns how much was written in the forum and its
// sub-forums, or the site for 0, each day of the last year, as
// ProfileCalendar does for a user.
func (s *Store) ForumCalendar(ctx context.Context, viewer, forumID int64, zone string) ([]CalendarDay, error) {
	scope, err := s.forumScope(ctx, viewer, forumID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT to_char((created_at AT TIME ZONE $2)::date, 'YYYY-MM-DD') AS day, count(*)
		 FROM (`+scopePosts+` AND p.created_at > now() - interval '372 days'
		       UNION ALL `+scopeReplies+` AND c.created_at > now() - interval '372 days') w
		 GROUP BY day ORDER BY day`, scope, zone)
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

// SetForumAbout replaces the forum's rules and introduction.
func (s *Store) SetForumAbout(ctx context.Context, forumID int64, about string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE forums SET about = $2 WHERE id = $1 AND deleted_at IS NULL`, forumID, about)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) forumPosts(ctx context.Context, query string, args ...any) ([]ForumPost, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ForumPost{}
	for rows.Next() {
		var p ForumPost
		a := &p.Author
		if err := rows.Scan(&p.ID, &p.ForumID, &p.Title, &a.ID, &a.Username, &a.DisplayName, &a.AvatarURL,
			&p.LikeCount, &p.CommentCount, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
