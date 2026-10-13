package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type forumListBody struct {
	Items []store.Forum `json:"items"`
}

type forumListOutput struct {
	Body forumListBody
}

type forumOutput struct {
	Body store.Forum
}

type forumIDInput struct {
	ID int64 `path:"id"`
}

type createForumInput struct {
	Body struct {
		Slug        string `json:"slug" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" maxLength:"64" doc:"URL-friendly identifier, e.g. kernel."`
		Name        string `json:"name" minLength:"1" maxLength:"64"`
		Description string `json:"description,omitempty" maxLength:"500"`
		Position    int    `json:"position,omitempty" doc:"Forums are listed in ascending position."`
	}
}

type updateForumInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name        *string `json:"name,omitempty" minLength:"1" maxLength:"64"`
		Description *string `json:"description,omitempty" maxLength:"500"`
		Position    *int    `json:"position,omitempty"`
	}
}

// requireAdmin gates forum management: a human administrator's session.
func requireAdmin(ctx context.Context) error {
	p, err := requireHuman(ctx)
	if err != nil {
		return err
	}
	if p.User.Role != store.RoleAdmin {
		return newError(http.StatusForbidden, "", "only administrators can manage forums")
	}
	return nil
}

func (s *Server) registerForums(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-forums",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums",
		Summary:     "List all forums",
		Tags:        []string{"forums"},
	}, func(ctx context.Context, _ *struct{}) (*forumListOutput, error) {
		forums, err := s.store.ListForums(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		out := &forumListOutput{}
		out.Body.Items = forums
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-forum",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}",
		Summary:     "Get a forum",
		Tags:        []string{"forums"},
	}, func(ctx context.Context, in *forumIDInput) (*forumOutput, error) {
		forum, err := s.store.GetForum(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &forumOutput{Body: *forum}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-forum",
		Method:        http.MethodPost,
		Path:          "/api/v1/forums",
		Summary:       "Create a forum (administrators)",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createForumInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		forum, err := s.store.CreateForum(ctx, in.Body.Slug, in.Body.Name, in.Body.Description, in.Body.Position)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &forumOutput{Body: *forum}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-forum",
		Method:      http.MethodPatch,
		Path:        "/api/v1/forums/{id}",
		Summary:     "Update a forum (administrators)",
		Tags:        []string{"forums"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateForumInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		forum, err := s.store.UpdateForum(ctx, in.ID, store.ForumPatch{
			Name: in.Body.Name, Description: in.Body.Description, Position: in.Body.Position,
		})
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &forumOutput{Body: *forum}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-forum",
		Method:        http.MethodDelete,
		Path:          "/api/v1/forums/{id}",
		Summary:       "Delete an empty forum (administrators)",
		Description:   "A forum that still has posts cannot be deleted; move or delete them first.",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *forumIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteForum(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return nil, nil
	})
}
