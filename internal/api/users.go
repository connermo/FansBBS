package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type updateMeInput struct {
	Body struct {
		DisplayName *string `json:"display_name,omitempty" minLength:"1" maxLength:"64"`
		Bio         *string `json:"bio,omitempty" maxLength:"500"`
		AvatarURL   *string `json:"avatar_url,omitempty" maxLength:"100" doc:"The path of an image from POST /api/v1/uploads. Empty goes back to the generated picture."`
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
	Query string `query:"q" maxLength:"64" doc:"Part of a username, display name or email."`
}

type userListOutput struct {
	Body struct {
		Items      []store.User `json:"items"`
		NextCursor string       `json:"next_cursor,omitempty"`
	}
}

type updateUserInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Role          *string `json:"role,omitempty" enum:"user,moderator,admin"`
		MuteDays      *int    `json:"mute_days,omitempty" minimum:"0" maximum:"3650" doc:"Bar the user from posting and replying for this many days. 0 lifts the mute."`
		EmailVerified *bool   `json:"email_verified,omitempty" doc:"true marks the user's email address confirmed without the link. false is ignored: a confirmed address is not taken back."`
		Suspended     *bool   `json:"suspended,omitempty" doc:"true bars the account from the site: it cannot log in and its tokens stop working. false lifts the suspension."`
		SuspendReason string  `json:"suspend_reason,omitempty" maxLength:"500" doc:"Shown to the account when it tries to log in."`
	}
}

func (s *Server) registerUsers(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/api/v1/me",
		Summary:     "Change your display name, bio or picture",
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
		user, err := s.store.UpdateProfile(ctx, p.User.ID, store.ProfilePatch{
			DisplayName: name, Bio: in.Body.Bio, AvatarURL: in.Body.AvatarURL,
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
		users, err := s.store.ListUsers(ctx, strings.TrimSpace(in.Query), before, in.Limit+1)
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
		patch := store.UserPatch{Role: in.Body.Role, VerifyEmail: in.Body.EmailVerified != nil && *in.Body.EmailVerified}
		if in.Body.Suspended != nil {
			patch.SetSuspended, patch.Suspended, patch.SuspendReason = true, *in.Body.Suspended, strings.TrimSpace(in.Body.SuspendReason)
		}
		if days := in.Body.MuteDays; days != nil {
			patch.SetMute = true
			if *days > 0 {
				until := time.Now().AddDate(0, 0, *days)
				patch.MutedUntil = &until
			}
		}
		user, err := s.store.UpdateUser(ctx, in.ID, patch)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return &userOutput{Body: *user}, nil
	})
}
