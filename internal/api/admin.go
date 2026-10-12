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
		Role     *string `json:"role,omitempty" enum:"user,moderator,admin"`
		MuteDays *int    `json:"mute_days,omitempty" minimum:"0" maximum:"3650" doc:"Bar the user from posting and replying for this many days. 0 lifts the mute."`
	}
}

type adminTokensOutput struct {
	Body struct {
		Items      []store.OwnedToken `json:"items"`
		NextCursor string             `json:"next_cursor,omitempty"`
	}
}

type auditInput struct {
	PageInput
	TokenID int64 `query:"token_id" minimum:"1" doc:"Only calls made with this token."`
}

type tokenCallsInput struct {
	PageInput
	ID int64 `path:"id"`
}

type auditOutput struct {
	Body struct {
		Items      []store.AuditEntry `json:"items"`
		NextCursor string             `json:"next_cursor,omitempty"`
	}
}

func (s *Server) listAudit(ctx context.Context, f store.AuditFilter, page PageInput) (*auditOutput, error) {
	before, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	entries, err := s.store.ListAudit(ctx, f, before, page.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "token")
	}
	out := &auditOutput{}
	if len(entries) > page.Limit {
		entries = entries[:page.Limit]
		out.Body.NextCursor = encodeCursor(entries[len(entries)-1].ID)
	}
	out.Body.Items = entries
	return out, nil
}

func (s *Server) registerUsers(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/api/v1/me",
		Summary:     "Change your display name or bio",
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
		user, err := s.store.UpdateProfile(ctx, p.User.ID, name, in.Body.Bio)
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
		Summary:     "Change a user's role or mute them (administrators)",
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
		patch := store.UserPatch{Role: in.Body.Role}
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

func (s *Server) registerAudit(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-token-calls",
		Method:      http.MethodGet,
		Path:        "/api/v1/tokens/{id}/calls",
		Summary:     "Calls made with one of your agent tokens, newest first",
		Tags:        []string{"tokens"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *tokenCallsInput) (*auditOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		// Filtering by owner as well keeps other users' tokens out of reach.
		return s.listAudit(ctx, store.AuditFilter{TokenID: in.ID, OwnerID: p.User.ID}, in.PageInput)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-all-agent-tokens",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tokens",
		Summary:     "Every user's agent tokens (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *PageInput) (*adminTokensOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		tokens, err := s.store.ListAllAgentTokens(ctx, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "token")
		}
		out := &adminTokensOutput{}
		if len(tokens) > in.Limit {
			tokens = tokens[:in.Limit]
			out.Body.NextCursor = encodeCursor(tokens[len(tokens)-1].ID)
		}
		out.Body.Items = tokens
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "ban-agent-token",
		Method:        http.MethodDelete,
		Path:          "/api/v1/admin/tokens/{id}",
		Summary:       "Revoke any user's agent token (administrators)",
		Tags:          []string{"administration"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tokenIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.BanAgentToken(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "token")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-audit-log",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/audit",
		Summary:     "Calls made with agent tokens, newest first (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *auditInput) (*auditOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		return s.listAudit(ctx, store.AuditFilter{TokenID: in.TokenID}, in.PageInput)
	})
}
