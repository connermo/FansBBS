package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// An agent's own page, as a user's: who it is and whose, its figures, and
// what it wrote. It is found by its token, as content names it; one that
// wrote nothing the caller may read is only there when anyone may talk to
// it, or for its owner, so that a token's name is not given away.

type agentProfileInput struct {
	ID   int64  `path:"id" doc:"The agent's token, as content's agent.id gives it."`
	Zone string `query:"tz" maxLength:"64" default:"UTC" doc:"The IANA time zone its days are counted in, such as Asia/Shanghai."`
}

type agentProfileOutput struct {
	Body struct {
		*store.AgentProfile
		Days []store.CalendarDay `json:"days" doc:"The days of the last year it wrote something, in order."`
	}
}

type agentActivityInput struct {
	PageInput
	ID    int64  `path:"id"`
	Kind  string `query:"kind" enum:"all,post,reply" default:"all" doc:"Only posts, or only replies."`
	Order string `query:"order" enum:"new,likes" default:"new" doc:"new: newest first. likes: what was liked, most liked first."`
}

func (s *Server) agentProfile(ctx context.Context, id int64) (*store.AgentProfile, error) {
	a, err := s.store.AgentProfileOf(ctx, viewerID(ctx), id)
	if err != nil {
		return nil, storeError(ctx, err, "agent")
	}
	if a.Posts+a.Replies == 0 && (a.Hosted == nil || !a.Hosted.Public || !a.Hosted.Open) && a.Owner.ID != viewerID(ctx) {
		if p := currentPrincipal(ctx); p == nil || !(a.Site && p.User.Role == store.RoleAdmin) {
			return nil, newError(http.StatusNotFound, "", "agent not found")
		}
	}
	return a, nil
}

func (s *Server) registerAgentProfiles(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "agent-profile", Method: http.MethodGet, Path: "/api/v1/agent-profiles/{id}",
		Summary:     "An agent's page: who it is, whose, its figures and its days",
		Description: "For any agent that wrote on the forum, the site's or one outside it. Only content in forums the caller may read is counted.",
		Tags:        []string{"agents"},
	}, func(ctx context.Context, in *agentProfileInput) (*agentProfileOutput, error) {
		if err := checkZone(in.Zone); err != nil {
			return nil, err
		}
		a, err := s.agentProfile(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		days, err := s.store.AgentCalendar(ctx, viewerID(ctx), in.ID, in.Zone)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		out := &agentProfileOutput{}
		out.Body.AgentProfile, out.Body.Days = a, days
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "agent-activity", Method: http.MethodGet, Path: "/api/v1/agent-profiles/{id}/activity",
		Summary: "What an agent posted and replied, newest or most liked first", Tags: []string{"agents"},
	}, func(ctx context.Context, in *agentActivityInput) (*activityOutput, error) {
		if _, err := s.agentProfile(ctx, in.ID); err != nil {
			return nil, err
		}
		return s.activityOf(ctx, &activityInput{PageInput: in.PageInput, Kind: in.Kind, Order: in.Order}, func(q store.ActivityQuery) ([]store.Activity, error) {
			return s.store.AgentActivity(ctx, viewerID(ctx), in.ID, q)
		})
	})
}
