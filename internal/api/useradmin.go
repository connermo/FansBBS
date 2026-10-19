package api

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// One account in full, for an administrator, and the whole list as a file.

type userDetailInput struct {
	Username string `path:"username" maxLength:"32"`
}

type userDetailOutput struct {
	Body store.UserDetail
}

// userState is how the account stands, in a word.
func userState(u *store.User) string {
	now := time.Now()
	switch {
	case u.Anonymized:
		return "closed"
	case u.SuspendedAt != nil && (u.SuspendedUntil == nil || u.SuspendedUntil.After(now)):
		return "suspended"
	case u.MutedUntil != nil && u.MutedUntil.After(now):
		return "muted"
	default:
		return "active"
	}
}

func (s *Server) registerUserAdmin(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-user-detail",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/users/{username}",
		Summary:     "Everything about one account (administrators)",
		Description: "The user with their email, where they registered from, counts of what they wrote, liked and reported, " +
			"their logins and tokens, groups, badges and the forums they moderate. What was done to them is under GET /api/v1/admin/actions with target_kind=user.",
		Tags:     []string{"administration"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *userDetailInput) (*userDetailOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		d, err := s.store.UserDetail(ctx, in.Username)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return &userDetailOutput{Body: *d}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "export-users",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/users/export",
		Summary:     "Every account as a CSV file (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
		Responses: map[string]*huma.Response{
			"200": {Description: "A CSV file with a header row.", Content: map[string]*huma.MediaType{"text/csv": {}}},
		},
	}, func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			_, w := humago.Unwrap(hctx)
			hctx.SetHeader("Content-Type", "text/csv; charset=utf-8")
			hctx.SetHeader("Content-Disposition", `attachment; filename="users-`+time.Now().Format("20060102")+`.csv"`)
			hctx.SetStatus(http.StatusOK)
			out := csv.NewWriter(w)
			_ = out.Write([]string{"id", "username", "display_name", "email", "email_verified", "role", "trust_level", "state", "created_at"})
			_ = s.store.EachUser(ctx, func(u *store.User) error {
				return out.Write([]string{
					strconv.FormatInt(u.ID, 10), u.Username, u.DisplayName, u.Email, strconv.FormatBool(u.EmailVerified),
					u.Role, strconv.Itoa(u.TrustLevel), userState(u), u.CreatedAt.UTC().Format(time.RFC3339),
				})
			})
			out.Flush()
		}}, nil
	})
}
