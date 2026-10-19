package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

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
		p, err := requireVerified(ctx, ScopeWrite)
		if err != nil {
			return nil, err
		}
		b := in.Body
		if (b.PostID == nil) == (b.CommentID == nil) {
			return nil, newError(http.StatusUnprocessableEntity, "", "give exactly one of post_id and comment_id")
		}
		// What the reporter cannot read is not there to report.
		postID := b.PostID
		if b.CommentID != nil {
			comment, err := s.store.GetComment(ctx, *b.CommentID)
			if err != nil {
				return nil, storeError(ctx, err, "reported content")
			}
			postID = &comment.PostID
		}
		if _, err := s.readablePost(ctx, *postID); err != nil {
			return nil, err
		}
		id, err := s.store.CreateReport(ctx, p.User.ID, b.PostID, b.CommentID, b.Reason)
		if err != nil {
			return nil, storeError(ctx, err, "reported content")
		}
		report, err := s.store.GetReport(ctx, id)
		if err != nil {
			return nil, storeError(ctx, err, "report")
		}
		s.afterReport(ctx, report)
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
		forums, err := s.reportForums(ctx)
		if err != nil {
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
		reports, err := s.store.ListReports(ctx, status, forums, before, in.Limit+1)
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
		if _, err := requireScope(ctx, ScopeModerate); err != nil {
			return nil, err
		}
		report, err := s.store.GetReport(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "report")
		}
		if mod, err := s.moderatesForum(ctx, report.ForumID); err != nil || !mod {
			if err == nil {
				err = errNotModerator
			}
			return nil, err
		}
		report, err = s.store.ResolveReport(ctx, in.ID, in.Body.Status, currentPrincipal(ctx).User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "report")
		}
		s.logAction(ctx, "report."+in.Body.Status, target{"report", report.ID, report.Title}, map[string]any{"post_id": report.PostID, "comment_id": report.CommentID})
		return &reportOutput{Body: *report}, nil
	})
}

// reportForums is where the caller handles reports: nil for everywhere, for
// staff, or the forums they are named to moderate.
func (s *Server) reportForums(ctx context.Context) ([]int64, error) {
	p, err := requireScope(ctx, ScopeModerate)
	if err != nil {
		return nil, err
	}
	if p.isStaff() {
		return nil, nil
	}
	forums, err := s.store.ModeratedForums(ctx, p.User.ID)
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	if len(forums) == 0 {
		return nil, newError(http.StatusForbidden, "", "only moderators and administrators can do this")
	}
	return forums, nil
}
