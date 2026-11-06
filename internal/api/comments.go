package api

import (
	"context"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func (s *Server) listComments(ctx context.Context, postID int64, page PageInput) (*commentListBody, error) {
	after, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	post, err := s.readablePostData(ctx, postID, true)
	if err != nil {
		return nil, err
	}
	mod, err := s.moderatesForum(ctx, post.ForumID)
	if err != nil {
		return nil, err
	}
	comments, err := s.store.ListComments(ctx, postID, after, page.Limit+1, viewerID(ctx), mod)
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

func (s *Server) createComment(ctx context.Context, postID int64, body string, quoteID *int64, quoteText, idempotencyKey string, composeSeconds float64) (*store.Comment, error) {
	p, err := requireWriter(ctx)
	if err != nil {
		return nil, err
	}
	post, err := s.readablePost(ctx, postID)
	if err != nil {
		return nil, err
	}
	if err := s.checkReply(ctx, post); err != nil {
		return nil, err
	}
	if err := s.checkUploads(ctx, post.ForumID, body); err != nil {
		return nil, err
	}
	if err := s.checkNewAccount(ctx, body, true, true); err != nil {
		return nil, err
	}
	reason, err := s.screen(ctx, post.ForumID, false, &body)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		if reason, err = s.spamReason(ctx, post, composeSeconds); err != nil {
			return nil, err
		}
	}
	held, err := s.agentWriteCheck(ctx, post.ForumID, post, "", body, idempotencyKey)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		reason = held
	}
	if reason, err = s.reviewReason(ctx, post.ForumID, reason); err != nil {
		return nil, err
	}
	comment, err := s.store.CreateComment(ctx, store.NewComment{
		PostID: postID, AuthorID: p.User.ID, AgentTokenID: p.agentTokenID(), Pending: reason != "", PendingReason: reason,
		Body: body, QuoteID: quoteID, QuoteText: quoteText, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	if reason != "" {
		logx.Emit(ctx, logx.Event{Name: logx.ContentHeld, Code: heldCode(reason), Message: reason, Attrs: logx.Attrs{"post_id": postID}}.
			Target("comment", comment.ID, ""))
	}
	s.kb.Wake() // a long reply goes into the knowledge base
	return comment, nil
}

func (s *Server) authorizeComment(ctx context.Context, commentID int64) error {
	if _, err := requireAuth(ctx); err != nil {
		return err
	}
	comment, err := s.store.GetComment(ctx, commentID)
	if err != nil {
		return storeError(ctx, err, "comment")
	}
	post, err := s.readablePost(ctx, comment.PostID)
	if err != nil {
		return err
	}
	if ok, err := s.canModify(ctx, comment.Author.ID, post.ForumID); err != nil || !ok {
		if err == nil {
			err = errNotYours
		}
		return err
	}
	if post.Archived {
		if mod, err := s.moderatesForum(ctx, post.ForumID); err != nil || !mod {
			if err == nil {
				err = errPostArchived
			}
			return err
		}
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
		Body           string  `json:"body" minLength:"1" maxLength:"20000" doc:"Markdown source."`
		QuoteID        *int64  `json:"quote_id,omitempty" minimum:"1" doc:"A comment on the same post that this one answers. It is shown above the reply."`
		QuoteText      string  `json:"quote_text,omitempty" maxLength:"1000" doc:"With quote_id, the part of that comment being answered, as it reads on the page; shown above the reply instead of the comment's start."`
		ComposeSeconds float64 `json:"compose_seconds,omitempty" minimum:"0" doc:"Seconds the writer spent since opening the reply box, as a client reports it. A new account that wrote faster than the site's limit is held for review."`
	}
}

type latestCommentsInput struct {
	PageInput
	ForumID int64  `query:"forum_id" minimum:"1" doc:"Only replies in this forum."`
	Order   string `query:"order" enum:"newest,oldest" default:"newest" doc:"newest: the latest replies first, paged back with cursor. oldest: replies after the ID in after, oldest first, for following along."`
	After   int64  `query:"after" minimum:"0" doc:"With order=oldest: return replies with IDs above this. Start with 0, then pass next_after."`
}

type latestCommentsOutput struct {
	Body struct {
		Items      []store.Comment `json:"items"`
		NextCursor string          `json:"next_cursor,omitempty" doc:"With order=newest: pass as cursor for older replies. Absent on the last page."`
		NextAfter  *int64          `json:"next_after,omitempty" doc:"With order=oldest: pass as after next time. Equal to after when nothing new has arrived."`
	}
}

// commentSettle holds the newest replies back from the oldest-first list
// for a moment: IDs are handed out before commit, and a reply committed
// late must not surface behind a reader that has already moved past it.
const commentSettle = eventSettle

func (s *Server) latestComments(ctx context.Context, in *latestCommentsInput) (*latestCommentsOutput, error) {
	q := store.CommentQuery{Viewer: viewerID(ctx), ForumID: in.ForumID, Limit: in.Limit + 1}
	if in.Order == "oldest" {
		q.Ascending, q.After, q.Settle = true, in.After, commentSettle
	} else {
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		q.Before = before
	}
	comments, err := s.store.ListCommentsAcross(ctx, q)
	if err != nil {
		return nil, storeError(ctx, err, "comment")
	}
	out := &latestCommentsOutput{}
	more := len(comments) > in.Limit
	if more {
		comments = comments[:in.Limit]
	}
	if q.Ascending {
		next := in.After
		if len(comments) > 0 {
			next = comments[len(comments)-1].ID
		}
		out.Body.NextAfter = &next
	} else if more {
		out.Body.NextCursor = encodeCursor(comments[len(comments)-1].ID)
	}
	if p := currentPrincipal(ctx); p != nil {
		if err := s.store.FillCommentViewer(ctx, p.User.ID, comments); err != nil {
			return nil, storeError(ctx, err, "comment")
		}
	}
	out.Body.Items = comments
	return out, nil
}

// commentReplies lists the replies that quote a comment, oldest first.
func (s *Server) commentReplies(ctx context.Context, commentID int64, page PageInput) (*commentListBody, error) {
	comment, err := s.store.GetComment(ctx, commentID)
	if err != nil {
		return nil, storeError(ctx, err, "comment")
	}
	if _, err := s.readablePostData(ctx, comment.PostID, true); err != nil {
		return nil, err
	}
	after, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	comments, err := s.store.ListReplies(ctx, commentID, after, page.Limit+1)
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

type commentIDInput struct {
	ID int64 `path:"id"`
}

type updateCommentInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Body string `json:"body" minLength:"1" maxLength:"20000" doc:"Markdown source."`
	}
}

type commentRepliesInput struct {
	PageInput
	ID int64 `path:"id"`
}

func (s *Server) registerComments(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-latest-comments",
		Method:      http.MethodGet,
		Path:        "/api/v1/comments",
		Summary:     "Replies across all posts",
		Description: "The site's latest replies, each with its post named. To follow every reply without missing or repeating one, " +
			"use order=oldest: start with after=0 (or the newest ID you know) and pass next_after back each time. " +
			"Replies on hidden or deleted posts, and deleted replies, are left out.",
		Tags: []string{"comments"},
	}, func(ctx context.Context, in *latestCommentsInput) (*latestCommentsOutput, error) {
		return s.latestComments(ctx, in)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-comment-replies",
		Method:      http.MethodGet,
		Path:        "/api/v1/comments/{id}/replies",
		Summary:     "Replies that quote a comment, oldest first",
		Tags:        []string{"comments"},
	}, func(ctx context.Context, in *commentRepliesInput) (*commentListOutput, error) {
		body, err := s.commentReplies(ctx, in.ID, in.PageInput)
		if err != nil {
			return nil, err
		}
		return &commentListOutput{Body: *body}, nil
	})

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
		comment, err := s.createComment(ctx, in.ID, in.Body.Body, in.Body.QuoteID, strings.TrimSpace(in.Body.QuoteText), in.IdempotencyKey, in.Body.ComposeSeconds)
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
		comment, err := s.updateComment(ctx, in.ID, in.Body.Body)
		if err != nil {
			return nil, err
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
		return nil, s.deleteComment(ctx, in.ID)
	})
}

// commentForum is the forum of the post the comment is on.
func (s *Server) commentForum(ctx context.Context, commentID int64) (int64, error) {
	comment, err := s.store.GetComment(ctx, commentID)
	if err != nil {
		return 0, storeError(ctx, err, "comment")
	}
	post, err := s.store.GetPost(ctx, comment.PostID)
	if err != nil {
		return 0, storeError(ctx, err, "post")
	}
	return post.ForumID, nil
}

// checkCommentUploads is checkUploads for a new text of the comment.
func (s *Server) checkCommentUploads(ctx context.Context, commentID int64, body string) error {
	comment, err := s.store.GetComment(ctx, commentID)
	if err != nil {
		return storeError(ctx, err, "comment")
	}
	post, err := s.store.GetPost(ctx, comment.PostID)
	if err != nil {
		return storeError(ctx, err, "post")
	}
	return s.checkUploads(ctx, post.ForumID, body)
}

// updateComment edits a comment, as PATCH /comments/{id} does.
func (s *Server) updateComment(ctx context.Context, id int64, body string) (*store.Comment, error) {
	if err := s.authorizeComment(ctx, id); err != nil {
		return nil, err
	}
	if err := s.checkCommentUploads(ctx, id, body); err != nil {
		return nil, err
	}
	if err := s.checkNewAccount(ctx, body, false, true); err != nil {
		return nil, err
	}
	if forumID, err := s.commentForum(ctx, id); err != nil {
		return nil, err
	} else if _, err := s.screen(ctx, forumID, true, &body); err != nil {
		return nil, err
	}
	comment, err := s.store.UpdateComment(ctx, id, body)
	if err != nil {
		return nil, storeError(ctx, err, "comment")
	}
	s.kb.Wake()
	return comment, nil
}

// deleteComment deletes a comment, as DELETE /comments/{id} does.
func (s *Server) deleteComment(ctx context.Context, id int64) error {
	if err := s.authorizeComment(ctx, id); err != nil {
		return err
	}
	comment, err := s.store.GetComment(ctx, id)
	if err != nil {
		return storeError(ctx, err, "comment")
	}
	if err := s.store.DeleteComment(ctx, id); err != nil {
		return storeError(ctx, err, "comment")
	}
	s.kb.Wake()
	if comment.Author.ID != currentPrincipal(ctx).User.ID {
		s.logAction(ctx, "comment.delete", target{"comment", comment.ID, excerptOf(comment.Body)}, map[string]any{"post_id": comment.PostID})
	}
	return nil
}
