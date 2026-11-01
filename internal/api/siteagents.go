package api

import (
	"context"
	"net/http"
	"slices"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// The site's own agents belong to no one person but to the site's account,
// which they write as. Administrators look after them together: any of
// them changes one, talks to it with what it may do, and confirms what its
// tasks wait on, the tasks running in the site account's chats. Each
// moderates only the forums it is given, whatever the site account is.

// siteUser caches the site's account, made by a migration and never changed.
type siteUser struct {
	mu sync.Mutex
	id int64
}

// siteUserID is the site account's id, 0 while there is none; make makes
// it if need be.
func (s *Server) siteUserID(ctx context.Context, make ...bool) int64 {
	s.siteAccount.mu.Lock()
	defer s.siteAccount.mu.Unlock()
	if s.siteAccount.id == 0 {
		if u, err := s.store.SiteUser(ctx, len(make) > 0 && make[0]); err == nil {
			s.siteAccount.id = u.ID
		}
	}
	return s.siteAccount.id
}

// manages tells whether the person looks after the agent: its owner, or an
// administrator for one of the site's.
func manages(p *principal, a *store.Agent) bool {
	return a.Owner.ID == p.User.ID || (a.Site && p.User.Role == store.RoleAdmin)
}

// chatOwners are whose chats with the agent the person sees: their own,
// and for a site agent the site account's, where its tasks run.
func (s *Server) chatOwners(ctx context.Context, p *principal, a *store.Agent) []int64 {
	ids := []int64{p.User.ID}
	if a.Site && p.User.Role == store.RoleAdmin && a.Owner.ID != p.User.ID {
		ids = append(ids, a.Owner.ID)
	}
	return ids
}

// siteAgentForum tells whether p, a site agent's, moderates the forum.
func (s *Server) siteAgentForum(ctx context.Context, p *principal, forumID int64) (bool, error) {
	ok, err := s.store.ForumWithin(ctx, forumID, p.siteForums)
	if err != nil {
		return false, storeError(ctx, err, "forum")
	}
	return ok, nil
}

// siteAgentForums checks that the forums a site agent is given are there.
func (s *Server) siteAgentForums(ctx context.Context, ids []int64) ([]int64, error) {
	out := []int64{}
	for _, id := range ids {
		if slices.Contains(out, id) {
			continue
		}
		if _, err := s.store.GetForum(ctx, id, viewerID(ctx)); err != nil {
			return nil, newError(http.StatusUnprocessableEntity, "", "forum_ids has a forum that is not there")
		}
		out = append(out, id)
	}
	return out, nil
}

func (s *Server) registerSiteAgents(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "move-agent-to-site", Method: http.MethodPost, Path: "/api/v1/agents/{id}/to-site",
		Summary:     "Make your agent one of the site's (administrators)",
		Description: "It belongs to the site's account from now on and writes in its name; every administrator looks after it. What it wrote before stays yours, as do your chats with it. It must be on a site model, not its owner's own service; it is made private.",
		Tags:        []string{"agents"}, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*agentOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		p := currentPrincipal(ctx)
		a, err := s.store.Agent(ctx, in.ID, p.User.ID)
		if err != nil || a.Owner.ID != p.User.ID {
			return nil, newError(http.StatusNotFound, "", "agent not found")
		}
		if a.Custom() {
			return nil, newError(http.StatusConflict, "custom_model", "它用的是你自己的接口和 Key：先换成站点模型，再转为站点 Agent")
		}
		site := s.siteUserID(ctx, true)
		if site == 0 {
			return nil, newError(http.StatusInternalServerError, "", "the site has no account of its own")
		}
		if err := s.store.MoveAgentToSite(ctx, a.ID, site); err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		a, err = s.store.Agent(ctx, a.ID, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		return &agentOutput{Body: a}, nil
	})
}
