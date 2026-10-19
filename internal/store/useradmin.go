package store

import (
	"context"
	"errors"
	"time"
)

// A UserDetail is everything an administrator sees about one account: the
// user, where they registered from, what they have done and what they
// belong to.
type UserDetail struct {
	User
	SignupIP string `json:"signup_ip,omitempty"`
	Stats    struct {
		Posts            int        `json:"posts"`
		Comments         int        `json:"comments"`
		LikesGiven       int        `json:"likes_given"`
		LikesReceived    int        `json:"likes_received"`
		ReportsMade      int        `json:"reports_made"`
		ReportsDismissed int        `json:"reports_dismissed" doc:"Of the reports made, how many a moderator dismissed."`
		ReportsReceived  int        `json:"reports_received" doc:"Reports on what the user wrote."`
		Sessions         int        `json:"sessions" doc:"Logins that are still valid."`
		AgentTokens      int        `json:"agent_tokens" doc:"Agent tokens not revoked."`
		LastActiveAt     *time.Time `json:"last_active_at,omitempty" doc:"When the user last read, wrote or liked something."`
	} `json:"stats"`
	Groups          []Group     `json:"groups"`
	Badges          []UserBadge `json:"badges"`
	ModeratedForums []int64     `json:"moderated_forums" doc:"IDs of the forums the user is named a moderator of."`
}

func (s *Store) UserDetail(ctx context.Context, username string) (*UserDetail, error) {
	u, err := s.UserByName(ctx, username)
	if err != nil {
		return nil, err
	}
	d := &UserDetail{User: *u}
	var ip *string
	err = s.pool.QueryRow(ctx,
		`SELECT host(signup_ip),
		        (SELECT count(*) FROM posts WHERE author_id = $1 AND deleted_at IS NULL),
		        (SELECT count(*) FROM comments WHERE author_id = $1 AND deleted_at IS NULL),
		        (SELECT count(*) FROM post_likes WHERE user_id = $1) + (SELECT count(*) FROM comment_likes WHERE user_id = $1),
		        (SELECT count(*) FROM post_likes l JOIN posts p ON p.id = l.post_id WHERE p.author_id = $1)
		          + (SELECT count(*) FROM comment_likes l JOIN comments c ON c.id = l.comment_id WHERE c.author_id = $1),
		        (SELECT count(*) FROM reports WHERE reporter_id = $1),
		        (SELECT count(*) FROM reports WHERE reporter_id = $1 AND status = 'dismissed'),
		        (SELECT count(*) FROM reports r LEFT JOIN posts p ON p.id = r.post_id LEFT JOIN comments c ON c.id = r.comment_id
		           WHERE p.author_id = $1 OR c.author_id = $1),
		        (SELECT count(*) FROM tokens WHERE user_id = $1 AND kind = 'session' AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())),
		        (SELECT count(*) FROM tokens WHERE user_id = $1 AND kind = 'agent' AND revoked_at IS NULL),
		        (SELECT max(t) FROM (
		            SELECT max(read_at) AS t FROM post_reads WHERE user_id = $1
		            UNION ALL SELECT max(created_at) FROM posts WHERE author_id = $1
		            UNION ALL SELECT max(created_at) FROM comments WHERE author_id = $1
		            UNION ALL SELECT max(created_at) FROM post_likes WHERE user_id = $1) a)
		 FROM users WHERE id = $1`, u.ID).
		Scan(&ip, &d.Stats.Posts, &d.Stats.Comments, &d.Stats.LikesGiven, &d.Stats.LikesReceived, &d.Stats.ReportsMade,
			&d.Stats.ReportsDismissed, &d.Stats.ReportsReceived, &d.Stats.Sessions, &d.Stats.AgentTokens, &d.Stats.LastActiveAt)
	if err != nil {
		return nil, err
	}
	if ip != nil {
		d.SignupIP = *ip
	}
	if d.Groups, err = s.ListGroups(ctx, u.ID); err != nil {
		return nil, err
	}
	if d.Badges, err = s.UserBadges(ctx, u.Username); err != nil {
		return nil, err
	}
	if d.ModeratedForums, err = s.ModeratedForums(ctx, u.ID); err != nil {
		return nil, err
	}
	if d.ModeratedForums == nil {
		d.ModeratedForums = []int64{}
	}
	return d, nil
}

// User filters for ListUsers.
const (
	UsersAll        = ""
	UsersNew        = "new"        // registered in the last 7 days
	UsersStaff      = "staff"      // moderators and administrators
	UsersSuspended  = "suspended"  // barred from the site now
	UsersMuted      = "muted"      // may not write now
	UsersUnverified = "unverified" // address not confirmed
	UsersClosed     = "closed"     // anonymized
)

// userFilter is the SQL condition of each filter, on users u.
var userFilter = map[string]string{
	UsersAll:        "true",
	UsersNew:        "u.created_at > now() - interval '7 days'",
	UsersStaff:      "u.role <> 'user'",
	UsersSuspended:  "u.suspended_at IS NOT NULL AND (u.suspended_until IS NULL OR u.suspended_until > now())",
	UsersMuted:      "u.muted_until > now()",
	UsersUnverified: "u.email_verified_at IS NULL AND u.anonymized_at IS NULL",
	UsersClosed:     "u.anonymized_at IS NOT NULL",
}

// ListUsers returns users whose username, display name or email contains
// query (all users when it is empty), of the filter, newest first, with
// IDs below before.
func (s *Store) ListUsers(ctx context.Context, query, filter string, before int64, limit int) ([]User, error) {
	cond, ok := userFilter[filter]
	if !ok {
		return nil, errors.New("unknown user filter " + filter)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+userColumns+` FROM users u
		 WHERE ($1 = '' OR strpos(lower(username), lower($1)) > 0 OR strpos(lower(display_name), lower($1)) > 0
		        OR strpos(lower(email), lower($1)) > 0)
		   AND ($2::bigint = 0 OR id < $2) AND `+cond+`
		 ORDER BY id DESC LIMIT $3`, query, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}

// EachUser calls fn with every user, oldest first, until it returns an
// error.
func (s *Store) EachUser(ctx context.Context, fn func(*User) error) error {
	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM users u ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return err
		}
		if err := fn(u); err != nil {
			return err
		}
	}
	return rows.Err()
}
