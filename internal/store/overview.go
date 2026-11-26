package store

import (
	"context"
	"time"
)

// An Overview is how the site is doing, for the first page of the admin
// pages: what happened today, this week and this month, what waits for
// someone, and a day-by-day month.
type Overview struct {
	Today OverviewCounts `json:"today" doc:"Since midnight in the zone asked for."`
	Week  OverviewCounts `json:"week" doc:"The last 7 days."`
	Month OverviewCounts `json:"month" doc:"The last 30 days."`
	// Totals are of everything on the site now.
	Totals struct {
		Users    int `json:"users"`
		Posts    int `json:"posts"`
		Comments int `json:"comments"`
	} `json:"totals"`
	// Pending is what waits for a moderator or administrator.
	Pending struct {
		Reports        int        `json:"reports" doc:"Open reports."`
		Review         int        `json:"review" doc:"Posts and replies waiting for approval."`
		OldestReportAt *time.Time `json:"oldest_report_at,omitempty"`
		OldestReviewAt *time.Time `json:"oldest_review_at,omitempty"`
		MailFailed     int        `json:"mail_failed" doc:"Mails given up on after repeated failures."`
	} `json:"pending"`
	WeekComparison struct {
		Current  OverviewCounts `json:"current"`
		Previous OverviewCounts `json:"previous"`
	} `json:"week_comparison"`
	Unanswered struct {
		Total int                      `json:"total"`
		Items []OverviewUnansweredPost `json:"items"`
	} `json:"unanswered"`
	Forums    []OverviewForum `json:"forums"`
	Newcomers struct {
		Eligible     int `json:"eligible"`
		Participated int `json:"participated"`
	} `json:"newcomers"`
	GeneratedAt time.Time      `json:"generated_at"`
	Days        []OverviewDay  `json:"days" doc:"The last 30 days, oldest first."`
	Roles       map[string]int `json:"roles" doc:"How many accounts have each role."`
	TrustLevels []int          `json:"trust_levels" doc:"How many accounts are at each trust level, 0 to 4."`
}

type OverviewUnansweredPost struct {
	ID        int64     `json:"id"`
	ForumID   int64     `json:"forum_id"`
	ForumName string    `json:"forum_name"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

type OverviewForum struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Posts        int    `json:"posts"`
	Comments     int    `json:"comments"`
	Contributors int    `json:"contributors"`
}

type OverviewCounts struct {
	Signups  int `json:"signups"`
	Posts    int `json:"posts"`
	Comments int `json:"comments"`
	Likes    int `json:"likes"`
	// Active is how many accounts read, wrote or liked something.
	Active int `json:"active"`
}

type OverviewDay struct {
	Day      string `json:"day" doc:"YYYY-MM-DD in the zone asked for."`
	Signups  int    `json:"signups"`
	Posts    int    `json:"posts"`
	Comments int    `json:"comments"`
	Active   int    `json:"active"`
}

// counts of what happened between from and to, to being now when zero.
const overviewCounts = `
	SELECT (SELECT count(*) FROM users WHERE created_at >= $1 AND created_at < $2 AND NOT system),
	       (SELECT count(*) FROM posts WHERE created_at >= $1 AND created_at < $2 AND deleted_at IS NULL),
	       (SELECT count(*) FROM comments WHERE created_at >= $1 AND created_at < $2 AND deleted_at IS NULL),
	       (SELECT count(*) FROM post_likes WHERE created_at >= $1 AND created_at < $2)
	         + (SELECT count(*) FROM comment_likes WHERE created_at >= $1 AND created_at < $2),
	       (SELECT count(DISTINCT user_id) FROM (
	            SELECT user_id FROM post_reads WHERE read_at >= $1 AND read_at < $2
	            UNION SELECT author_id FROM posts WHERE created_at >= $1 AND created_at < $2
	            UNION SELECT author_id FROM comments WHERE created_at >= $1 AND created_at < $2
	            UNION SELECT user_id FROM post_likes WHERE created_at >= $1 AND created_at < $2
	            UNION SELECT user_id FROM comment_likes WHERE created_at >= $1 AND created_at < $2) a)`

func (s *Store) overviewCounts(ctx context.Context, from, to time.Time) (OverviewCounts, error) {
	var c OverviewCounts
	err := s.pool.QueryRow(ctx, overviewCounts, from, to).Scan(&c.Signups, &c.Posts, &c.Comments, &c.Likes, &c.Active)
	return c, err
}

// Overview gathers the site's figures, with days cut at midnight in loc.
func (s *Store) Overview(ctx context.Context, loc *time.Location, viewer int64) (*Overview, error) {
	now := time.Now().In(loc)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	far := now.Add(time.Hour) // anything timestamped in the future counts as now
	o := Overview{GeneratedAt: now}
	var err error
	if o.Today, err = s.overviewCounts(ctx, midnight, far); err != nil {
		return nil, err
	}
	if o.Week, err = s.overviewCounts(ctx, now.AddDate(0, 0, -7), far); err != nil {
		return nil, err
	}
	if o.Month, err = s.overviewCounts(ctx, now.AddDate(0, 0, -30), far); err != nil {
		return nil, err
	}
	weekStart := midnight.AddDate(0, 0, -7)
	if o.WeekComparison.Current, err = s.overviewCounts(ctx, weekStart, midnight); err != nil {
		return nil, err
	}
	if o.WeekComparison.Previous, err = s.overviewCounts(ctx, midnight.AddDate(0, 0, -14), weekStart); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM users WHERE anonymized_at IS NULL AND NOT system),
		        (SELECT count(*) FROM posts WHERE deleted_at IS NULL AND pending_at IS NULL),
		        (SELECT count(*) FROM comments WHERE deleted_at IS NULL AND pending_at IS NULL),
		        (SELECT count(*) FROM reports WHERE status = 'open'),
		        (SELECT min(created_at) FROM reports WHERE status = 'open'),
		        (SELECT count(*) FROM mail_outbox WHERE failed_at IS NOT NULL)`).
		Scan(&o.Totals.Users, &o.Totals.Posts, &o.Totals.Comments, &o.Pending.Reports, &o.Pending.OldestReportAt, &o.Pending.MailFailed); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*), min(pending_at) FROM (`+reviewSelect+`) r`).
		Scan(&o.Pending.Review, &o.Pending.OldestReviewAt); err != nil {
		return nil, err
	}

	o.Roles = map[string]int{}
	rows, err := s.pool.Query(ctx, `SELECT role, count(*) FROM users WHERE anonymized_at IS NULL AND NOT system GROUP BY role`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var role string
		var n int
		if err := rows.Scan(&role, &n); err != nil {
			rows.Close()
			return nil, err
		}
		o.Roles[role] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	o.TrustLevels = make([]int, 5)
	rows, err = s.pool.Query(ctx, `SELECT trust_level, count(*) FROM users WHERE anonymized_at IS NULL AND NOT system GROUP BY trust_level`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var level, n int
		if err := rows.Scan(&level, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if level >= 0 && level < 5 {
			o.TrustLevels[level] = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// A month of days, each a window of its own; thirty cheap queries
	// rather than one that is hard to read.
	o.Days = make([]OverviewDay, 0, 30)
	for i := 29; i >= 0; i-- {
		start := midnight.AddDate(0, 0, -i)
		c, err := s.overviewCounts(ctx, start, start.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		o.Days = append(o.Days, OverviewDay{Day: start.Format("2006-01-02"), Signups: c.Signups, Posts: c.Posts, Comments: c.Comments, Active: c.Active})
	}
	if err := s.overviewContent(ctx, &o, viewer, weekStart, midnight); err != nil {
		return nil, err
	}
	// Include 30 signup dates whose users have all had a full week to participate.
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE EXISTS (
			SELECT 1 FROM posts p WHERE p.author_id = u.id AND `+Listed+`
			  AND p.created_at >= u.created_at AND p.created_at < u.created_at + interval '168 hours'
		) OR EXISTS (
			SELECT 1 FROM comments c JOIN posts p ON p.id = c.post_id
			WHERE c.author_id = u.id AND `+liveComment+` AND `+Listed+`
			  AND c.created_at >= u.created_at AND c.created_at < u.created_at + interval '168 hours'
		))
		FROM users u WHERE NOT u.system AND u.anonymized_at IS NULL
		  AND u.created_at >= $1 AND u.created_at < $2
		  AND u.created_at <= $3::timestamptz - interval '168 hours'`,
		midnight.AddDate(0, 0, -37), weekStart, midnight).
		Scan(&o.Newcomers.Eligible, &o.Newcomers.Participated); err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *Store) overviewContent(ctx context.Context, o *Overview, viewer int64, from, to time.Time) error {
	o.Unanswered.Items = []OverviewUnansweredPost{}
	rows, err := s.pool.Query(ctx, `
		SELECT p.id, p.forum_id, f.name, p.title, p.created_at, count(*) OVER ()
		FROM posts p JOIN forums f ON f.id = p.forum_id
		WHERE `+Listed+` AND `+readable("$1")+`
		  AND p.created_at <= $2 AND p.comment_count = 0
		  AND p.closed_at IS NULL AND p.archived_at IS NULL
		  AND (p.close_at IS NULL OR p.close_at > $3)
		ORDER BY p.created_at DESC, p.id DESC LIMIT 10`, viewer, o.GeneratedAt.Add(-24*time.Hour), o.GeneratedAt)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var post OverviewUnansweredPost
		if err := rows.Scan(&post.ID, &post.ForumID, &post.ForumName, &post.Title, &post.CreatedAt, &o.Unanswered.Total); err != nil {
			return err
		}
		o.Unanswered.Items = append(o.Unanswered.Items, post)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	o.Forums = []OverviewForum{}
	forumRows, err := s.pool.Query(ctx, `
		WITH visible_forums AS (SELECT forum_id FROM forum_permits($1) WHERE view),
		activity AS (
			SELECT p.forum_id, p.author_id, true AS is_post FROM posts p
			JOIN visible_forums v ON v.forum_id = p.forum_id
			WHERE `+Listed+` AND p.created_at >= $2 AND p.created_at < $3
			UNION ALL
			SELECT p.forum_id, c.author_id, false FROM comments c
			JOIN posts p ON p.id = c.post_id JOIN visible_forums v ON v.forum_id = p.forum_id
			WHERE `+Listed+` AND `+liveComment+` AND c.created_at >= $2 AND c.created_at < $3
		)
		SELECT f.id, f.name, count(*) FILTER (WHERE a.is_post),
		       count(*) FILTER (WHERE NOT a.is_post), count(DISTINCT a.author_id)
		FROM visible_forums v JOIN forums f ON f.id = v.forum_id LEFT JOIN activity a ON a.forum_id = f.id
		GROUP BY f.id ORDER BY count(a.author_id) DESC, f.id`, viewer, from, to)
	if err != nil {
		return err
	}
	defer forumRows.Close()
	for forumRows.Next() {
		var forum OverviewForum
		if err := forumRows.Scan(&forum.ID, &forum.Name, &forum.Posts, &forum.Comments, &forum.Contributors); err != nil {
			return err
		}
		o.Forums = append(o.Forums, forum)
	}
	return forumRows.Err()
}
