package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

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

	huma.Register(api, huma.Operation{
		OperationID:   "delete-forum",
		Method:        http.MethodDelete,
		Path:          "/api/v1/forums/{id}",
		Summary:       "Delete an empty forum (administrators)",
		Description:   "A forum that still has posts cannot be deleted; move or delete them first.",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *forumIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.DeleteForum(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return nil, nil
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
	ForumID     int64  `query:"forum_id" minimum:"1" doc:"Only posts in this forum. Omit for all forums."`
	Author      string `query:"author" maxLength:"32" doc:"Only posts by this username."`
	Sort        string `query:"sort" enum:"newest,active,hot" default:"newest" doc:"newest: by publication. active: by latest reply. hot: by likes and replies. Within one forum, pinned posts come first."`
	IncludeBody bool   `query:"include_body" doc:"Include each post's Markdown body. Off by default to keep lists small."`
}

type listForumPostsInput struct {
	PageInput
	ID          int64  `path:"id"`
	Sort        string `query:"sort" enum:"newest,active,hot" default:"newest" doc:"newest: by publication. active: by latest reply. hot: by likes and replies. Pinned posts come first."`
	IncludeBody bool   `query:"include_body" doc:"Include each post's Markdown body. Off by default to keep lists small."`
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
		Title    *string `json:"title,omitempty" minLength:"1" maxLength:"200"`
		Body     *string `json:"body,omitempty" minLength:"1" maxLength:"100000" doc:"Markdown source."`
		Pinned   *bool   `json:"pinned,omitempty" doc:"Moderators only."`
		Featured *bool   `json:"featured,omitempty" doc:"Moderators only."`
		ForumID  *int64  `json:"forum_id,omitempty" minimum:"1" doc:"Move the post to another forum. Moderators only."`
	}
}

// postListQuery says which posts a list shows; listPosts adds the paging.
type postListQuery struct {
	ForumID int64
	Author  string
	Sort    string
	// Bookmarks lists the caller's bookmarks instead, most recent first.
	Bookmarks int64
}

// Post list cursors carry what the ordering needs to continue: the last
// post's place for the keyset-paginated sorts, an offset for the others.
//
//	n:<pinned>:<id>              newest
//	a:<pinned>:<micros>:<id>     active
//	o:<offset>                   hot, bookmarks
func encodePostCursor(q postListQuery, last store.Post, shown int) string {
	pinned := 0
	if q.ForumID != 0 && last.Pinned {
		pinned = 1
	}
	var raw string
	switch {
	case q.Bookmarks != 0 || q.Sort == store.SortHot:
		raw = fmt.Sprintf("o:%d", shown)
	case q.Sort == store.SortActive:
		raw = fmt.Sprintf("a:%d:%d:%d", pinned, last.LastActivityAt.UnixMicro(), last.ID)
	default:
		raw = fmt.Sprintf("n:%d:%d", pinned, last.ID)
	}
	return encodeCursorText(raw)
}

func decodePostCursor(q postListQuery, cursor string) (after *store.PostPosition, offset int, err error) {
	if cursor == "" {
		return nil, 0, nil
	}
	raw, err := decodeCursorText(cursor)
	if err != nil {
		return nil, 0, err
	}
	parts := strings.Split(raw, ":")
	nums := make([]int64, len(parts)-1)
	for i, part := range parts[1:] {
		if nums[i], err = strconv.ParseInt(part, 10, 64); err != nil || nums[i] < 0 {
			return nil, 0, errInvalidCursor
		}
	}
	want := "n"
	switch {
	case q.Bookmarks != 0 || q.Sort == store.SortHot:
		want = "o"
	case q.Sort == store.SortActive:
		want = "a"
	}
	// A cursor only continues the list it came from.
	switch {
	case parts[0] != want:
	case want == "o" && len(nums) == 1 && nums[0] <= 100000:
		return nil, int(nums[0]), nil
	case want == "a" && len(nums) == 3:
		return &store.PostPosition{Pinned: nums[0] == 1, Activity: time.UnixMicro(nums[1]), ID: nums[2]}, 0, nil
	case want == "n" && len(nums) == 2:
		return &store.PostPosition{Pinned: nums[0] == 1, ID: nums[1]}, 0, nil
	}
	return nil, 0, errInvalidCursor
}

func (s *Server) listPosts(ctx context.Context, q postListQuery, page PageInput, includeBody bool) (*postListBody, error) {
	after, offset, err := decodePostCursor(q, page.Cursor)
	if err != nil {
		return nil, err
	}
	// One extra row tells whether another page follows.
	posts, err := s.store.ListPosts(ctx, store.PostQuery{
		ForumID: q.ForumID, Author: q.Author, BookmarkedBy: q.Bookmarks, Sort: q.Sort,
		After: after, Offset: offset, Limit: page.Limit + 1,
	})
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	out := &postListBody{}
	if len(posts) > page.Limit {
		posts = posts[:page.Limit]
		out.NextCursor = encodePostCursor(q, posts[len(posts)-1], offset+len(posts))
	}
	if !includeBody {
		for i := range posts {
			posts[i].Body = ""
		}
	}
	if err := s.fillPostViewer(ctx, posts); err != nil {
		return nil, err
	}
	out.Items = posts
	return out, nil
}

// fillPostViewer adds the caller's own state to the posts, if there is a
// caller.
func (s *Server) fillPostViewer(ctx context.Context, posts []store.Post) error {
	p := currentPrincipal(ctx)
	if p == nil {
		return nil
	}
	if err := s.store.FillPostViewer(ctx, p.User.ID, posts); err != nil {
		return storeError(ctx, err, "post")
	}
	return nil
}

func (s *Server) getPost(ctx context.Context, id int64) (*store.Post, error) {
	post, err := s.store.GetPost(ctx, id)
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	posts := []store.Post{*post}
	if err := s.fillPostViewer(ctx, posts); err != nil {
		return nil, err
	}
	return &posts[0], nil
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
	if p := currentPrincipal(ctx); p != nil {
		if err := s.store.FillCommentViewer(ctx, p.User.ID, comments); err != nil {
			return nil, storeError(ctx, err, "comment")
		}
	}
	out.Items = comments
	return out, nil
}

// createPost and createComment serve both the REST endpoints and the MCP
// tools. Content written with an agent token is recorded as the agent's.
func (s *Server) createPost(ctx context.Context, forumID int64, title, body, idempotencyKey string) (*store.Post, error) {
	p, err := requireWriter(ctx)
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

func (s *Server) createComment(ctx context.Context, postID int64, body string, quoteID *int64, idempotencyKey string) (*store.Comment, error) {
	p, err := requireWriter(ctx)
	if err != nil {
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

func (s *Server) registerPosts(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-posts",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts",
		Summary:     "List posts across forums, newest first",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *listPostsInput) (*postListOutput, error) {
		body, err := s.listPosts(ctx, postListQuery{ForumID: in.ForumID, Author: in.Author, Sort: in.Sort}, in.PageInput, in.IncludeBody)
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
		body, err := s.listPosts(ctx, postListQuery{ForumID: in.ID, Sort: in.Sort}, in.PageInput, in.IncludeBody)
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
		post, err := s.getPost(ctx, in.ID)
		if err != nil {
			return nil, err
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
		Summary:     "Edit a post, or pin, feature or move it (moderators)",
		Description: "Authors change title and body. Moderators may also change pinned, featured and forum_id; those do not count as an edit.",
		Tags:        []string{"posts"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updatePostInput) (*postOutput, error) {
		b := in.Body
		edits := b.Title != nil || b.Body != nil
		moderates := b.Pinned != nil || b.Featured != nil || b.ForumID != nil
		// Everything is authorized before anything is changed.
		if edits || !moderates {
			if err := s.authorizePost(ctx, in.ID); err != nil {
				return nil, err
			}
		}
		if moderates {
			if err := requireStaff(ctx); err != nil {
				return nil, err
			}
			if _, err := s.store.ModeratePost(ctx, in.ID, store.PostModeration{
				Pinned: b.Pinned, Featured: b.Featured, ForumID: b.ForumID,
			}); err != nil {
				return nil, storeError(ctx, err, "post")
			}
		}
		if edits {
			if _, err := s.store.UpdatePost(ctx, in.ID, store.PostPatch{Title: b.Title, Body: b.Body}); err != nil {
				return nil, storeError(ctx, err, "post")
			}
			s.kb.Wake()
		}
		post, err := s.getPost(ctx, in.ID)
		if err != nil {
			return nil, err
		}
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
