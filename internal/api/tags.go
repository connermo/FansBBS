package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Tags are kept by moderators; authors pick from them.

// tagName is what a tag may be called: letters or digits first, then also
// _ . + # -, up to 30 in all, no spaces.
var tagName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_.+#-]{0,29}$`)

func checkTagName(name string) error {
	if !tagName.MatchString(name) {
		return newError(http.StatusUnprocessableEntity, "invalid_tag_name",
			"a tag name is 1-30 letters, digits or _ . + # -, starting with a letter or digit, without spaces")
	}
	return nil
}

type tagsOutput struct {
	Body struct {
		Items  []store.Tag      `json:"items"`
		Groups []store.TagGroup `json:"groups"`
	}
}

type tagOutput struct {
	Body store.Tag
}

type tagGroupOutput struct {
	Body store.TagGroup
}

type createTagInput struct {
	Body struct {
		Name        string `json:"name" minLength:"1" maxLength:"30"`
		Description string `json:"description,omitempty" maxLength:"300"`
		GroupID     *int64 `json:"group_id,omitempty" minimum:"1"`
	}
}

type updateTagInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name        *string `json:"name,omitempty" minLength:"1" maxLength:"30"`
		Description *string `json:"description,omitempty" maxLength:"300"`
		GroupID     *int64  `json:"group_id,omitempty" minimum:"0" doc:"The group to put the tag in; 0 takes it out of its group."`
	}
}

type tagIDInput struct {
	ID int64 `path:"id"`
}

type createTagGroupInput struct {
	Body struct {
		Name       string `json:"name" minLength:"1" maxLength:"50"`
		OnePerPost bool   `json:"one_per_post,omitempty" doc:"A post may carry only one tag of the group."`
	}
}

type updateTagGroupInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name       *string `json:"name,omitempty" minLength:"1" maxLength:"50"`
		OnePerPost *bool   `json:"one_per_post,omitempty"`
	}
}

func (s *Server) registerTags(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-tags",
		Method:      http.MethodGet,
		Path:        "/api/v1/tags",
		Summary:     "All tags and tag groups",
		Description: "Each tag with how many posts carry it. List a tag's posts with GET /api/v1/posts?tag=.",
		Tags:        []string{"tags"},
	}, func(ctx context.Context, _ *struct{}) (*tagsOutput, error) {
		tags, groups, err := s.store.ListTags(ctx, viewerID(ctx))
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		out := &tagsOutput{}
		out.Body.Items, out.Body.Groups = tags, groups
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-tag",
		Method:        http.MethodPost,
		Path:          "/api/v1/tags",
		Summary:       "Add a tag (moderators)",
		Tags:          []string{"tags"},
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
		tag, err := s.store.CreateTag(ctx, name, strings.TrimSpace(in.Body.Description), in.Body.GroupID)
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		s.logAction(ctx, "tag.create", target{"tag", tag.ID, tag.Name}, nil)
		return &tagOutput{Body: *tag}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-tag",
		Method:      http.MethodPatch,
		Path:        "/api/v1/tags/{id}",
		Summary:     "Rename, describe or regroup a tag (moderators)",
		Description: "Renaming changes the tag on every post that carries it.",
		Tags:        []string{"tags"},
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
		tag, err := s.store.UpdateTag(ctx, in.ID, p)
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		s.logAction(ctx, "tag.update", target{"tag", tag.ID, tag.Name}, changes(map[string]any{"name": p.Name, "description": p.Description, "group_id": in.Body.GroupID}))
		return &tagOutput{Body: *tag}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-tag",
		Method:        http.MethodDelete,
		Path:          "/api/v1/tags/{id}",
		Summary:       "Delete a tag (moderators)",
		Description:   "The tag is taken off every post that carried it.",
		Tags:          []string{"tags"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tagIDInput) (*struct{}, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteTag(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		s.logAction(ctx, "tag.delete", target{"tag", in.ID, ""}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-tag-group",
		Method:        http.MethodPost,
		Path:          "/api/v1/tag-groups",
		Summary:       "Add a tag group (moderators)",
		Tags:          []string{"tags"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createTagGroupInput) (*tagGroupOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		g, err := s.store.CreateTagGroup(ctx, strings.TrimSpace(in.Body.Name), in.Body.OnePerPost)
		if err != nil {
			return nil, storeError(ctx, err, "tag group")
		}
		s.logAction(ctx, "tag_group.create", target{"tag_group", g.ID, g.Name}, nil)
		return &tagGroupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-tag-group",
		Method:      http.MethodPatch,
		Path:        "/api/v1/tag-groups/{id}",
		Summary:     "Change a tag group (moderators)",
		Tags:        []string{"tags"},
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
		g, err := s.store.UpdateTagGroup(ctx, in.ID, name, in.Body.OnePerPost)
		if err != nil {
			return nil, storeError(ctx, err, "tag group")
		}
		s.logAction(ctx, "tag_group.update", target{"tag_group", g.ID, g.Name}, changes(map[string]any{"name": name, "one_per_post": in.Body.OnePerPost}))
		return &tagGroupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-tag-group",
		Method:        http.MethodDelete,
		Path:          "/api/v1/tag-groups/{id}",
		Summary:       "Delete a tag group (moderators)",
		Description:   "Its tags stay, without a group.",
		Tags:          []string{"tags"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tagIDInput) (*struct{}, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteTagGroup(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "tag group")
		}
		s.logAction(ctx, "tag_group.delete", target{"tag_group", in.ID, ""}, nil)
		return nil, nil
	})
}

// storeErrorOrNil is storeError for a call that may have succeeded.
func storeErrorOrNil(ctx context.Context, err error, what string) error {
	if err == nil {
		return nil
	}
	return storeError(ctx, err, what)
}
