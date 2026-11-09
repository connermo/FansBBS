package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func (s *Server) registerTodoLabels(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "todo-list-tags",
		Method:      http.MethodGet,
		Path:        "/api/v1/todo-labels",
		Summary:     "All tags and tag groups",
		Description: "Independent todo labels and groups, with counts of tasks visible to the viewer.",
		Tags:        []string{"todos"},
	}, func(ctx context.Context, _ *struct{}) (*tagsOutput, error) {
		tags, groups, err := s.store.ListTodoLabels(ctx, viewerID(ctx))
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		out := &tagsOutput{}
		out.Body.Items, out.Body.Groups = tags, groups
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "todo-create-tag",
		Method:        http.MethodPost,
		Path:          "/api/v1/todo-labels",
		Summary:       "Add a tag (moderators)",
		Tags:          []string{"todos"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createTagInput) (*tagOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(in.Body.Name)
		if err := checkTagName(name); err != nil {
			return nil, err
		}
		tag, err := s.store.CreateTodoLabel(ctx, name, strings.TrimSpace(in.Body.Description), in.Body.GroupID)
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		s.logAction(ctx, "todo_label.create", target{"todo_label", tag.ID, tag.Name}, nil)
		return &tagOutput{Body: *tag}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "todo-update-tag",
		Method:      http.MethodPatch,
		Path:        "/api/v1/todo-labels/{id}",
		Summary:     "Rename, describe or regroup a tag (moderators)",
		Description: "Renaming changes the tag on every task that carries it.",
		Tags:        []string{"todos"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateTagInput) (*tagOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		p := store.TagPatch{Description: in.Body.Description}
		if in.Body.Name != nil {
			name := strings.TrimSpace(*in.Body.Name)
			if err := checkTagName(name); err != nil {
				return nil, err
			}
			p.Name = &name
		}
		if in.Body.GroupID != nil {
			p.SetGroup = true
			if *in.Body.GroupID > 0 {
				p.GroupID = in.Body.GroupID
			}
		}
		tag, err := s.store.UpdateTodoLabel(ctx, in.ID, p)
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		s.logAction(ctx, "todo_label.update", target{"todo_label", tag.ID, tag.Name}, changes(map[string]any{"name": p.Name, "description": p.Description, "group_id": in.Body.GroupID}))
		return &tagOutput{Body: *tag}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "todo-delete-tag",
		Method:        http.MethodDelete,
		Path:          "/api/v1/todo-labels/{id}",
		Summary:       "Delete a tag (moderators)",
		Description:   "The tag is taken off every task that carried it.",
		Tags:          []string{"todos"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tagIDInput) (*struct{}, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteTodoLabel(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		s.logAction(ctx, "todo_label.delete", target{"todo_label", in.ID, ""}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "todo-create-tag-group",
		Method:        http.MethodPost,
		Path:          "/api/v1/todo-label-groups",
		Summary:       "Add a tag group (moderators)",
		Tags:          []string{"todos"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createTagGroupInput) (*tagGroupOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		g, err := s.store.CreateTodoLabelGroup(ctx, strings.TrimSpace(in.Body.Name), in.Body.OnePerPost)
		if err != nil {
			return nil, storeError(ctx, err, "tag group")
		}
		s.logAction(ctx, "todo_label_group.create", target{"todo_label_group", g.ID, g.Name}, nil)
		return &tagGroupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "todo-update-tag-group",
		Method:      http.MethodPatch,
		Path:        "/api/v1/todo-label-groups/{id}",
		Summary:     "Change a tag group (moderators)",
		Tags:        []string{"todos"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateTagGroupInput) (*tagGroupOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		var name *string
		if in.Body.Name != nil {
			trimmed := strings.TrimSpace(*in.Body.Name)
			name = &trimmed
		}
		g, err := s.store.UpdateTodoLabelGroup(ctx, in.ID, name, in.Body.OnePerPost)
		if err != nil {
			return nil, storeError(ctx, err, "tag group")
		}
		s.logAction(ctx, "todo_label_group.update", target{"todo_label_group", g.ID, g.Name}, changes(map[string]any{"name": name, "one_per_post": in.Body.OnePerPost}))
		return &tagGroupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "todo-delete-tag-group",
		Method:        http.MethodDelete,
		Path:          "/api/v1/todo-label-groups/{id}",
		Summary:       "Delete a tag group (moderators)",
		Description:   "Its tags stay, without a group.",
		Tags:          []string{"todos"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tagIDInput) (*struct{}, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteTodoLabelGroup(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "tag group")
		}
		s.logAction(ctx, "todo_label_group.delete", target{"todo_label_group", in.ID, ""}, nil)
		return nil, nil
	})
}
