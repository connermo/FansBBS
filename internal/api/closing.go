package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Closing accounts: by their owner, or by an administrator, who may also
// delete what the account wrote or fold it into another account.

type closeMeInput struct {
	Body struct {
		Password string `json:"password" minLength:"1" maxLength:"72" doc:"The account's current password."`
	}
}

type anonymizeUserInput struct {
	ID   int64 `path:"id"`
	Body struct {
		DeleteContent bool `json:"delete_content,omitempty" doc:"Also delete the account's posts, replies and private messages. Otherwise they stay, under a name that says nothing of the person."`
	}
}

type mergeUserInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Into string `json:"into" minLength:"1" maxLength:"32" doc:"Username of the account that takes over everything of this one."`
	}
}

var errLastAdmin = newError(http.StatusConflict, "last_admin", "the site's only administrator cannot be closed; make someone else administrator first")

func (s *Server) registerClosing(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "close-account",
		Method:      http.MethodPost,
		Path:        "/api/v1/me/close",
		Summary:     "Close your own account",
		Description: "Your posts and replies stay, shown as written by a closed account. Your name, address, picture, password, " +
			"sessions, agent tokens, notifications, follows, bookmarks, group memberships and webhooks are removed. It cannot be undone.",
		Tags:          []string{"me"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *closeMeInput) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.checkPassword(ctx, p.User.ID, in.Body.Password); err != nil {
			return nil, err
		}
		if err := s.notLastAdmin(ctx, &p.User); err != nil {
			return nil, err
		}
		if err := s.store.AnonymizeUser(ctx, p.User.ID, false); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "anonymize-user",
		Method:        http.MethodPost,
		Path:          "/api/v1/users/{id}/anonymize",
		Summary:       "Close an account (administrators)",
		Description:   "As closing one's own account, optionally deleting what it wrote. Administrators are closed only after being made users.",
		Tags:          []string{"users"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *anonymizeUserInput) (*struct{}, error) {
		target, err := s.adminTarget(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if err := s.store.AnonymizeUser(ctx, target.ID, in.Body.DeleteContent); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		action := "user.close"
		if in.Body.DeleteContent {
			action = "user.purge"
		}
		s.logAction(ctx, action, userTarget(target), nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "merge-user",
		Method:      http.MethodPost,
		Path:        "/api/v1/users/{id}/merge",
		Summary:     "Fold an account into another (administrators)",
		Description: "Posts, replies, messages, likes, bookmarks, follows, group memberships, agent tokens and webhooks move to the other account; " +
			"this one is then closed. For someone who ended up with two accounts.",
		Tags:          []string{"users"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *mergeUserInput) (*struct{}, error) {
		from, err := s.adminTarget(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		into, err := s.store.UserByName(ctx, in.Body.Into)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		if err := s.store.MergeUsers(ctx, from.ID, into.ID); err != nil {
			if errors.Is(err, store.ErrSameUser) {
				return nil, newError(http.StatusUnprocessableEntity, "", "an account cannot be merged into itself")
			}
			return nil, storeError(ctx, err, "user")
		}
		s.logAction(ctx, "user.merge", userTarget(from), map[string]any{"into": into.Username})
		return nil, nil
	})
}

// adminTarget checks that an administrator may close the account: one that
// is open, not their own and not an administrator's.
func (s *Server) adminTarget(ctx context.Context, id int64) (*store.User, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	target, err := s.store.GetUser(ctx, id)
	if err != nil {
		return nil, storeError(ctx, err, "user")
	}
	switch {
	case target.ID == currentPrincipal(ctx).User.ID:
		return nil, newError(http.StatusUnprocessableEntity, "", "close your own account from your settings")
	case target.Role == store.RoleAdmin:
		return nil, newError(http.StatusConflict, "", "make the administrator a user first")
	case target.Anonymized:
		return nil, storeError(ctx, store.ErrNotFound, "user")
	}
	return target, nil
}

func (s *Server) notLastAdmin(ctx context.Context, u *store.User) error {
	if u.Role != store.RoleAdmin {
		return nil
	}
	n, err := s.store.CountAdmins(ctx)
	if err != nil {
		return storeError(ctx, err, "user")
	}
	if n <= 1 {
		return errLastAdmin
	}
	return nil
}
