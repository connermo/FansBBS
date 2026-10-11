package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type forumListBody struct {
	Items []store.Forum `json:"items"`
}

type forumListOutput struct {
	Body forumListBody
}

type forumOutput struct {
	Body store.Forum
}

type forumIDInput struct {
	ID int64 `path:"id"`
}

type createForumInput struct {
	Body struct {
		Slug        string `json:"slug" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" maxLength:"64" doc:"URL-friendly identifier, e.g. kernel."`
		Name        string `json:"name" minLength:"1" maxLength:"64"`
		Description string `json:"description,omitempty" maxLength:"500"`
		Position    int    `json:"position,omitempty" doc:"Forums are listed in ascending position."`
	}
}

type updateForumInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name        *string `json:"name,omitempty" minLength:"1" maxLength:"64"`
		Description *string `json:"description,omitempty" maxLength:"500"`
		Position    *int    `json:"position,omitempty"`
	}
}

// requireAdmin gates forum management: a human administrator's session.
func requireAdmin(ctx context.Context) error {
	p, err := requireHuman(ctx)
	if err != nil {
		return err
	}
	if p.User.Role != store.RoleAdmin {
		return newError(http.StatusForbidden, "", "only administrators can manage forums")
	}
	return nil
}

func (s *Server) registerForums(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-forums",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums",
		Summary:     "List all forums",
		Tags:        []string{"forums"},
	}, func(ctx context.Context, _ *struct{}) (*forumListOutput, error) {
		forums, err := s.store.ListForums(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		out := &forumListOutput{}
		out.Body.Items = forums
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-forum",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}",
		Summary:     "Get a forum",
		Tags:        []string{"forums"},
	}, func(ctx context.Context, in *forumIDInput) (*forumOutput, error) {
		forum, err := s.store.GetForum(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &forumOutput{Body: *forum}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-forum",
		Method:        http.MethodPost,
		Path:          "/api/v1/forums",
		Summary:       "Create a forum (administrators)",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createForumInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		forum, err := s.store.CreateForum(ctx, in.Body.Slug, in.Body.Name, in.Body.Description, in.Body.Position)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &forumOutput{Body: *forum}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-forum",
		Method:      http.MethodPatch,
		Path:        "/api/v1/forums/{id}",
		Summary:     "Update a forum (administrators)",
		Tags:        []string{"forums"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateForumInput) (*forumOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		forum, err := s.store.UpdateForum(ctx, in.ID, store.ForumPatch{
			Name: in.Body.Name, Description: in.Body.Description, Position: in.Body.Position,
		})
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &forumOutput{Body: *forum}, nil
	})
}

type postListBody struct {
	Items      []store.Post `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty" doc:"Pass as cursor to get the next page. Absent on the last page."`
}

type postListOutput struct {
	Body postListBody
}

type postOutput struct {
	Body store.Post
}

type listPostsInput struct {
	PageInput
	ForumID     int64 `query:"forum_id" minimum:"1" doc:"Only posts in this forum. Omit for all forums."`
	IncludeBody bool  `query:"include_body" doc:"Include each post's Markdown body. Off by default to keep lists small."`
}

type listForumPostsInput struct {
	PageInput
	ID          int64 `path:"id"`
	IncludeBody bool  `query:"include_body" doc:"Include each post's Markdown body. Off by default to keep lists small."`
}

type postIDInput struct {
	ID int64 `path:"id"`
}

type createPostInput struct {
	IdempotencyKey string `header:"Idempotency-Key" maxLength:"255" doc:"A unique value per intended post. Repeating a request with the same key returns the original post."`
	Body           struct {
		ForumID int64  `json:"forum_id" minimum:"1"`
		Title   string `json:"title" minLength:"1" maxLength:"200"`
		Body    string `json:"body" minLength:"1" maxLength:"100000" doc:"Markdown source."`
	}
}

type updatePostInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Title *string `json:"title,omitempty" minLength:"1" maxLength:"200"`
		Body  *string `json:"body,omitempty" minLength:"1" maxLength:"100000" doc:"Markdown source."`
	}
}

func (s *Server) listPosts(ctx context.Context, forumID int64, page PageInput, includeBody bool) (*postListBody, error) {
	before, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	// One extra row tells whether another page follows.
	posts, err := s.store.ListPosts(ctx, forumID, before, page.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	out := &postListBody{}
	if len(posts) > page.Limit {
		posts = posts[:page.Limit]
		out.NextCursor = encodeCursor(posts[len(posts)-1].ID)
	}
	if !includeBody {
		for i := range posts {
			posts[i].Body = ""
		}
	}
	out.Items = posts
	return out, nil
}

func (s *Server) listComments(ctx context.Context, postID int64, page PageInput) (*commentListBody, error) {
	after, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.GetPost(ctx, postID); err != nil {
		return nil, storeError(ctx, err, "post")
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
	out.Items = comments
	return out, nil
}

// createPost and createComment serve both the REST endpoints and the MCP
// tools. Content written with an agent token is recorded as the agent's.
func (s *Server) createPost(ctx context.Context, forumID int64, title, body, idempotencyKey string) (*store.Post, error) {
	p, err := requireScope(ctx, ScopeWrite)
	if err != nil {
		return nil, err
	}
	post, err := s.store.CreatePost(ctx, store.NewPost{
		ForumID: forumID, AuthorID: p.User.ID, AgentTokenID: p.agentTokenID(),
		Title: title, Body: body, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	s.kb.Wake()
	return post, nil
}

func (s *Server) createComment(ctx context.Context, postID int64, body, idempotencyKey string) (*store.Comment, error) {
	p, err := requireScope(ctx, ScopeWrite)
	if err != nil {
		return nil, err
	}
	comment, err := s.store.CreateComment(ctx, store.NewComment{
		PostID: postID, AuthorID: p.User.ID, AgentTokenID: p.agentTokenID(),
		Body: body, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	return comment, nil
}

func (s *Server) registerPosts(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-posts",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts",
		Summary:     "List posts across forums, newest first",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *listPostsInput) (*postListOutput, error) {
		body, err := s.listPosts(ctx, in.ForumID, in.PageInput, in.IncludeBody)
		if err != nil {
			return nil, err
		}
		return &postListOutput{Body: *body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-forum-posts",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}/posts",
		Summary:     "List a forum's posts, newest first",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *listForumPostsInput) (*postListOutput, error) {
		if _, err := s.store.GetForum(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		body, err := s.listPosts(ctx, in.ID, in.PageInput, in.IncludeBody)
		if err != nil {
			return nil, err
		}
		return &postListOutput{Body: *body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-post",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts/{id}",
		Summary:     "Get a post with its Markdown body",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *postIDInput) (*postOutput, error) {
		post, err := s.store.GetPost(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		return &postOutput{Body: *post}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-post",
		Method:        http.MethodPost,
		Path:          "/api/v1/posts",
		Summary:       "Publish a post",
		Tags:          []string{"posts"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createPostInput) (*postOutput, error) {
		post, err := s.createPost(ctx, in.Body.ForumID, in.Body.Title, in.Body.Body, in.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		return &postOutput{Body: *post}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-post",
		Method:      http.MethodPatch,
		Path:        "/api/v1/posts/{id}",
		Summary:     "Edit a post",
		Tags:        []string{"posts"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updatePostInput) (*postOutput, error) {
		if err := s.authorizePost(ctx, in.ID); err != nil {
			return nil, err
		}
		post, err := s.store.UpdatePost(ctx, in.ID, store.PostPatch{Title: in.Body.Title, Body: in.Body.Body})
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		s.kb.Wake()
		return &postOutput{Body: *post}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-post",
		Method:        http.MethodDelete,
		Path:          "/api/v1/posts/{id}",
		Summary:       "Delete a post",
		Tags:          []string{"posts"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *postIDInput) (*struct{}, error) {
		if err := s.authorizePost(ctx, in.ID); err != nil {
			return nil, err
		}
		if err := s.store.DeletePost(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "post")
		}
		return nil, nil
	})
}

var errNotYours = newError(http.StatusForbidden, "", "you can only change your own content")

// authorizePost checks that the caller may edit or delete the post.
func (s *Server) authorizePost(ctx context.Context, postID int64) error {
	p, err := requireAuth(ctx)
	if err != nil {
		return err
	}
	post, err := s.store.GetPost(ctx, postID)
	if err != nil {
		return storeError(ctx, err, "post")
	}
	if !p.canModify(post.Author.ID) {
		return errNotYours
	}
	return nil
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
		Body string `json:"body" minLength:"1" maxLength:"20000" doc:"Markdown source."`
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
		comment, err := s.createComment(ctx, in.ID, in.Body.Body, in.IdempotencyKey)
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
