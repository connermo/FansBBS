package api

import (
	"context"
	"net/http"
	"slices"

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
		EveryoneAccess string `json:"everyone_access" enum:"none,read,reply,post" doc:"What every visitor may do; those not signed in can at most read. none keeps the forum to the groups below and its moderators."`
		GroupAccess    []struct {
			GroupID int64  `json:"group_id" minimum:"1"`
			Level   string `json:"level" enum:"read,reply,post"`
		} `json:"group_access,omitempty" maxItems:"100" doc:"Groups given more than everyone. Replaces those given before."`
	}
}

func (s *Server) registerGroups(api huma.API) {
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
		if err := s.store.DeleteGroup(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "group")
		}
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
			return nil, nil
		})
	}
	member("add-group-member", "Add a member (administrators)", http.MethodPut, true)
	member("remove-group-member", "Remove a member (administrators)", http.MethodDelete, false)

	huma.Register(api, huma.Operation{
		OperationID: "set-forum-access",
		Method:      http.MethodPut,
		Path:        "/api/v1/forums/{id}/access",
		Summary:     "Set who may read, reply and post in a forum (administrators)",
		Description: "Each visitor gets the most of everyone_access and the levels of the groups they are in. " +
			"Moderators of the forum, and staff, may do everything. A sub-forum is also closed to whoever cannot read its parent. " +
			"Lists, posts, search, the event stream, webhooks and exports all leave out what the caller may not read.",
		Tags:     []string{"forums"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *setForumAccessInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		var groups []store.GroupAccess
		for _, g := range in.Body.GroupAccess {
			if slices.ContainsFunc(groups, func(h store.GroupAccess) bool { return h.GroupID == g.GroupID }) {
				return nil, newError(http.StatusUnprocessableEntity, "", "each group can be given only one level")
			}
			groups = append(groups, store.GroupAccess{GroupID: g.GroupID, Level: g.Level})
		}
		if err := s.store.SetForumAccess(ctx, in.ID, in.Body.EveryoneAccess, groups); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return s.forum(ctx, in.ID)
	})
}
