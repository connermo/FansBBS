package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Badges are kept by administrators. Those with a rule are given by the
// server by itself, every BadgeEvery.

type badgeOutput struct {
	Body store.Badge
}

type badgeListOutput struct {
	Body struct {
		Items []store.Badge `json:"items"`
	}
}

type userBadgesOutput struct {
	Body struct {
		Items []store.UserBadge `json:"items"`
	}
}

type badgeIDInput struct {
	ID int64 `path:"id"`
}

type createBadgeInput struct {
	Body struct {
		Name        string `json:"name" minLength:"1" maxLength:"30"`
		Description string `json:"description,omitempty" maxLength:"200"`
		Tier        string `json:"tier" enum:"gold,silver,bronze"`
		Rule        string `json:"rule,omitempty" enum:",posts,replies,likes_received,days" doc:"Give the badge by itself to whoever reaches threshold: posts, replies, likes received, or days since joining. Omit to give it by hand only."`
		Threshold   int    `json:"threshold,omitempty" minimum:"0" maximum:"1000000"`
		Enabled     *bool  `json:"enabled,omitempty" doc:"Defaults to true."`
	}
}

type updateBadgeInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name        *string `json:"name,omitempty" minLength:"1" maxLength:"30"`
		Description *string `json:"description,omitempty" maxLength:"200"`
		Tier        *string `json:"tier,omitempty" enum:"gold,silver,bronze"`
		Rule        *string `json:"rule,omitempty" enum:",posts,replies,likes_received,days"`
		Threshold   *int    `json:"threshold,omitempty" minimum:"0" maximum:"1000000"`
		Enabled     *bool   `json:"enabled,omitempty"`
	}
}

type grantBadgeInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Username string `json:"username" minLength:"1" maxLength:"32"`
		Reason   string `json:"reason,omitempty" maxLength:"200" doc:"Shown with the badge on the user's page."`
	}
}

type revokeBadgeInput struct {
	ID       int64  `path:"id"`
	Username string `path:"username" maxLength:"32"`
}

// giveBadges gives badges by their rules now and then, until ctx ends.
func (s *Server) giveBadges(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.BadgeEvery)
	defer ticker.Stop()
	for {
		s.giveTrust(ctx)
		if n, err := s.store.GrantBadgesByRule(ctx); err != nil && ctx.Err() == nil {
			slog.Error("badges: give by rule", "err", err)
		} else if n > 0 {
			slog.Info("badges given by rule", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) registerBadges(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-badges",
		Method:      http.MethodGet,
		Path:        "/api/v1/badges",
		Summary:     "List badges",
		Tags:        []string{"badges"},
	}, func(ctx context.Context, _ *struct{}) (*badgeListOutput, error) {
		items, err := s.store.ListBadges(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		out := &badgeListOutput{}
		out.Body.Items = items
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "user-badges",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}/badges",
		Summary:     "A user's badges, best first",
		Tags:        []string{"badges"},
	}, func(ctx context.Context, in *profileInput) (*userBadgesOutput, error) {
		if _, err := s.store.GetProfile(ctx, in.Username); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		items, err := s.store.UserBadges(ctx, in.Username)
		if err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		out := &userBadgesOutput{}
		out.Body.Items = items
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-badge",
		Method:        http.MethodPost,
		Path:          "/api/v1/badges",
		Summary:       "Add a badge (administrators)",
		Tags:          []string{"badges"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createBadgeInput) (*badgeOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		b := in.Body
		enabled := b.Enabled == nil || *b.Enabled
		badge, err := s.store.CreateBadge(ctx, store.Badge{Name: b.Name, Description: b.Description, Tier: b.Tier,
			Rule: b.Rule, Threshold: b.Threshold, Enabled: enabled})
		if err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		s.logAction(ctx, "badge.create", target{"badge", badge.ID, badge.Name}, nil)
		return &badgeOutput{Body: *badge}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-badge",
		Method:      http.MethodPatch,
		Path:        "/api/v1/badges/{id}",
		Summary:     "Change a badge (administrators)",
		Tags:        []string{"badges"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateBadgeInput) (*badgeOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		b := in.Body
		badge, err := s.store.UpdateBadge(ctx, in.ID, store.BadgePatch{Name: b.Name, Description: b.Description, Tier: b.Tier,
			Rule: b.Rule, Threshold: b.Threshold, Enabled: b.Enabled})
		if err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		s.logAction(ctx, "badge.update", target{"badge", badge.ID, badge.Name}, changes(map[string]any{
			"name": b.Name, "description": b.Description, "tier": b.Tier, "rule": b.Rule, "threshold": b.Threshold, "enabled": b.Enabled,
		}))
		return &badgeOutput{Body: *badge}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-badge",
		Method:        http.MethodDelete,
		Path:          "/api/v1/badges/{id}",
		Summary:       "Delete a badge, taking it from everyone (administrators)",
		Tags:          []string{"badges"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *badgeIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		badge, err := s.store.GetBadge(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		if err := s.store.DeleteBadge(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		s.logAction(ctx, "badge.delete", target{"badge", badge.ID, badge.Name}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "grant-badge",
		Method:        http.MethodPost,
		Path:          "/api/v1/badges/{id}/grants",
		Summary:       "Give a badge to someone (administrators)",
		Tags:          []string{"badges"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *grantBadgeInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.GrantBadge(ctx, in.ID, in.Body.Username, currentPrincipal(ctx).User.ID, in.Body.Reason); err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		s.logAction(ctx, "badge.grant", target{"badge", in.ID, ""}, map[string]any{"username": in.Body.Username, "reason": in.Body.Reason})
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "revoke-badge",
		Method:        http.MethodDelete,
		Path:          "/api/v1/badges/{id}/grants/{username}",
		Summary:       "Take a badge back (administrators)",
		Tags:          []string{"badges"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *revokeBadgeInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.RevokeBadge(ctx, in.ID, in.Username); err != nil {
			return nil, storeError(ctx, err, "badge")
		}
		s.logAction(ctx, "badge.revoke", target{"badge", in.ID, ""}, map[string]any{"username": in.Username})
		return nil, nil
	})
}
