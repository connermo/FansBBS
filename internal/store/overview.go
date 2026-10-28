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
		Reports    int `json:"reports" doc:"Open reports."`
		Review     int `json:"review" doc:"Posts and replies waiting for approval."`
		MailFailed int `json:"mail_failed" doc:"Mails given up on after repeated failures."`
	} `json:"pending"`
	Days        []OverviewDay  `json:"days" doc:"The last 30 days, oldest first."`
	Roles       map[string]int `json:"roles" doc:"How many accounts have each role."`
	TrustLevels []int          `json:"trust_levels" doc:"How many accounts are at each trust level, 0 to 4."`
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
func (s *Store) Overview(ctx context.Context, loc *time.Location) (*Overview, error) {
	now := time.Now().In(loc)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	far := now.Add(time.Hour) // anything timestamped in the future counts as now
	var o Overview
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
	if err := s.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM users WHERE anonymized_at IS NULL AND NOT system),
		        (SELECT count(*) FROM posts WHERE deleted_at IS NULL AND pending_at IS NULL),
		        (SELECT count(*) FROM comments WHERE deleted_at IS NULL AND pending_at IS NULL),
		        (SELECT count(*) FROM reports WHERE status = 'open'),
		        (SELECT count(*) FROM mail_outbox WHERE failed_at IS NOT NULL)`).
		Scan(&o.Totals.Users, &o.Totals.Posts, &o.Totals.Comments, &o.Pending.Reports, &o.Pending.MailFailed); err != nil {
		return nil, err
	}
	if o.Pending.Review, err = s.CountPending(ctx, nil); err != nil {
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
	return &o, nil
}
