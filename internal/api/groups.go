package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Groups gather users; forums open to them, and private messages go to them.
// Administrators keep them.

type groupOutput struct {
	Body store.Group
}

type groupListOutput struct {
	Body struct {
		Items []store.Group `json:"items"`
	}
}

type listGroupsInput struct {
	Mine bool `query:"mine" doc:"Only the groups you are in. Needs a token."`
}

type groupIDInput struct {
	ID int64 `path:"id"`
}

type createGroupInput struct {
	Body struct {
		Name        string `json:"name" minLength:"1" maxLength:"40"`
		Description string `json:"description,omitempty" maxLength:"500"`
		Messageable bool   `json:"messageable,omitempty" doc:"Let anyone send the group a private message, not only its members."`
	}
}

type updateGroupInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name        *string `json:"name,omitempty" minLength:"1" maxLength:"40"`
		Description *string `json:"description,omitempty" maxLength:"500"`
		Messageable *bool   `json:"messageable,omitempty" doc:"Let anyone send the group a private message, not only its members."`
	}
}

type groupMembersOutput struct {
	Body struct {
		Items []store.Author `json:"items"`
	}
}

type groupMemberInput struct {
	ID       int64  `path:"id"`
	Username string `path:"username"`
}

type setForumAccessInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Permissions store.ForumPermissions `json:"permissions" doc:"Replaces who may do what in the forum. Each action lists subjects: everyone (visitors not signed in included, who can only ever view), users (all signed in), trust:N (trust level N or above, 0 to 4) or group:ID."`
	}
}

type forumAccessForInput struct {
	ID       int64  `path:"id"`
	Username string `path:"username"`
}

type forumAccessForOutput struct {
	Body struct {
		Viewer     store.ForumViewer `json:"viewer" doc:"What the user may do in the forum."`
		Role       string            `json:"role"`
		TrustLevel int               `json:"trust_level"`
		GroupIDs   []int64           `json:"group_ids" doc:"The groups the user is in."`
	}
}

func (s *Server) registerGroups(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-forum-access-for",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}/access/{username}",
		Summary:     "What a user may do in a forum (administrators)",
		Description: "With what decides it: their role, trust level and groups. Being named moderator of the forum shows as viewer.moderator.",
		Tags:        []string{"forums"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *forumAccessForInput) (*forumAccessForOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		user, err := s.store.UserByName(ctx, in.Username)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		// An administrator moderates every forum there is.
		if mine, err := s.forumAccess(ctx, in.ID); err != nil || !mine.Moderator {
			if err == nil {
				err = storeError(ctx, store.ErrNotFound, "forum")
			}
			return nil, err
		}
		out := &forumAccessForOutput{}
		if out.Body.Viewer, err = s.store.ForumAccess(ctx, user.ID, in.ID); err != nil {
			return nil, err
		}
		groups, err := s.store.ListGroups(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		out.Body.GroupIDs = []int64{}
		for _, g := range groups {
			out.Body.GroupIDs = append(out.Body.GroupIDs, g.ID)
		}
		out.Body.Role, out.Body.TrustLevel = user.Role, user.TrustLevel
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-groups",
		Method:      http.MethodGet,
		Path:        "/api/v1/groups",
		Summary:     "List groups",
		Tags:        []string{"groups"},
	}, func(ctx context.Context, in *listGroupsInput) (*groupListOutput, error) {
		var member int64
		if in.Mine {
			p, err := requireAuth(ctx)
			if err != nil {
				return nil, err
			}
			member = p.User.ID
		}
		groups, err := s.store.ListGroups(ctx, member)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		out := &groupListOutput{}
		out.Body.Items = groups
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-group",
		Method:      http.MethodGet,
		Path:        "/api/v1/groups/{id}",
		Summary:     "Get a group",
		Tags:        []string{"groups"},
	}, func(ctx context.Context, in *groupIDInput) (*groupOutput, error) {
		g, err := s.store.GetGroup(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		return &groupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-group",
		Method:        http.MethodPost,
		Path:          "/api/v1/groups",
		Summary:       "Add a group (administrators)",
		Tags:          []string{"groups"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createGroupInput) (*groupOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		g, err := s.store.CreateGroup(ctx, in.Body.Name, in.Body.Description, in.Body.Messageable)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		s.logAction(ctx, "group.create", target{"group", g.ID, g.Name}, nil)
		return &groupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-group",
		Method:      http.MethodPatch,
		Path:        "/api/v1/groups/{id}",
		Summary:     "Change a group (administrators)",
		Tags:        []string{"groups"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateGroupInput) (*groupOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		g, err := s.store.UpdateGroup(ctx, in.ID, in.Body.Name, in.Body.Description, in.Body.Messageable)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		s.logAction(ctx, "group.update", target{"group", g.ID, g.Name}, changes(map[string]any{"name": in.Body.Name, "description": in.Body.Description, "messageable": in.Body.Messageable}))
		return &groupOutput{Body: *g}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-group",
		Method:        http.MethodDelete,
		Path:          "/api/v1/groups/{id}",
		Summary:       "Delete a group (administrators)",
		Description:   "Its members lose what forums gave the group.",
		Tags:          []string{"groups"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *groupIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		g, err := s.store.GetGroup(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		if err := s.store.DeleteGroup(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "group")
		}
		s.logAction(ctx, "group.delete", target{"group", g.ID, g.Name}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-group-members",
		Method:      http.MethodGet,
		Path:        "/api/v1/groups/{id}/members",
		Summary:     "List a group's members (administrators and members)",
		Tags:        []string{"groups"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *groupIDInput) (*groupMembersOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.store.GetGroup(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "group")
		}
		if p.User.Role != store.RoleAdmin {
			member, err := s.store.IsGroupMember(ctx, in.ID, p.User.ID)
			if err != nil {
				return nil, storeError(ctx, err, "group")
			}
			if !member {
				return nil, newError(http.StatusForbidden, "", "only administrators and the group's members can see who is in it")
			}
		}
		members, err := s.store.GroupMembers(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		out := &groupMembersOutput{}
		out.Body.Items = members
		return out, nil
	})

	member := func(id, summary, method string, in bool) {
		huma.Register(api, huma.Operation{
			OperationID: id, Method: method, Path: "/api/v1/groups/{id}/members/{username}", Summary: summary,
			Tags: []string{"groups"}, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
		}, func(ctx context.Context, m *groupMemberInput) (*struct{}, error) {
			if err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			if err := s.store.SetGroupMember(ctx, m.ID, m.Username, in); err != nil {
				return nil, storeError(ctx, err, "group")
			}
			action := "group.remove_member"
			if in {
				action = "group.add_member"
			}
			s.logAction(ctx, action, target{"group", m.ID, ""}, map[string]any{"username": m.Username})
			return nil, nil
		})
	}
	member("add-group-member", "Add a member (administrators)", http.MethodPut, true)
	member("remove-group-member", "Remove a member (administrators)", http.MethodDelete, false)

	huma.Register(api, huma.Operation{
		OperationID: "set-forum-access",
		Method:      http.MethodPut,
		Path:        "/api/v1/forums/{id}/access",
		Summary:     "Set who may view, reply, post and attach files in a forum (administrators)",
		Description: "Each action is given to the subjects listed for it; a visitor may do it when any of them includes them. " +
			"An action with nobody listed is left to the forum's moderators and staff, who may do everything. " +
			"Replying, posting and attaching need viewing too, and a sub-forum is also closed to whoever cannot view its parent. " +
			"Lists, posts, search, the event stream, webhooks and exports all leave out what the caller may not view.",
		Tags:     []string{"forums"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *setForumAccessInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		perms := in.Body.Permissions
		for _, list := range [][]string{perms.View, perms.Reply, perms.Post, perms.Upload} {
			if len(list) > 100 {
				return nil, newError(http.StatusUnprocessableEntity, "", "at most 100 subjects an action")
			}
		}
		if err := s.store.SetForumPermissions(ctx, in.ID, perms); err != nil {
			switch {
			case errors.Is(err, store.ErrBadSubject):
				return nil, newError(http.StatusUnprocessableEntity, "", "a subject is everyone, users, trust:0 to trust:4 or group:ID")
			}
			return nil, storeError(ctx, err, "forum")
		}
		out, err := s.forum(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		s.logAction(ctx, "forum.access", forumTarget(&out.Body), map[string]any{"view": perms.View, "reply": perms.Reply, "post": perms.Post, "upload": perms.Upload})
		return out, nil
	})
}
