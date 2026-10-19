package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/crypto/bcrypt"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type updateMeInput struct {
	Body struct {
		DisplayName *string `json:"display_name,omitempty" minLength:"1" maxLength:"64"`
		Bio         *string `json:"bio,omitempty" maxLength:"500"`
		AvatarURL   *string `json:"avatar_url,omitempty" maxLength:"100" doc:"The path of an image from POST /api/v1/uploads. Empty goes back to the generated picture."`
		Website     *string `json:"website,omitempty" maxLength:"200" doc:"An http or https address. Empty removes it."`
		GitHub      *string `json:"github,omitempty" pattern:"^([A-Za-z0-9](-?[A-Za-z0-9]){0,38})?$" doc:"A GitHub username. Empty removes it."`
		Location    *string `json:"location,omitempty" maxLength:"64"`
	}
}

type userOutput struct {
	Body store.User
}

type profileInput struct {
	Username string `path:"username" maxLength:"32"`
}

type profileOutput struct {
	Body store.Profile
}

type listUsersInput struct {
	PageInput
	Query  string `query:"q" maxLength:"64" doc:"Part of a username, display name or email."`
	Filter string `query:"filter" enum:"new,staff,suspended,muted,unverified,closed" doc:"Only these: new registered in the last 7 days; staff moderators and administrators; suspended, muted and unverified as they are now; closed accounts."`
}

type userListOutput struct {
	Body struct {
		Items      []store.User `json:"items"`
		NextCursor string       `json:"next_cursor,omitempty"`
	}
}

type renameInput struct {
	Body struct {
		Username string `json:"username" pattern:"^[A-Za-z0-9_-]{3,32}$" doc:"3-32 letters, digits, underscores or hyphens."`
		Password string `json:"password" minLength:"1" maxLength:"72" doc:"The current password."`
	}
}

type userIDInput struct {
	ID int64 `path:"id"`
}

type revokedOutput struct {
	Body struct {
		Revoked int64 `json:"revoked" doc:"How many login sessions were ended."`
	}
}

type updateUserInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Role          *string `json:"role,omitempty" enum:"user,moderator,admin"`
		Username      *string `json:"username,omitempty" pattern:"^[A-Za-z0-9_-]{3,32}$" doc:"Rename the account."`
		MuteDays      *int    `json:"mute_days,omitempty" minimum:"0" maximum:"3650" doc:"Bar the user from posting and replying for this many days. 0 lifts the mute."`
		MuteReason    string  `json:"mute_reason,omitempty" maxLength:"500" doc:"Shown to the user when they try to post."`
		EmailVerified *bool   `json:"email_verified,omitempty" doc:"true marks the user's email address confirmed without the link. false is ignored: a confirmed address is not taken back."`
		Suspended     *bool   `json:"suspended,omitempty" doc:"true bars the account from the site: it cannot log in and its tokens stop working. false lifts the suspension."`
		SuspendDays   int     `json:"suspend_days,omitempty" minimum:"0" maximum:"3650" doc:"With suspended true, lift the suspension by itself after this many days. 0 lasts until lifted."`
		SuspendReason string  `json:"suspend_reason,omitempty" maxLength:"500" doc:"Shown to the account when it tries to log in."`
		TrustLevel    *int    `json:"trust_level,omitempty" minimum:"0" maximum:"4" doc:"Set the trust level by hand; the server stops raising it after that."`
	}
}

// webAddress reports whether s is an http or https address with a host.
func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

// checkUsername refuses the names closed accounts are given, and names
// that are paths of the API.
func checkUsername(name string) error {
	if strings.HasPrefix(strings.ToLower(name), "deleted_") {
		return newError(http.StatusUnprocessableEntity, "username_reserved", "usernames starting with deleted_ are kept for closed accounts")
	}
	// /api/v1/users/search is a path of its own.
	if strings.EqualFold(name, "search") {
		return newError(http.StatusUnprocessableEntity, "username_reserved", "this username is reserved")
	}
	return nil
}

func (s *Server) registerUsers(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/api/v1/me",
		Summary:     "Change your display name, bio, picture or links",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateMeInput) (*userOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		name := in.Body.DisplayName
		if name != nil {
			trimmed := strings.TrimSpace(*name)
			if trimmed == "" {
				return nil, newError(http.StatusUnprocessableEntity, "", "display_name must not be blank")
			}
			name = &trimmed
		}
		if in.Body.AvatarURL != nil {
			if err := s.checkAvatar(ctx, *in.Body.AvatarURL); err != nil {
				return nil, err
			}
		}
		website := in.Body.Website
		if website != nil {
			trimmed := strings.TrimSpace(*website)
			if trimmed != "" && !webAddress(trimmed) {
				return nil, newError(http.StatusUnprocessableEntity, "invalid_website", "website must be an http or https address")
			}
			website = &trimmed
		}
		location := in.Body.Location
		if location != nil {
			trimmed := strings.TrimSpace(*location)
			location = &trimmed
		}
		user, err := s.store.UpdateProfile(ctx, p.User.ID, store.ProfilePatch{
			DisplayName: name, Bio: in.Body.Bio, AvatarURL: in.Body.AvatarURL,
			Website: website, GitHub: in.Body.GitHub, Location: location,
		})
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return &userOutput{Body: *user}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-profile",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}",
		Summary:     "A user's public profile",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *profileInput) (*profileOutput, error) {
		profile, err := s.store.GetProfile(ctx, in.Username)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return &profileOutput{Body: *profile}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-users",
		Method:      http.MethodGet,
		Path:        "/api/v1/users",
		Summary:     "Search users (administrators)",
		Tags:        []string{"users"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *listUsersInput) (*userListOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		users, err := s.store.ListUsers(ctx, strings.TrimSpace(in.Query), in.Filter, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		out := &userListOutput{}
		if len(users) > in.Limit {
			users = users[:in.Limit]
			out.Body.NextCursor = encodeCursor(users[len(users)-1].ID)
		}
		out.Body.Items = users
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-user",
		Method:      http.MethodPatch,
		Path:        "/api/v1/users/{id}",
		Summary:     "Change a user's role, mute or suspend them, or confirm their email (administrators)",
		Tags:        []string{"users"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateUserInput) (*userOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		// An administrator who demoted themselves could leave the site with
		// no one able to undo it.
		if in.ID == currentPrincipal(ctx).User.ID && in.Body.Role != nil && *in.Body.Role != store.RoleAdmin {
			return nil, newError(http.StatusUnprocessableEntity, "own_role", "you cannot remove your own administrator role")
		}
		if in.ID == currentPrincipal(ctx).User.ID && in.Body.Suspended != nil && *in.Body.Suspended {
			return nil, newError(http.StatusUnprocessableEntity, "own_role", "you cannot suspend yourself")
		}
		if in.Body.Username != nil {
			if err := checkUsername(*in.Body.Username); err != nil {
				return nil, err
			}
		}
		patch := store.UserPatch{TrustLevel: in.Body.TrustLevel, Role: in.Body.Role, VerifyEmail: in.Body.EmailVerified != nil && *in.Body.EmailVerified, Username: in.Body.Username}
		if in.Body.Suspended != nil {
			patch.SetSuspended, patch.Suspended, patch.SuspendReason = true, *in.Body.Suspended, strings.TrimSpace(in.Body.SuspendReason)
			if *in.Body.Suspended && in.Body.SuspendDays > 0 {
				until := time.Now().AddDate(0, 0, in.Body.SuspendDays)
				patch.SuspendedUntil = &until
			}
		}
		if days := in.Body.MuteDays; days != nil {
			patch.SetMute = true
			if *days > 0 {
				until := time.Now().AddDate(0, 0, *days)
				patch.MutedUntil = &until
				patch.MuteReason = strings.TrimSpace(in.Body.MuteReason)
			}
		}
		before, err := s.store.GetUser(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		user, err := s.store.UpdateUser(ctx, in.ID, patch)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		s.logUserChanges(ctx, before, user, patch)
		return &userOutput{Body: *user}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "log-out-user",
		Method:      http.MethodPost,
		Path:        "/api/v1/users/{id}/logout",
		Summary:     "Log a user out everywhere (administrators)",
		Description: "Ends every login session of the user. Their agent tokens keep working; revoke those under /api/v1/admin/tokens.",
		Tags:        []string{"users"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *userIDInput) (*revokedOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		user, err := s.store.GetUser(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		n, err := s.store.RevokeSessions(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		s.logAction(ctx, "user.logout", userTarget(user), map[string]any{"sessions": n})
		out := &revokedOutput{}
		out.Body.Revoked = n
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "change-username",
		Method:      http.MethodPut,
		Path:        "/api/v1/me/username",
		Summary:     "Change your username",
		Description: "Needs the current password. A username can be changed once every 7 days; the old one is then free for anyone to take. " +
			"Links to the old profile stop working.",
		Tags:     []string{"me"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *renameInput) (*userOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.checkPassword(ctx, p.User.ID, in.Body.Password); err != nil {
			return nil, err
		}
		if err := checkUsername(in.Body.Username); err != nil {
			return nil, err
		}
		user, err := s.store.RenameSelf(ctx, p.User.ID, in.Body.Username)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return &userOutput{Body: *user}, nil
	})
}

// logUserChanges notes each thing the patch changed about the user, one
// action a thing, with what it was before.
func (s *Server) logUserChanges(ctx context.Context, before, after *store.User, p store.UserPatch) {
	t := userTarget(before)
	if p.Role != nil && *p.Role != before.Role {
		s.logAction(ctx, "user.role", t, map[string]any{"role": after.Role, "previous": before.Role})
	}
	if p.TrustLevel != nil && *p.TrustLevel != before.TrustLevel {
		s.logAction(ctx, "user.trust_level", t, map[string]any{"trust_level": after.TrustLevel, "previous": before.TrustLevel})
	}
	if p.SetMute {
		if p.MutedUntil != nil {
			s.logAction(ctx, "user.mute", t, map[string]any{"until": p.MutedUntil, "reason": p.MuteReason})
		} else if before.MutedUntil != nil {
			s.logAction(ctx, "user.unmute", t, nil)
		}
	}
	if p.SetSuspended {
		if p.Suspended {
			s.logAction(ctx, "user.suspend", t, map[string]any{"until": p.SuspendedUntil, "reason": p.SuspendReason})
		} else if before.SuspendedAt != nil {
			s.logAction(ctx, "user.unsuspend", t, nil)
		}
	}
	if p.VerifyEmail && !before.EmailVerified {
		s.logAction(ctx, "user.verify_email", t, nil)
	}
	if p.Username != nil && *p.Username != before.Username {
		s.logAction(ctx, "user.rename", t, map[string]any{"username": after.Username, "previous": before.Username})
	}
}

// checkPassword confirms the user's current password.
func (s *Server) checkPassword(ctx context.Context, userID int64, password string) error {
	hash, err := s.store.PasswordHash(ctx, userID)
	if err != nil {
		return storeError(ctx, err, "user")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return newError(http.StatusForbidden, "wrong_password", "the password is not right")
	}
	return nil
}

type searchUsersInput struct {
	Query string `query:"q" minLength:"1" maxLength:"64" doc:"Part of a username or display name."`
	Limit int    `query:"limit" minimum:"1" maximum:"20" default:"8"`
}

type searchUsersOutput struct {
	Body struct {
		Items []store.Author `json:"items"`
	}
}

// registerUserSearch lets anyone signed in find people to add or write to,
// by what they start typing.
func (s *Server) registerUserSearch(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "search-users",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/search",
		Summary:     "Find users by part of their name",
		Description: "For picking someone while typing: an exact username first, then usernames starting with the text, then the rest. " +
			"Closed and suspended accounts are left out.",
		Tags:     []string{"users"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *searchUsersInput) (*searchUsersOutput, error) {
		if _, err := requireAuth(ctx); err != nil {
			return nil, err
		}
		items, err := s.store.SearchUsers(ctx, strings.TrimSpace(strings.TrimPrefix(in.Query, "@")), in.Limit)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		out := &searchUsersOutput{}
		out.Body.Items = items
		return out, nil
	})
}
