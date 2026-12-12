package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const userColumns = `id, username, email, email_verified_at IS NOT NULL, display_name, bio, avatar_url, role, muted_until, mute_reason, suspended_at, suspended_until, suspend_reason, anonymized_at IS NOT NULL, trust_level, created_at, website, github, location`

// fields are where a row of userColumns is scanned to, in order.
func (u *User) fields() []any {
	return []any{&u.ID, &u.Username, &u.Email, &u.EmailVerified, &u.DisplayName, &u.Bio, &u.AvatarURL, &u.Role, &u.MutedUntil, &u.MuteReason, &u.SuspendedAt, &u.SuspendedUntil, &u.SuspendReason, &u.Anonymized, &u.TrustLevel, &u.CreatedAt, &u.Website, &u.GitHub, &u.Location}
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

type NewUser struct {
	Username, Email, DisplayName, PasswordHash string
	// Verified marks the address confirmed from the start, as on a site that
	// sends no mail.
	Verified bool
	// InviteHash is the invite the registration comes with, if any. The
	// invite is spent along with creating the account.
	InviteHash string
	// SignupIP is the address the account is registered from, if known.
	SignupIP string
}

const firstUserLockKey int64 = 0x6662735f75736572 // "fbs_user"

// HasUsers tells whether any non-system user has registered on the site.
func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE NOT system)`).Scan(&exists)
	return exists, err
}

// CreateUser adds an account. The very first non-system user registered on a
// fresh site automatically becomes an administrator.
func (s *Store) CreateUser(ctx context.Context, n NewUser) (*User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if n.InviteHash != "" {
		tag, err := tx.Exec(ctx,
			`UPDATE invites SET uses = uses + 1 WHERE code_hash = $1 AND `+inviteUsable, n.InviteHash)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, ErrInvalidInvite
		}
	}
	role := RoleUser
	var hasUsers bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE NOT system)`).Scan(&hasUsers); err != nil {
		return nil, err
	}
	if !hasUsers {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, firstUserLockKey); err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE NOT system)`).Scan(&hasUsers); err != nil {
			return nil, err
		}
		if !hasUsers {
			role = RoleAdmin
		}
	}
	u, err := scanUser(tx.QueryRow(ctx,
		`INSERT INTO users (username, email, display_name, password_hash, email_verified_at, signup_ip, role)
		 VALUES ($1, $2, $3, $4, CASE WHEN $5 THEN now() END, NULLIF($6, '')::inet, $7) RETURNING `+userColumns,
		n.Username, n.Email, n.DisplayName, n.PasswordHash, n.Verified, n.SignupIP, role))
	if constraint, ok := uniqueViolation(err); ok {
		if constraint == "users_email_key" {
			return nil, &ConflictError{Field: "email"}
		}
		return nil, &ConflictError{Field: "username"}
	}
	if err != nil {
		return nil, err
	}
	return u, tx.Commit(ctx)
}

// SignupsSince counts the accounts registered since then from the network
// of ip with the given prefix length: the address itself at 32 bits for
// IPv4 or 128 for IPv6.
func (s *Store) SignupsSince(ctx context.Context, ip string, bits int, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM users
		 WHERE signup_ip IS NOT NULL AND created_at > $3 AND signup_ip <<= set_masklen($1::inet, $2)::cidr`,
		ip, bits, since).Scan(&n)
	return n, err
}

// SiteUser is the site's own account, which its agents belong to, made
// the first time it is asked for when make is set.
func (s *Store) SiteUser(ctx context.Context, make bool) (*User, error) {
	if make {
		// Named site, or site- and a few letters when someone has that.
		if _, err := s.pool.Exec(ctx, `INSERT INTO users (username, email, display_name, password_hash, email_verified_at, trust_level, trust_level_locked, system)
		 SELECT n, n || '@system.invalid', '站务', '', now(), 4, true, true
		 FROM (SELECT CASE WHEN EXISTS (SELECT 1 FROM users WHERE lower(username) = 'site') THEN 'site-' || substr(md5(random()::text), 1, 6) ELSE 'site' END AS n) x
		 ON CONFLICT (system) WHERE system DO NOTHING`); err != nil {
			return nil, err
		}
	}
	var u User
	err := s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE system`).Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

// ForumWithin reports whether the forum is one of ids or sits under one.
func (s *Store) ForumWithin(ctx context.Context, forumID int64, ids []int64) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forums WHERE id = $1 AND (id = ANY($2) OR parent_id = ANY($2)))`, forumID, ids).Scan(&ok)
	return ok, err
}

// UserForLogin finds a user by username or email and returns the stored
// password hash alongside.
func (s *Store) UserForLogin(ctx context.Context, login string) (*User, string, error) {
	var u User
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT `+userColumns+`, password_hash FROM users
		 WHERE lower(username) = lower($1) OR lower(email) = lower($1)`, login).
		Scan(append(u.fields(), &hash)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &u, hash, nil
}

func (s *Store) SetUserRole(ctx context.Context, username, role string) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET role = $2 WHERE lower(username) = lower($1) RETURNING `+userColumns,
		username, role))
}

const tokenColumns = `id, kind, name, token_prefix, scopes, expires_at, revoked_at, last_used_at, created_at`

// lastUsedGranularity bounds how often a token's last_used_at is rewritten,
// so that a busy token does not cause a write on every request.
const lastUsedGranularity = time.Minute

// ProfilePatch changes what is set; nil fields stay as they are.
type ProfilePatch struct {
	DisplayName *string
	Bio         *string
	AvatarURL   *string
	Website     *string
	GitHub      *string
	Location    *string
}

func (s *Store) UpdateProfile(ctx context.Context, userID int64, p ProfilePatch) (*User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET display_name = COALESCE($2, display_name), bio = COALESCE($3, bio),
		        avatar_url = COALESCE($4, avatar_url), website = COALESCE($5, website), github = COALESCE($6, github),
		        location = COALESCE($7, location)
		 WHERE id = $1 RETURNING `+userColumns, userID, p.DisplayName, p.Bio, p.AvatarURL, p.Website, p.GitHub, p.Location))
}

func (s *Store) GetProfile(ctx context.Context, username string) (*Profile, error) {
	p := Profile{ProfileLinks: &ProfileLinks{}}
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, display_name, bio, avatar_url, role, trust_level, created_at, website, github, location
		 FROM users WHERE lower(username) = lower($1)`,
		username).Scan(&p.ID, &p.Username, &p.DisplayName, &p.Bio, &p.AvatarURL, &p.Role, &p.TrustLevel, &p.CreatedAt,
		&p.Website, &p.GitHub, &p.Location)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

type UserPatch struct {
	Role *string
	// SetMute changes the mute; MutedUntil nil then lifts it.
	SetMute    bool
	MutedUntil *time.Time
	MuteReason string
	// VerifyEmail marks the address confirmed.
	VerifyEmail bool
	// SetSuspended changes the suspension; Suspended false then lifts it.
	SetSuspended bool
	Suspended    bool
	// SuspendedUntil ends the suspension by itself; nil lasts until lifted.
	SuspendedUntil *time.Time
	SuspendReason  string
	// Username renames the account.
	Username *string
	// TrustLevel sets the level by hand; the server no longer moves it.
	TrustLevel *int
}

func (s *Store) UpdateUser(ctx context.Context, id int64, p UserPatch) (*User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET role = COALESCE($2, role),
		        muted_until = CASE WHEN $3 THEN $4::timestamptz ELSE muted_until END,
		        mute_reason = CASE WHEN NOT $3 THEN mute_reason WHEN $4::timestamptz IS NULL THEN '' ELSE $5 END,
		        email_verified_at = CASE WHEN $6 THEN COALESCE(email_verified_at, now()) ELSE email_verified_at END,
		        suspended_at = CASE WHEN NOT $7 THEN suspended_at WHEN $8 THEN now() END,
		        suspended_until = CASE WHEN NOT $7 THEN suspended_until WHEN $8 THEN $9::timestamptz END,
		        suspend_reason = CASE WHEN NOT $7 THEN suspend_reason WHEN $8 THEN $10 ELSE '' END,
		        username = COALESCE($11, username),
		        trust_level = COALESCE($12, trust_level), trust_level_locked = trust_level_locked OR $12 IS NOT NULL
		 WHERE id = $1 RETURNING `+userColumns, id, p.Role, p.SetMute, p.MutedUntil, p.MuteReason, p.VerifyEmail,
		p.SetSuspended, p.Suspended, p.SuspendedUntil, p.SuspendReason, p.Username, p.TrustLevel))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "username"}
	}
	return u, err
}

// usernameGap is how long a user waits between changing their own username.
const usernameGap = 7 * 24 * time.Hour

// RenameSelf changes the user's own username, at most once in usernameGap.
func (s *Store) RenameSelf(ctx context.Context, userID int64, username string) (*User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`UPDATE users SET username = $2,
		        username_changed_at = CASE WHEN username = $2 THEN username_changed_at ELSE now() END
		 WHERE id = $1 AND (username = $2 OR username_changed_at IS NULL OR username_changed_at < now() - $3::interval)
		 RETURNING `+userColumns, userID, username, usernameGap))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "username"}
	}
	if errors.Is(err, ErrNotFound) {
		return nil, ErrTooSoon
	}
	return u, err
}

// RevokeSessions logs the user out everywhere. Agent tokens keep working:
// they are revoked one by one.
func (s *Store) RevokeSessions(ctx context.Context, userID int64) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE tokens SET revoked_at = now() WHERE user_id = $1 AND kind = $2 AND revoked_at IS NULL`, userID, TokenSession)
	return tag.RowsAffected(), err
}

// AuthoredSince counts the posts, or with replies set the replies, a user
// has made since then, deleted ones too.
func (s *Store) AuthoredSince(ctx context.Context, userID int64, replies bool, since time.Time) (int, error) {
	table := "posts"
	if replies {
		table = "comments"
	}
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM `+table+` WHERE author_id = $1 AND created_at > $2`, userID, since).Scan(&n)
	return n, err
}

// SameSignupIP reports whether both accounts registered from the same
// address, as far as it was recorded.
func (s *Store) SameSignupIP(ctx context.Context, a, b int64) (bool, error) {
	var same bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users x JOIN users y ON y.signup_ip = x.signup_ip WHERE x.id = $1 AND y.id = $2)`, a, b).Scan(&same)
	return same, err
}
