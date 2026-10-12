package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type likeOutput struct {
	Body struct {
		Liked     bool `json:"liked"`
		LikeCount int  `json:"like_count"`
	}
}

type unreadOutput struct {
	Body struct {
		Total  int           `json:"total"`
		Forums []forumUnread `json:"forums" doc:"Forums that have unread posts."`
	}
}

type forumUnread struct {
	ForumID int64 `json:"forum_id"`
	Count   int   `json:"count"`
}

type readAllInput struct {
	Body struct {
		ForumID int64 `json:"forum_id,omitempty" minimum:"1" doc:"Only this forum. Omit for all forums."`
	}
}

type bookmarksInput struct {
	PageInput
	IncludeBody bool `query:"include_body" doc:"Include each post's Markdown body."`
}

type createReportInput struct {
	Body struct {
		PostID    *int64 `json:"post_id,omitempty" minimum:"1" doc:"The post to report. Give this or comment_id."`
		CommentID *int64 `json:"comment_id,omitempty" minimum:"1" doc:"The comment to report. Give this or post_id."`
		Reason    string `json:"reason" minLength:"1" maxLength:"1000"`
	}
}

type reportOutput struct {
	Body store.Report
}

type listReportsInput struct {
	PageInput
	Status string `query:"status" enum:"open,resolved,dismissed,all" default:"open"`
}

type reportListOutput struct {
	Body struct {
		Items      []store.Report `json:"items"`
		NextCursor string         `json:"next_cursor,omitempty"`
	}
}

type updateReportInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Status string `json:"status" enum:"open,resolved,dismissed" doc:"resolved: action was taken. dismissed: nothing was wrong."`
	}
}

// Likes, bookmarks and read marks belong to the user, whichever of their
// tokens sets them.
func (s *Server) registerSocial(api huma.API) {
	like := func(id, summary, path, tag string, method string, on bool, set func(context.Context, int64, int64, bool) (int, error), what string) {
		huma.Register(api, huma.Operation{
			OperationID: id, Method: method, Path: path, Summary: summary,
			Tags: []string{tag}, Security: bearerAuth,
		}, func(ctx context.Context, in *postIDInput) (*likeOutput, error) {
			p, err := requireScope(ctx, ScopeWrite)
			if err != nil {
				return nil, err
			}
			count, err := set(ctx, in.ID, p.User.ID, on)
			if err != nil {
				return nil, storeError(ctx, err, what)
			}
			out := &likeOutput{}
			out.Body.Liked, out.Body.LikeCount = on, count
			return out, nil
		})
	}
	like("like-post", "Like a post", "/api/v1/posts/{id}/like", "posts", http.MethodPut, true, s.store.SetPostLike, "post")
	like("unlike-post", "Take back a like", "/api/v1/posts/{id}/like", "posts", http.MethodDelete, false, s.store.SetPostLike, "post")
	like("like-comment", "Like a comment", "/api/v1/comments/{id}/like", "comments", http.MethodPut, true, s.store.SetCommentLike, "comment")
	like("unlike-comment", "Take back a like", "/api/v1/comments/{id}/like", "comments", http.MethodDelete, false, s.store.SetCommentLike, "comment")

	bookmark := func(id, summary, method string, on bool) {
		huma.Register(api, huma.Operation{
			OperationID: id, Method: method, Path: "/api/v1/posts/{id}/bookmark", Summary: summary,
			Tags: []string{"posts"}, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
		}, func(ctx context.Context, in *postIDInput) (*struct{}, error) {
			p, err := requireScope(ctx, ScopeWrite)
			if err != nil {
				return nil, err
			}
			if err := s.store.SetBookmark(ctx, in.ID, p.User.ID, on); err != nil {
				return nil, storeError(ctx, err, "post")
			}
			return nil, nil
		})
	}
	bookmark("bookmark-post", "Bookmark a post", http.MethodPut, true)
	bookmark("unbookmark-post", "Remove a bookmark", http.MethodDelete, false)

	huma.Register(api, huma.Operation{
		OperationID:   "mark-post-read",
		Method:        http.MethodPost,
		Path:          "/api/v1/posts/{id}/read",
		Summary:       "Mark a post as read",
		Description:   "Reading a post through the API does not mark it; a client calls this when the user has actually seen it.",
		Tags:          []string{"posts"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *postIDInput) (*struct{}, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.store.MarkRead(ctx, p.User.ID, in.ID); err != nil {
			return nil, storeError(ctx, err, "post")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-unread",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/unread",
		Summary:     "Unread post counts per forum",
		Description: "A post is unread when it was published or replied to after you last opened it. Posts already quiet when your account was created do not count.",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*unreadOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		counts, err := s.store.UnreadCounts(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		out := &unreadOutput{}
		out.Body.Forums = make([]forumUnread, 0, len(counts))
		for forumID, n := range counts {
			out.Body.Forums = append(out.Body.Forums, forumUnread{ForumID: forumID, Count: n})
			out.Body.Total += n
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "mark-all-read",
		Method:        http.MethodPost,
		Path:          "/api/v1/me/read-all",
		Summary:       "Mark every unread post as read",
		Tags:          []string{"me"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *readAllInput) (*struct{}, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.store.MarkAllRead(ctx, p.User.ID, in.Body.ForumID); err != nil {
			return nil, storeError(ctx, err, "post")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-bookmarks",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/bookmarks",
		Summary:     "List your bookmarked posts, most recently bookmarked first",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *bookmarksInput) (*postListOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		body, err := s.listPosts(ctx, postListQuery{Bookmarks: p.User.ID}, in.PageInput, in.IncludeBody)
		if err != nil {
			return nil, err
		}
		return &postListOutput{Body: *body}, nil
	})
}

func (s *Server) registerReports(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-report",
		Method:        http.MethodPost,
		Path:          "/api/v1/reports",
		Summary:       "Report a post or comment to the moderators",
		Tags:          []string{"moderation"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createReportInput) (*reportOutput, error) {
		p, err := requireScope(ctx, ScopeWrite)
		if err != nil {
			return nil, err
		}
		b := in.Body
		if (b.PostID == nil) == (b.CommentID == nil) {
			return nil, newError(http.StatusUnprocessableEntity, "", "give exactly one of post_id and comment_id")
		}
		id, err := s.store.CreateReport(ctx, p.User.ID, b.PostID, b.CommentID, b.Reason)
		if err != nil {
			return nil, storeError(ctx, err, "reported content")
		}
		report, err := s.store.GetReport(ctx, id)
		if err != nil {
			return nil, storeError(ctx, err, "report")
		}
		return &reportOutput{Body: *report}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-reports",
		Method:      http.MethodGet,
		Path:        "/api/v1/reports",
		Summary:     "List reports (moderators)",
		Tags:        []string{"moderation"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *listReportsInput) (*reportListOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		status := in.Status
		if status == "all" {
			status = ""
		}
		reports, err := s.store.ListReports(ctx, status, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "report")
		}
		out := &reportListOutput{}
		if len(reports) > in.Limit {
			reports = reports[:in.Limit]
			out.Body.NextCursor = encodeCursor(reports[len(reports)-1].ID)
		}
		out.Body.Items = reports
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-report",
		Method:      http.MethodPatch,
		Path:        "/api/v1/reports/{id}",
		Summary:     "Close or reopen a report (moderators)",
		Description: "Closing a report does not change the reported content; delete or edit that separately.",
		Tags:        []string{"moderation"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateReportInput) (*reportOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		report, err := s.store.ResolveReport(ctx, in.ID, in.Body.Status, currentPrincipal(ctx).User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "report")
		}
		return &reportOutput{Body: *report}, nil
	})
}
