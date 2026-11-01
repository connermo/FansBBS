package api

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type forumListBody struct {
	Items  []store.Forum      `json:"items"`
	Groups []store.ForumGroup `json:"groups" doc:"The groups forums are listed under, in their order; forums with no group_id come first."`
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
	Body createForumBody
}

type createForumBody struct {
	Slug        string `json:"slug" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" maxLength:"64" doc:"URL-friendly identifier, e.g. kernel."`
	Name        string `json:"name" minLength:"1" maxLength:"64"`
	Description string `json:"description,omitempty" maxLength:"500"`
	Position    int    `json:"position,omitempty" doc:"Forums are listed in ascending position."`
	ParentID    *int64 `json:"parent_id,omitempty" minimum:"1" doc:"A top-level forum to put this one under. Forums nest one level deep."`
	GroupID     *int64 `json:"group_id,omitempty" minimum:"1" doc:"The forum group to list it under."`
	Color       string `json:"color,omitempty" pattern:"^(#[0-9a-fA-F]{6})?$" doc:"A colour as #rrggbb."`
	Icon        string `json:"icon,omitempty" maxLength:"70" doc:"An icon: a Lucide icon name such as terminal or cpu (lucide.dev/icons), or brand: and a Simple Icons slug such as brand:ubuntu (simpleicons.org); empty for none."`
}

type updateForumInput struct {
	ID   int64 `path:"id"`
	Body updateForumBody
}

type updateForumBody struct {
	Name        *string `json:"name,omitempty" minLength:"1" maxLength:"64"`
	Description *string `json:"description,omitempty" maxLength:"500"`
	Position    *int    `json:"position,omitempty"`
	ParentID    *int64  `json:"parent_id,omitempty" minimum:"0" doc:"Put the forum under this top-level forum; 0 makes it top-level."`
	GroupID     *int64  `json:"group_id,omitempty" minimum:"0" doc:"List the forum under this group; 0 takes it out of its group."`
	Color       *string `json:"color,omitempty" pattern:"^(#[0-9a-fA-F]{6})?$" doc:"A colour as #rrggbb; empty for none."`
	Icon        *string `json:"icon,omitempty" maxLength:"70" doc:"An icon: a Lucide icon name such as terminal or cpu (lucide.dev/icons), or brand: and a Simple Icons slug such as brand:ubuntu (simpleicons.org); empty for none."`
	KBExcluded  *bool   `json:"kb_excluded,omitempty" doc:"Leave the forum's posts out of the knowledge base, except featured ones; the site's search still finds them."`
}

type setAgentPostsInput struct {
	ID   int64 `path:"id"`
	Body struct {
		AgentPosts string `json:"agent_posts" enum:"off,review,on"`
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

// requireForumAdmin lets an administrator make and change forums: in
// person, or through an agent of theirs the site runs, given the admin
// scope (which no token handed out carries).
func requireForumAdmin(ctx context.Context) error {
	p := currentPrincipal(ctx)
	if p != nil && p.isAgent() && p.can(ScopeAdmin) && p.User.Role == store.RoleAdmin {
		return nil
	}
	return requireAdmin(ctx)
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
		groups, err := s.store.ListForumGroups(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "forum group")
		}
		out := &forumListOutput{}
		out.Body.Items, out.Body.Groups = forums, groups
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
		forum, err := s.createForum(ctx, in.Body)
		if err != nil {
			return nil, err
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
		if _, err := s.updateForum(ctx, in.ID, in.Body); err != nil {
			return nil, err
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
		out, err := s.forum(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		s.logAction(ctx, "forum.moderators", forumTarget(&out.Body), map[string]any{"usernames": names})
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-forum-agent-posts",
		Method:      http.MethodPut,
		Path:        "/api/v1/forums/{id}/agent-posts",
		Summary:     "Set whether agents may write in a forum (its moderators)",
		Description: "off turns away every agent's posts and replies; review holds them for a moderator, unless the agent's owner moderates the forum; on lets them through. " +
			"Agents are also held to daily limits and turned down when they repeat what the forum had lately, whatever this says.",
		Tags:     []string{"forums"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *setAgentPostsInput) (*forumOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if !p.isStaff() {
			mod, err := s.store.ModeratesForum(ctx, p.User.ID, in.ID)
			if err != nil {
				return nil, storeError(ctx, err, "forum")
			}
			if !mod {
				return nil, newError(http.StatusForbidden, "", "only the forum's moderators may change this")
			}
		}
		if err := s.store.SetForumAgentPosts(ctx, in.ID, in.Body.AgentPosts); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		out, err := s.forum(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		s.logAction(ctx, "forum.agent_posts", forumTarget(&out.Body), map[string]any{"agent_posts": in.Body.AgentPosts})
		return out, nil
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
		forum, err := s.store.GetForum(ctx, in.ID, 0)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		if err := s.store.DeleteForum(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		s.logAction(ctx, "forum.delete", forumTarget(forum), nil)
		return nil, nil
	})
}

type forumGroupOutput struct {
	Body store.ForumGroup
}

type createForumGroupInput struct {
	Body struct {
		Name     string `json:"name" minLength:"1" maxLength:"50"`
		Position int    `json:"position,omitempty" doc:"Groups are listed in ascending position."`
	}
}

type updateForumGroupInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name     *string `json:"name,omitempty" minLength:"1" maxLength:"50"`
		Position *int    `json:"position,omitempty"`
	}
}

type arrangeForumsInput struct {
	Body struct {
		Groups []int64 `json:"groups,omitempty" maxItems:"500" doc:"Forum groups in the order to list them."`
		Forums []struct {
			ID      int64  `json:"id" minimum:"1"`
			GroupID *int64 `json:"group_id,omitempty" minimum:"1" doc:"The group a top-level forum is listed in; left out for none."`
		} `json:"forums,omitempty" maxItems:"2000" doc:"Forums in the order to list them, each top-level one with its group. A sub-forum is listed under its parent, in the order given."`
	}
}

func (s *Server) registerForumGroups(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "arrange-forums",
		Method:        http.MethodPut,
		Path:          "/api/v1/forums/order",
		Summary:       "Put forums and forum groups in order (administrators)",
		Description:   "Sets the order of the groups and of the forums, and the group of each forum, in one go. Those left out keep their place.",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *arrangeForumsInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		places := make([]store.ForumPlace, len(in.Body.Forums))
		for i, f := range in.Body.Forums {
			places[i] = store.ForumPlace{ID: f.ID, GroupID: f.GroupID}
		}
		if err := s.store.ArrangeForums(ctx, in.Body.Groups, places); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		s.logAction(ctx, "forum.arrange", target{kind: "forum"}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-forum-group",
		Method:        http.MethodPost,
		Path:          "/api/v1/forum-groups",
		Summary:       "Add a forum group (administrators)",
		Description:   "Forums put in a group are listed under its name; GET /api/v1/forums lists the groups.",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createForumGroupInput) (*forumGroupOutput, error) {
		g, err := s.createForumGroup(ctx, in.Body.Name, in.Body.Position)
		if err != nil {
			return nil, err
		}
		return &forumGroupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-forum-group",
		Method:      http.MethodPatch,
		Path:        "/api/v1/forum-groups/{id}",
		Summary:     "Rename or reorder a forum group (administrators)",
		Tags:        []string{"forums"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateForumGroupInput) (*forumGroupOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		name := in.Body.Name
		if name != nil {
			trimmed := strings.TrimSpace(*name)
			name = &trimmed
		}
		g, err := s.store.UpdateForumGroup(ctx, in.ID, name, in.Body.Position)
		if err != nil {
			return nil, storeError(ctx, err, "forum group")
		}
		s.logAction(ctx, "forum_group.update", target{"forum_group", g.ID, g.Name}, changes(map[string]any{"name": name, "position": in.Body.Position}))
		return &forumGroupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-forum-group",
		Method:        http.MethodDelete,
		Path:          "/api/v1/forum-groups/{id}",
		Summary:       "Delete a forum group (administrators)",
		Description:   "Its forums stay, in no group.",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *forumIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteForumGroup(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "forum group")
		}
		s.logAction(ctx, "forum_group.delete", target{"forum_group", in.ID, ""}, nil)
		return nil, nil
	})
}

// createForum makes a forum, as POST /forums does.
func (s *Server) createForum(ctx context.Context, b createForumBody) (*store.Forum, error) {
	if err := requireForumAdmin(ctx); err != nil {
		return nil, err
	}
	if err := checkIcon(b.Icon); err != nil {
		return nil, err
	}
	forum, err := s.store.CreateForum(ctx, store.NewForum{
		Slug: b.Slug, Name: b.Name, Description: b.Description, Position: b.Position,
		ParentID: b.ParentID, GroupID: b.GroupID, Color: strings.ToLower(b.Color), Icon: b.Icon,
	})
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	s.logAction(ctx, "forum.create", forumTarget(forum), map[string]any{"slug": b.Slug, "parent_id": b.ParentID, "group_id": b.GroupID})
	return forum, nil
}

// updateForum changes a forum, as PATCH /forums/{id} does.
func (s *Server) updateForum(ctx context.Context, id int64, b updateForumBody) (*store.Forum, error) {
	if err := requireForumAdmin(ctx); err != nil {
		return nil, err
	}
	p := store.ForumPatch{Name: b.Name, Description: b.Description, Position: b.Position, Color: b.Color, Icon: b.Icon, KBExcluded: b.KBExcluded}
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
	if b.GroupID != nil {
		p.SetGroup = true
		if *b.GroupID > 0 {
			p.GroupID = b.GroupID
		}
	}
	before, err := s.store.ForumKBExcluded(ctx, id)
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	forum, err := s.store.UpdateForum(ctx, id, p)
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	if forum.KBExcluded != before {
		if err := s.store.EnqueueAllKB(ctx, forum.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		s.kb.Wake()
	}
	if b.KBExcluded != nil && *b.KBExcluded == before {
		b.KBExcluded = nil // not a change worth noting
	}
	s.logAction(ctx, "forum.update", forumTarget(forum), changes(map[string]any{
		"name": b.Name, "description": b.Description, "position": b.Position, "color": b.Color, "icon": b.Icon,
		"parent_id": b.ParentID, "group_id": b.GroupID, "kb_excluded": b.KBExcluded,
	}))
	return forum, nil
}

// createForumGroup is shared by HTTP and agent tools under the same checks.
func (s *Server) createForumGroup(ctx context.Context, name string, position int) (*store.ForumGroup, error) {
	if err := requireForumAdmin(ctx); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return nil, newError(http.StatusUnprocessableEntity, "", "版块组名称须为 1 到 50 个字符")
	}
	g, err := s.store.CreateForumGroup(ctx, name, position)
	if err != nil {
		return nil, storeError(ctx, err, "forum group")
	}
	s.logAction(ctx, "forum_group.create", target{"forum_group", g.ID, g.Name}, nil)
	return g, nil
}
