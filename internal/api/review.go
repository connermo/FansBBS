package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// With review on, what accounts of trust level 0 write waits for a
// moderator of its forum, who approves or rejects it.

type reviewListOutput struct {
	Body struct {
		Items []store.ReviewItem `json:"items"`
	}
}

type reviewInput struct {
	Kind string `path:"kind" enum:"post,comment"`
	ID   int64  `path:"id"`
	Body struct {
		Action string `json:"action" enum:"approve,reject" doc:"approve publishes it as if just written. reject deletes it."`
	}
}

// needsReview reports whether what the caller writes in the forum waits
// for approval: review is on, the account is new, and it does not moderate
// there.
func (s *Server) needsReview(ctx context.Context, forumID int64) (bool, error) {
	p := currentPrincipal(ctx)
	if p == nil || p.User.TrustLevel > 0 || p.isStaff() {
		return false, nil
	}
	setting, err := s.review(ctx)
	if err != nil {
		return false, storeError(ctx, err, "site")
	}
	if setting != "new_users" {
		return false, nil
	}
	// A forum's own moderators are trusted there, agent scopes aside.
	mod, err := s.store.ModeratesForum(ctx, p.User.ID, forumID)
	if err != nil {
		return false, storeError(ctx, err, "forum")
	}
	return !mod, nil
}

// reviewReason is why what the caller writes in the forum should wait for
// a moderator: the reason given, found already, or that the account is new
// and the site holds new accounts' writing; empty when it need not wait.
// heldCode is the code in the log of why something was held: the reasons
// are written for moderators.
func heldCode(reason string) string {
	switch {
	case strings.HasPrefix(reason, "敏感词"):
		return "words"
	case strings.HasPrefix(reason, "填写过快"):
		return "fast_post"
	case strings.HasPrefix(reason, "与楼主"):
		return "sockpuppet"
	case reason == "新用户先审后发":
		return "new_user"
	case reason == agentHeldReason:
		return "agent"
	}
	return "other"
}

func (s *Server) reviewReason(ctx context.Context, forumID int64, reason string) (string, error) {
	if reason != "" {
		return reason, nil
	}
	pending, err := s.needsReview(ctx, forumID)
	if err != nil {
		return "", err
	}
	if pending {
		return "新用户先审后发", nil
	}
	return "", nil
}

// giveTrust raises trust levels now and then, until ctx ends; it rides on
// the badge loop's timing.
func (s *Server) giveTrust(ctx context.Context) {
	if n, err := s.store.PromoteTrust(ctx); err != nil && ctx.Err() == nil {
		slog.Error("trust levels: raise", "err", err)
	} else if n > 0 {
		slog.Info("trust levels raised", "count", n)
	}
}

func (s *Server) registerReview(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-review",
		Method:      http.MethodGet,
		Path:        "/api/v1/review",
		Summary:     "Posts and replies waiting for approval (moderators)",
		Description: "Those in the forums the caller moderates, oldest first.",
		Tags:        []string{"moderation"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*reviewListOutput, error) {
		forums, err := s.reportForums(ctx)
		if err != nil {
			return nil, err
		}
		items, err := s.store.ListPending(ctx, forums, 200)
		if err != nil {
			return nil, storeError(ctx, err, "review")
		}
		out := &reviewListOutput{}
		out.Body.Items = items
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "decide-review",
		Method:        http.MethodPost,
		Path:          "/api/v1/review/{kind}/{id}",
		Summary:       "Approve or reject a post or reply waiting for it (moderators)",
		Tags:          []string{"moderation"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *reviewInput) (*struct{}, error) {
		if _, err := requireScope(ctx, ScopeModerate); err != nil {
			return nil, err
		}
		postID := in.ID
		if in.Kind == "comment" {
			c, err := s.store.GetComment(ctx, in.ID)
			if err != nil {
				return nil, storeError(ctx, err, "comment")
			}
			if !c.Pending {
				return nil, storeError(ctx, store.ErrNotFound, "comment waiting for review")
			}
			postID = c.PostID
		}
		post, err := s.readablePost(ctx, postID)
		if err != nil {
			return nil, err
		}
		if mod, err := s.moderatesForum(ctx, post.ForumID); err != nil || !mod {
			if err == nil {
				err = errNotModerator
			}
			return nil, err
		}
		switch {
		case in.Kind == "post" && !post.Pending:
			err = store.ErrNotFound
		case in.Kind == "post" && in.Body.Action == "approve":
			err = s.store.ApprovePost(ctx, in.ID)
		case in.Kind == "post":
			err = s.store.DeletePost(ctx, in.ID)
		case in.Body.Action == "approve":
			err = s.store.ApproveComment(ctx, in.ID)
		default:
			err = s.store.DeleteComment(ctx, in.ID)
		}
		if err != nil {
			return nil, storeError(ctx, err, in.Kind+" waiting for review")
		}
		s.kb.Wake()
		s.logAction(ctx, "review."+in.Body.Action, target{in.Kind, in.ID, post.Title}, map[string]any{"post_id": postID})
		return nil, nil
	})
}
