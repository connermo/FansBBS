package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// What a profile shows beyond the user: counts of what they did, where and
// with which agents, the posts they put first, a calendar of their days,
// and who follows whom. Only what the viewer may read is counted.

var (
	// ErrBadPin is returned for a post to pin that is not the user's own,
	// or not listed.
	ErrBadPin = errors.New("not a listed post of yours")
	// ErrSelfFollow is returned for following oneself.
	ErrSelfFollow = errors.New("cannot follow yourself")
)

// MaxPins is how many posts a user may put first on their profile.
const MaxPins = 3

type ProfileSummary struct {
	Posts          int            `json:"posts"`
	Replies        int            `json:"replies"`
	LikesReceived  int            `json:"likes_received" doc:"Likes on their posts and replies."`
	KnowledgePosts int            `json:"knowledge_posts" doc:"Their posts taken into the knowledge base."`
	LastActiveAt   *time.Time     `json:"last_active_at,omitempty" doc:"When they last posted or replied."`
	Followers      int            `json:"followers"`
	Following      int            `json:"following"`
	Followed       bool           `json:"followed" doc:"The viewer follows them."`
	Forums         []ProfileForum `json:"forums" doc:"The forums they write in most, up to three."`
	Agents         []ProfileAgent `json:"agents" doc:"Their agents that wrote something, latest first. Tokens of the same name count as one agent."`
	Featured       []ProfilePost  `json:"featured" doc:"The posts they pinned, or else their most liked, up to three."`
}

type ProfileForum struct {
	ForumID int64 `json:"forum_id"`
	Count   int   `json:"count" doc:"Posts and replies."`
}

type ProfileAgent struct {
	ID      int64     `json:"id" doc:"The latest token of the name."`
	Name    string    `json:"name"`
	Posts   int       `json:"posts"`
	Replies int       `json:"replies"`
	LastAt  time.Time `json:"last_at"`
}

type ProfilePost struct {
	ID           int64     `json:"id"`
	ForumID      int64     `json:"forum_id"`
	Title        string    `json:"title"`
	LikeCount    int       `json:"like_count"`
	CommentCount int       `json:"comment_count"`
	CreatedAt    time.Time `json:"created_at"`
	Pinned       bool      `json:"pinned" doc:"Pinned by the user, rather than picked for its likes."`
}

func (s *Store) userID(ctx context.Context, username string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(username) = lower($1)`, username).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// readableIDs returns the forums the viewer may view, for queries that
// look at them more than once.
func (s *Store) readableIDs(ctx context.Context, viewer int64) ([]int64, error) {
	ids := []int64{}
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(array_agg(forum_id), '{}') FROM forum_permits($1) WHERE view`, viewer).Scan(&ids)
	return ids, err
}

// The user's ($1) listed posts and live replies in the forums $2.
const (
	profilePosts = `SELECT p.id, p.forum_id, p.like_count, p.kb_status, p.agent_token_id, p.created_at
		FROM posts p WHERE p.author_id = $1 AND ` + Listed + ` AND p.forum_id = ANY($2)`
	profileReplies = `SELECT c.id, p.forum_id, c.like_count, c.agent_token_id, c.created_at
		FROM comments c JOIN posts p ON p.id = c.post_id
		WHERE c.author_id = $1 AND ` + liveComment + ` AND ` + Listed + ` AND p.forum_id = ANY($2)`
)

// ProfileSummary returns what the user's profile shows, for the viewer.
func (s *Store) ProfileSummary(ctx context.Context, viewer int64, username string) (*ProfileSummary, error) {
	id, err := s.userID(ctx, username)
	if err != nil {
		return nil, err
	}
	forums, err := s.readableIDs(ctx, viewer)
	if err != nil {
		return nil, err
	}
	sum := &ProfileSummary{Forums: []ProfileForum{}, Agents: []ProfileAgent{}, Featured: []ProfilePost{}}
	err = s.pool.QueryRow(ctx,
		`WITH mine AS (`+profilePosts+`), replies AS (`+profileReplies+`)
		 SELECT (SELECT count(*) FROM mine), (SELECT count(*) FROM replies),
		        (SELECT COALESCE(sum(like_count), 0) FROM mine) + (SELECT COALESCE(sum(like_count), 0) FROM replies),
		        (SELECT count(*) FROM mine WHERE kb_status = 'indexed'),
		        GREATEST((SELECT max(created_at) FROM mine), (SELECT max(created_at) FROM replies)),
		        (SELECT count(*) FROM follows WHERE followee_id = $1), (SELECT count(*) FROM follows WHERE follower_id = $1),
		        EXISTS (SELECT 1 FROM follows WHERE follower_id = $3 AND followee_id = $1)`, id, forums, viewer).
		Scan(&sum.Posts, &sum.Replies, &sum.LikesReceived, &sum.KnowledgePosts, &sum.LastActiveAt,
			&sum.Followers, &sum.Following, &sum.Followed)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT forum_id, count(*) FROM (SELECT forum_id FROM (`+profilePosts+`) a UNION ALL SELECT forum_id FROM (`+profileReplies+`) b) w
		 GROUP BY forum_id ORDER BY count(*) DESC, forum_id LIMIT 3`, id, forums)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var f ProfileForum
		if err := rows.Scan(&f.ForumID, &f.Count); err != nil {
			rows.Close()
			return nil, err
		}
		sum.Forums = append(sum.Forums, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT max(t.id), t.name, count(*) FILTER (WHERE w.post), count(*) FILTER (WHERE NOT w.post), max(w.created_at)
		 FROM (SELECT agent_token_id, created_at, true AS post FROM (`+profilePosts+`) a
		       UNION ALL SELECT agent_token_id, created_at, false FROM (`+profileReplies+`) b) w
		 JOIN tokens t ON t.id = w.agent_token_id
		 GROUP BY t.name ORDER BY max(w.created_at) DESC LIMIT 20`, id, forums)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a ProfileAgent
		if err := rows.Scan(&a.ID, &a.Name, &a.Posts, &a.Replies, &a.LastAt); err != nil {
			rows.Close()
			return nil, err
		}
		sum.Agents = append(sum.Agents, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// The pinned posts, or the most liked when none of them is to be seen.
	rows, err = s.pool.Query(ctx,
		`WITH pinned AS (
			SELECT p.id, p.forum_id, p.title, p.like_count, p.comment_count, p.created_at, true AS pinned, pin.position AS rank
			FROM profile_pins pin JOIN posts p ON p.id = pin.post_id
			WHERE pin.user_id = $1 AND p.author_id = $1 AND `+Listed+` AND p.forum_id = ANY($2))
		 SELECT id, forum_id, title, like_count, comment_count, created_at, pinned FROM (
			SELECT * FROM pinned
			UNION ALL
			SELECT * FROM (
				SELECT p.id, p.forum_id, p.title, p.like_count, p.comment_count, p.created_at, false, 0
				FROM posts p WHERE p.author_id = $1 AND `+Listed+` AND p.forum_id = ANY($2) AND p.like_count > 0
				  AND NOT EXISTS (SELECT 1 FROM pinned)
				ORDER BY p.like_count DESC, p.id DESC LIMIT 3) liked) f
		 ORDER BY pinned DESC, rank, like_count DESC, id DESC`, id, forums)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProfilePost
		if err := rows.Scan(&p.ID, &p.ForumID, &p.Title, &p.LikeCount, &p.CommentCount, &p.CreatedAt, &p.Pinned); err != nil {
			return nil, err
		}
		sum.Featured = append(sum.Featured, p)
	}
	return sum, rows.Err()
}

type CalendarDay struct {
	Date  string `json:"date" doc:"YYYY-MM-DD in the time zone asked for."`
	Count int    `json:"count" doc:"Posts and replies."`
}

// ProfileCalendar returns how much the user wrote each day of the last
// year, days in the time zone zone, leaving out days without anything.
func (s *Store) ProfileCalendar(ctx context.Context, viewer int64, username, zone string) ([]CalendarDay, error) {
	id, err := s.userID(ctx, username)
	if err != nil {
		return nil, err
	}
	forums, err := s.readableIDs(ctx, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT to_char((created_at AT TIME ZONE $3)::date, 'YYYY-MM-DD') AS day, count(*)
		 FROM (SELECT created_at FROM (`+profilePosts+`) a UNION ALL SELECT created_at FROM (`+profileReplies+`) b) w
		 WHERE created_at > now() - interval '372 days'
		 GROUP BY day ORDER BY day`, id, forums, zone)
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

// ProfilePins returns the posts the user pinned, in order.
func (s *Store) ProfilePins(ctx context.Context, userID int64) ([]int64, error) {
	ids := []int64{}
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(array_agg(post_id ORDER BY position), '{}') FROM profile_pins WHERE user_id = $1`, userID).Scan(&ids)
	return ids, err
}

// SetProfilePins makes ids, up to MaxPins of the user's listed posts, the
// posts pinned to their profile, in that order.
func (s *Store) SetProfilePins(ctx context.Context, userID int64, ids []int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var mine int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM posts p WHERE p.id = ANY($1) AND p.author_id = $2 AND `+Listed, ids, userID).
		Scan(&mine); err != nil {
		return err
	}
	if mine != len(ids) {
		return ErrBadPin
	}
	if _, err := tx.Exec(ctx, `DELETE FROM profile_pins WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO profile_pins (user_id, post_id, position) SELECT $1, id, n FROM unnest($2::bigint[]) WITH ORDINALITY AS t(id, n)`,
		userID, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetFollow makes the follower follow the user named, or stop.
func (s *Store) SetFollow(ctx context.Context, follower int64, username string, on bool) error {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(username) = lower($1) AND anonymized_at IS NULL`, username).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if id == follower {
		return ErrSelfFollow
	}
	if on {
		_, err = s.pool.Exec(ctx, `INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, follower, id)
	} else {
		_, err = s.pool.Exec(ctx, `DELETE FROM follows WHERE follower_id = $1 AND followee_id = $2`, follower, id)
	}
	return err
}

// Follow is someone in a list of followers or of those followed.
type Follow struct {
	Profile
	FollowedAt time.Time `json:"followed_at"`
}

// ListFollows returns who follows the user named (followers) or whom they
// follow, latest first, from offset on.
func (s *Store) ListFollows(ctx context.Context, username string, followers bool, offset, limit int) ([]Follow, error) {
	id, err := s.userID(ctx, username)
	if err != nil {
		return nil, err
	}
	them, me := "follower_id", "followee_id"
	if !followers {
		them, me = me, them
	}
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, u.display_name, u.bio, u.avatar_url, u.role, u.trust_level, u.created_at, f.created_at
		 FROM follows f JOIN users u ON u.id = f.`+them+`
		 WHERE f.`+me+` = $1 ORDER BY f.created_at DESC, u.id OFFSET $2 LIMIT $3`, id, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Follow{}
	for rows.Next() {
		var f Follow
		if err := rows.Scan(&f.ID, &f.Username, &f.DisplayName, &f.Bio, &f.AvatarURL, &f.Role, &f.TrustLevel, &f.CreatedAt, &f.FollowedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
