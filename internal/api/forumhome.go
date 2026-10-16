package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// What the home page of a forum, and of the site, shows beside its list of
// posts, and the rules its moderators write for it.

type forumSummaryOutput struct {
	Body store.ForumSummary
}

type forumCalendarInput struct {
	ID   int64  `path:"id"`
	Zone string `query:"tz" maxLength:"64" default:"UTC" doc:"The IANA time zone days are counted in, such as Asia/Shanghai."`
}

type siteCalendarInput struct {
	Zone string `query:"tz" maxLength:"64" default:"UTC" doc:"The IANA time zone days are counted in, such as Asia/Shanghai."`
}

type aboutBody struct {
	About string `json:"about" maxLength:"10000" doc:"Rules and introduction, as Markdown; empty for none."`
}

type forumAboutInput struct {
	ID   int64 `path:"id"`
	Body aboutBody
}

type siteAboutInput struct {
	Body aboutBody
}

type aboutOutput struct {
	Body aboutBody
}

// forumSummary answers for the forum, or the site for 0, once the caller
// may read it.
func (s *Server) forumSummary(ctx context.Context, id int64) (*forumSummaryOutput, error) {
	if id != 0 {
		if _, err := s.forums(ctx, id); err != nil {
			return nil, err
		}
	}
	sum, err := s.store.ForumSummary(ctx, viewerID(ctx), id)
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	return &forumSummaryOutput{Body: *sum}, nil
}

func (s *Server) forumCalendar(ctx context.Context, id int64, zone string) (*calendarOutput, error) {
	if err := checkZone(zone); err != nil {
		return nil, err
	}
	if id != 0 {
		if _, err := s.forums(ctx, id); err != nil {
			return nil, err
		}
	}
	days, err := s.store.ForumCalendar(ctx, viewerID(ctx), id, zone)
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	out := &calendarOutput{}
	out.Body.Days = days
	return out, nil
}

func (s *Server) registerForumHome(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "forum-summary",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}/summary",
		Summary:     "What a forum's home page shows: rules, counts, pinned and lively posts, sub-forums, who writes there, tags",
		Description: "The forum's sub-forums are counted in with it; only those the caller may read.",
		Tags:        []string{"forums"},
	}, func(ctx context.Context, in *forumIDInput) (*forumSummaryOutput, error) {
		return s.forumSummary(ctx, in.ID)
	})

	huma.Register(api, huma.Operation{
		OperationID: "forum-calendar",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}/calendar",
		Summary:     "How much was written in a forum each day of the last year",
		Tags:        []string{"forums"},
	}, func(ctx context.Context, in *forumCalendarInput) (*calendarOutput, error) {
		return s.forumCalendar(ctx, in.ID, in.Zone)
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-forum-about",
		Method:      http.MethodPut,
		Path:        "/api/v1/forums/{id}/about",
		Summary:     "Write a forum's rules and introduction (its moderators)",
		Tags:        []string{"forums"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *forumAboutInput) (*aboutOutput, error) {
		if _, err := requireVerified(ctx, ScopeModerate); err != nil {
			return nil, err
		}
		if _, err := s.forums(ctx, in.ID); err != nil {
			return nil, err
		}
		mod, err := s.moderatesForum(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if !mod {
			return nil, newError(http.StatusForbidden, "", "only the forum's moderators can do this")
		}
		if err := s.store.SetForumAbout(ctx, in.ID, in.Body.About); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &aboutOutput{Body: in.Body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "site-summary",
		Method:      http.MethodGet,
		Path:        "/api/v1/site/summary",
		Summary:     "What the site's home page shows: rules, counts, pinned and lively posts, forums, who writes, tags, newcomers",
		Description: "Only forums the caller may read are counted.",
		Tags:        []string{"site"},
	}, func(ctx context.Context, _ *struct{}) (*forumSummaryOutput, error) {
		return s.forumSummary(ctx, 0)
	})

	huma.Register(api, huma.Operation{
		OperationID: "site-calendar",
		Method:      http.MethodGet,
		Path:        "/api/v1/site/calendar",
		Summary:     "How much was written on the site each day of the last year",
		Tags:        []string{"site"},
	}, func(ctx context.Context, in *siteCalendarInput) (*calendarOutput, error) {
		return s.forumCalendar(ctx, 0, in.Zone)
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-site-about",
		Method:      http.MethodPut,
		Path:        "/api/v1/site/about",
		Summary:     "Write the site's rules and introduction (administrators)",
		Tags:        []string{"site"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *siteAboutInput) (*aboutOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.SetSetting(ctx, store.SettingAbout, in.Body.About); err != nil {
			return nil, storeError(ctx, err, "site")
		}
		return &aboutOutput{Body: in.Body}, nil
	})
}
