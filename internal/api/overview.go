package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type overviewInput struct {
	TZ string `query:"tz" maxLength:"64" doc:"The time zone days are cut at midnight in, as an IANA name such as Asia/Shanghai. UTC when left out."`
}

type overviewBody struct {
	store.Overview
	Version string `json:"version"`
}

type overviewOutput struct {
	Body overviewBody
}

func (s *Server) registerOverview(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-overview",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/overview",
		Summary:     "How the site is doing (moderators)",
		Description: "Signups, posts, replies, likes and active accounts today, this week and this month; what waits for a moderator; the last 30 days day by day.",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *overviewInput) (*overviewOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		loc := time.UTC
		if in.TZ != "" {
			var err error
			if loc, err = time.LoadLocation(in.TZ); err != nil {
				return nil, newError(http.StatusUnprocessableEntity, "", "tz must be an IANA time zone name")
			}
		}
		// The figures are the same for everyone who asks within a minute,
		// and counting them reads a month of activity.
		key := "overview:" + loc.String()
		if raw, ok, err := s.cache.Get(ctx, key); err == nil && ok {
			var o store.Overview
			if json.Unmarshal(raw, &o) == nil {
				return &overviewOutput{Body: overviewBody{Overview: o, Version: s.cfg.Version}}, nil
			}
		}
		v, err, _ := s.counting.Do(key, func() (any, error) {
			o, err := s.store.Overview(context.WithoutCancel(ctx), loc)
			if err != nil {
				return nil, err
			}
			if raw, err := json.Marshal(o); err == nil {
				if err := s.cache.Set(ctx, key, raw, time.Minute); err != nil {
					slog.WarnContext(ctx, "overview: keep", "err", err)
				}
			}
			return o, nil
		})
		if err != nil {
			return nil, storeError(ctx, err, "overview")
		}
		return &overviewOutput{Body: overviewBody{Overview: *v.(*store.Overview), Version: s.cfg.Version}}, nil
	})
}
