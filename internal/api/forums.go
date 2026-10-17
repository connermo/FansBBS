package api

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"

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
		ParentID    *int64 `json:"parent_id,omitempty" minimum:"1" doc:"A top-level forum to put this one under. Forums nest one level deep."`
		Color       string `json:"color,omitempty" pattern:"^(#[0-9a-fA-F]{6})?$" doc:"A colour as #rrggbb."`
		Icon        string `json:"icon,omitempty" maxLength:"70" doc:"An icon: a Lucide icon name such as terminal or cpu (lucide.dev/icons), or brand: and a Simple Icons slug such as brand:ubuntu (simpleicons.org); empty for none."`
	}
}

type updateForumInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name        *string `json:"name,omitempty" minLength:"1" maxLength:"64"`
		Description *string `json:"description,omitempty" maxLength:"500"`
		Position    *int    `json:"position,omitempty"`
		ParentID    *int64  `json:"parent_id,omitempty" minimum:"0" doc:"Put the forum under this top-level forum; 0 makes it top-level."`
		Color       *string `json:"color,omitempty" pattern:"^(#[0-9a-fA-F]{6})?$" doc:"A colour as #rrggbb; empty for none."`
		Icon        *string `json:"icon,omitempty" maxLength:"70" doc:"An icon: a Lucide icon name such as terminal or cpu (lucide.dev/icons), or brand: and a Simple Icons slug such as brand:ubuntu (simpleicons.org); empty for none."`
	}
}

type setModeratorsInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Usernames []string `json:"usernames" maxItems:"50" doc:"Everyone who is to moderate the forum and its sub-forums; those left out stop. Empty for none."`
	}
}

// forumIcon is how icons are named: Lucide's by name, Simple Icons' brands
// by brand: and their slug. The web UI shows each it has, by that name.
var forumIcon = regexp.MustCompile(`^(brand:)?[a-z0-9][a-z0-9-]{0,63}$`)

func checkIcon(icon string) error {
	if icon != "" && !forumIcon.MatchString(icon) {
		return newError(http.StatusUnprocessableEntity, "invalid_icon", "icon must be a Lucide icon name, or brand: and a Simple Icons slug")
	}
	return nil
}

// forums returns the forums the caller may read, or the one given.
func (s *Server) forums(ctx context.Context, id int64) ([]store.Forum, error) {
	var forums []store.Forum
	if id == 0 {
		var err error
		if forums, err = s.store.ListForums(ctx, viewerID(ctx)); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
	} else {
		forum, err := s.store.GetForum(ctx, id, viewerID(ctx))
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		forums = []store.Forum{*forum}
	}
	// An agent moderates only with the scope for it.
	if p := currentPrincipal(ctx); p != nil && !p.can(ScopeModerate) {
		for i := range forums {
			forums[i].Viewer.Moderator = false
		}
	}
	return forums, nil
}

func (s *Server) forum(ctx context.Context, id int64) (*forumOutput, error) {
	forums, err := s.forums(ctx, id)
	if err != nil {
		return nil, err
	}
	return &forumOutput{Body: forums[0]}, nil
}

// requireAdmin gates forum management: a human administrator's session.
func requireAdmin(ctx context.Context) error {
	p, err := requireHuman(ctx)
	if err != nil {
		return err
	}
	if p.User.Role != store.RoleAdmin {
		return newError(http.StatusForbidden, "", "only administrators can do this")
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
		forums, err := s.forums(ctx, 0)
		if err != nil {
			return nil, err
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
		return s.forum(ctx, in.ID)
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
		b := in.Body
		if err := checkIcon(b.Icon); err != nil {
			return nil, err
		}
		forum, err := s.store.CreateForum(ctx, store.NewForum{
			Slug: b.Slug, Name: b.Name, Description: b.Description, Position: b.Position,
			ParentID: b.ParentID, Color: strings.ToLower(b.Color), Icon: b.Icon,
		})
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return s.forum(ctx, forum.ID)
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
		b := in.Body
		p := store.ForumPatch{Name: b.Name, Description: b.Description, Position: b.Position, Color: b.Color, Icon: b.Icon}
		if b.Icon != nil {
			if err := checkIcon(*b.Icon); err != nil {
				return nil, err
			}
		}
		if b.Color != nil {
			lower := strings.ToLower(*b.Color)
			p.Color = &lower
		}
		if b.ParentID != nil {
			p.SetParent = true
			if *b.ParentID > 0 {
				p.ParentID = b.ParentID
			}
		}
		if _, err := s.store.UpdateForum(ctx, in.ID, p); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return s.forum(ctx, in.ID)
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-forum-moderators",
		Method:      http.MethodPut,
		Path:        "/api/v1/forums/{id}/moderators",
		Summary:     "Name a forum's moderators (administrators)",
		Description: "Moderators of a forum may pin, close, hide, lock and move its posts, edit and delete what is written in it, " +
			"and handle reports about it, in its sub-forums too. Moderators and administrators by role may do so in every forum.",
		Tags:     []string{"forums"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *setModeratorsInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		var names []string
		for _, n := range in.Body.Usernames {
			if !slices.ContainsFunc(names, func(m string) bool { return strings.EqualFold(m, n) }) {
				names = append(names, n)
			}
		}
		if err := s.store.SetForumModerators(ctx, in.ID, names); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return s.forum(ctx, in.ID)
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
