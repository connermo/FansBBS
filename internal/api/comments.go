package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func (s *Server) listComments(ctx context.Context, postID int64, page PageInput) (*commentListBody, error) {
	after, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	if _, err := s.readablePost(ctx, postID); err != nil {
		return nil, err
	}
	comments, err := s.store.ListComments(ctx, postID, after, page.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "comment")
	}
	out := &commentListBody{}
	if len(comments) > page.Limit {
		comments = comments[:page.Limit]
		out.NextCursor = encodeCursor(comments[len(comments)-1].ID)
	}
	if p := currentPrincipal(ctx); p != nil {
		if err := s.store.FillCommentViewer(ctx, p.User.ID, comments); err != nil {
			return nil, storeError(ctx, err, "comment")
		}
	}
	out.Items = comments
	return out, nil
}

func (s *Server) createComment(ctx context.Context, postID int64, body string, quoteID *int64, idempotencyKey string) (*store.Comment, error) {
	p, err := requireWriter(ctx)
	if err != nil {
		return nil, err
	}
	post, err := s.readablePost(ctx, postID)
	if err != nil {
		return nil, err
	}
	if err := checkReply(ctx, post); err != nil {
		return nil, err
	}
	comment, err := s.store.CreateComment(ctx, store.NewComment{
		PostID: postID, AuthorID: p.User.ID, AgentTokenID: p.agentTokenID(),
		Body: body, QuoteID: quoteID, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	return comment, nil
}

func (s *Server) authorizeComment(ctx context.Context, commentID int64) error {
	p, err := requireAuth(ctx)
	if err != nil {
		return err
	}
	comment, err := s.store.GetComment(ctx, commentID)
	if err != nil {
		return storeError(ctx, err, "comment")
	}
	if !p.canModify(comment.Author.ID) {
		return errNotYours
	}
	post, err := s.readablePost(ctx, comment.PostID)
	if err != nil {
		return err
	}
	if post.Archived && !p.moderates() {
		return errPostArchived
	}
	return nil
}

type commentListBody struct {
	Items      []store.Comment `json:"items"`
	NextCursor string          `json:"next_cursor,omitempty" doc:"Pass as cursor to get the next page. Absent on the last page."`
}

type commentListOutput struct {
	Body commentListBody
}

type commentOutput struct {
	Body store.Comment
}

type listCommentsInput struct {
	PageInput
	ID int64 `path:"id"`
}

type createCommentInput struct {
	ID             int64  `path:"id"`
	IdempotencyKey string `header:"Idempotency-Key" maxLength:"255" doc:"A unique value per intended comment. Repeating a request with the same key returns the original comment."`
	Body           struct {
		Body    string `json:"body" minLength:"1" maxLength:"20000" doc:"Markdown source."`
		QuoteID *int64 `json:"quote_id,omitempty" minimum:"1" doc:"A comment on the same post that this one answers. It is shown above the reply."`
	}
}

type commentIDInput struct {
	ID int64 `path:"id"`
}

type updateCommentInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Body string `json:"body" minLength:"1" maxLength:"20000" doc:"Markdown source."`
	}
}

func (s *Server) registerComments(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-comments",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts/{id}/comments",
		Summary:     "List a post's comments, oldest first",
		Tags:        []string{"comments"},
	}, func(ctx context.Context, in *listCommentsInput) (*commentListOutput, error) {
		body, err := s.listComments(ctx, in.ID, in.PageInput)
		if err != nil {
			return nil, err
		}
		return &commentListOutput{Body: *body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-comment",
		Method:        http.MethodPost,
		Path:          "/api/v1/posts/{id}/comments",
		Summary:       "Reply to a post",
		Tags:          []string{"comments"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createCommentInput) (*commentOutput, error) {
		comment, err := s.createComment(ctx, in.ID, in.Body.Body, in.Body.QuoteID, in.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		return &commentOutput{Body: *comment}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-comment",
		Method:      http.MethodPatch,
		Path:        "/api/v1/comments/{id}",
		Summary:     "Edit a comment",
		Tags:        []string{"comments"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateCommentInput) (*commentOutput, error) {
		if err := s.authorizeComment(ctx, in.ID); err != nil {
			return nil, err
		}
		comment, err := s.store.UpdateComment(ctx, in.ID, in.Body.Body)
		if err != nil {
			return nil, storeError(ctx, err, "comment")
		}
		return &commentOutput{Body: *comment}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-comment",
		Method:        http.MethodDelete,
		Path:          "/api/v1/comments/{id}",
		Summary:       "Delete a comment",
		Tags:          []string{"comments"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *commentIDInput) (*struct{}, error) {
		if err := s.authorizeComment(ctx, in.ID); err != nil {
			return nil, err
		}
		if err := s.store.DeleteComment(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "comment")
		}
		return nil, nil
	})
}
