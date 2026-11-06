package api

import (
	"context"
	"fmt"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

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
	Unread      bool   `query:"unread" doc:"Only posts you have not read. Needs a token."`
	Following   bool   `query:"following" doc:"Only posts by the users you follow. Needs a token."`
	Tag         string `query:"tag" maxLength:"30" doc:"Only posts carrying this tag."`
	Period      string `query:"period" enum:"day,week,month,year,all" default:"all" doc:"Only posts published within the last day, week, month or year. With sort=hot this gives the hottest of the period."`
}

type listForumPostsInput struct {
	PageInput
	ID          int64  `path:"id"`
	Sort        string `query:"sort" enum:"newest,active,hot" default:"newest" doc:"newest: by publication. active: by latest reply. hot: by likes and replies. Pinned posts come first."`
	IncludeBody bool   `query:"include_body" doc:"Include each post's Markdown body. Off by default to keep lists small."`
	Unread      bool   `query:"unread" doc:"Only posts you have not read. Needs a token."`
	Tag         string `query:"tag" maxLength:"30" doc:"Only posts carrying this tag."`
	Period      string `query:"period" enum:"day,week,month,year,all" default:"all" doc:"Only posts published within the last day, week, month or year. With sort=hot this gives the hottest of the period."`
}

type postIDInput struct {
	ID int64 `path:"id"`
}

type createPostInput struct {
	IdempotencyKey string `header:"Idempotency-Key" maxLength:"255" doc:"A unique value per intended post. Repeating a request with the same key returns the original post."`
	Body           struct {
		ForumID int64    `json:"forum_id" minimum:"1"`
		Title   string   `json:"title" minLength:"1" maxLength:"200"`
		Body    string   `json:"body" minLength:"1" maxLength:"100000" doc:"Markdown source."`
		Tags    []string `json:"tags,omitempty" maxItems:"5" doc:"Names of existing tags to put on the post."`
		// ExternalID lets an import run again without making copies.
		ExternalID string `json:"external_id,omitempty" maxLength:"200" doc:"The post's ID where it is imported from. Posting again with the same external_id returns the post made the first time instead of a copy; another user's post with it is a conflict."`
		// ComposeSeconds lets the site hold what a new account dashed off.
		ComposeSeconds float64 `json:"compose_seconds,omitempty" minimum:"0" doc:"Seconds the writer spent since opening the editor, as a client reports it. A new account that wrote faster than the site's limit is held for review."`
	}
}

type externalIDInput struct {
	ExternalID string `query:"external_id" minLength:"1" maxLength:"200"`
}

// periodStart is when a list period begins, or zero for all time.
func periodStart(period string) time.Time {
	now := time.Now()
	switch period {
	case "day":
		return now.AddDate(0, 0, -1)
	case "week":
		return now.AddDate(0, 0, -7)
	case "month":
		return now.AddDate(0, -1, 0)
	case "year":
		return now.AddDate(-1, 0, 0)
	}
	return time.Time{}
}

type updatePostInput struct {
	ID   int64 `path:"id"`
	Body updatePostBody
}

type updatePostBody struct {
	Title          *string   `json:"title,omitempty" minLength:"1" maxLength:"200"`
	Body           *string   `json:"body,omitempty" minLength:"1" maxLength:"100000" doc:"Markdown source."`
	Tags           *[]string `json:"tags,omitempty" maxItems:"5" doc:"Replace the post's tags with these existing ones. Not counted as an edit of the content."`
	Pinned         *bool     `json:"pinned,omitempty" doc:"Moderators only. false also ends a global pin."`
	PinnedGlobally *bool     `json:"pinned_globally,omitempty" doc:"First in the list of all forums too. true is for site-wide moderators and administrators only, and also pins the post in its forum."`
	PinnedUntil    *string   `json:"pinned_until,omitempty" doc:"RFC 3339 time at which the pin ends by itself; empty for no end. Moderators only."`
	Featured       *bool     `json:"featured,omitempty" doc:"Moderators only."`
	ForumID        *int64    `json:"forum_id,omitempty" minimum:"1" doc:"Move the post to another forum. Moderators only."`
	Closed         *bool     `json:"closed,omitempty" doc:"No new replies, except from moderators. false also cancels close_at. Moderators only."`
	CloseAt        *string   `json:"close_at,omitempty" doc:"RFC 3339 time at which the post closes by itself; empty cancels. Moderators only."`
	Archived       *bool     `json:"archived,omitempty" doc:"Freeze the post: no replies, edits or likes. Moderators only."`
	Hidden         *bool     `json:"hidden,omitempty" doc:"Take the post out of lists, search and exports; only its author and moderators can open it. Moderators only."`
	Locked         *bool     `json:"locked,omitempty" doc:"Stop the author from editing or deleting the post. Moderators only."`
	KBExcluded     *bool     `json:"kb_excluded,omitempty" doc:"Keep the post out of the knowledge base, though the site's search still finds it, featured or not. Moderators only."`
}

// optionalTime reads a time a moderator sets or, when empty, clears.
func optionalTime(field string, v *string) (set bool, t *time.Time, err error) {
	if v == nil {
		return false, nil, nil
	}
	if *v == "" {
		return true, nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *v)
	if err != nil {
		return false, nil, newError(http.StatusUnprocessableEntity, "", field+" must be an RFC 3339 time or empty")
	}
	return true, &parsed, nil
}

// postListQuery says which posts a list shows; listPosts adds the paging.
type postListQuery struct {
	ForumID int64
	Author  string
	Sort    string
	// Bookmarks lists the caller's bookmarks instead, most recent first.
	Bookmarks int64
	// Unread keeps only posts the caller has not read.
	Unread bool
	// Following keeps only posts by the users the caller follows.
	Following bool
	Tag       string
	Period    string
}

// Post list cursors carry what the ordering needs to continue: the last
// post's place for the keyset-paginated sorts, an offset for the others.
//
//	n:<pinned>:<id>              newest
//	a:<pinned>:<micros>:<id>     active
//	o:<offset>                   hot, bookmarks
func encodePostCursor(q postListQuery, last store.Post, shown int) string {
	pinned := 0
	if q.ForumID != 0 && last.Pinned || q.ForumID == 0 && last.PinnedGlobally {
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
	var unreadFor, followedBy int64
	if q.Unread || q.Following {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		if q.Unread {
			unreadFor = p.User.ID
		}
		if q.Following {
			followedBy = p.User.ID
		}
	}
	sq := store.PostQuery{
		Viewer: viewerID(ctx), ForumID: q.ForumID, Author: q.Author, Tag: q.Tag, BookmarkedBy: q.Bookmarks, UnreadFor: unreadFor, FollowedBy: followedBy, Sort: q.Sort,
		Since: periodStart(q.Period), After: after, Offset: offset, Limit: page.Limit + 1, // one more tells whether a page follows
	}
	// Moderators see hidden posts where they moderate.
	if p := currentPrincipal(ctx); p.moderates() {
		sq.WithHidden = true
	} else if p != nil && p.can(ScopeModerate) {
		sq.ModeratorID = p.User.ID
	}
	posts, err := s.store.ListPosts(ctx, sq)
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	out := &postListBody{}
	if len(posts) > page.Limit {
		posts = posts[:page.Limit]
		out.NextCursor = encodePostCursor(q, posts[len(posts)-1], offset+len(posts))
	}
	for i := range posts {
		posts[i].PreviewImage = postImage(posts[i].Body)
	}
	if !includeBody {
		for i := range posts {
			posts[i].Excerpt = excerptOf(posts[i].Body)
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
	for i := range posts {
		if posts[i].Body != "" {
			posts[i].PreviewImage = postImage(posts[i].Body)
		}
	}
	p := currentPrincipal(ctx)
	if p == nil {
		return nil
	}
	if err := s.store.FillPostViewer(ctx, p.User.ID, posts); err != nil {
		return storeError(ctx, err, "post")
	}
	return nil
}

// readablePost returns the post if the caller may open it: a hidden post
// is not found but by its author and moderators.
func (s *Server) readablePost(ctx context.Context, id int64) (*store.Post, error) {
	return s.readablePostData(ctx, id, false)
}

func (s *Server) readablePostData(ctx context.Context, id int64, metadata bool) (*store.Post, error) {
	get := s.store.GetPost
	if metadata {
		get = s.store.GetPostMetadata
	}
	post, err := get(ctx, id)
	if err != nil {
		return nil, storeError(ctx, err, "post")
	}
	// A post in a forum the caller may not read is not there for them.
	if access, err := s.forumAccess(ctx, post.ForumID); err != nil || !access.View {
		if err == nil {
			err = storeError(ctx, store.ErrNotFound, "post")
		}
		return nil, err
	}
	if post.Hidden || post.Pending {
		if p := currentPrincipal(ctx); p == nil || p.User.ID != post.Author.ID {
			mod, err := s.moderatesForum(ctx, post.ForumID)
			if err != nil {
				return nil, err
			}
			if !mod {
				return nil, storeError(ctx, store.ErrNotFound, "post")
			}
		}
	}
	return post, nil
}

// forumAccess is what the caller may do in the forum.
func (s *Server) forumAccess(ctx context.Context, forumID int64) (store.ForumViewer, error) {
	access, err := s.store.ForumAccess(ctx, viewerID(ctx), forumID)
	if err != nil {
		return access, storeError(ctx, err, "forum")
	}
	return access, nil
}

var (
	errNoPosting  = newError(http.StatusForbidden, "forum_restricted", "you may read this forum but not publish posts in it")
	errNoReplying = newError(http.StatusForbidden, "forum_restricted", "you may read this forum but not reply in it")
)

var (
	errPostClosed   = newError(http.StatusForbidden, "post_closed", "the post is closed to new replies")
	errPostArchived = newError(http.StatusForbidden, "post_archived", "the post is archived and can no longer be changed, replied to or liked")
	errPostLocked   = newError(http.StatusForbidden, "post_locked", "a moderator locked the post; it can no longer be edited or deleted by its author")
)

// checkReply says whether the caller may reply to the post.
func (s *Server) checkReply(ctx context.Context, post *store.Post) error {
	if mod, err := s.moderatesForum(ctx, post.ForumID); err != nil || mod {
		return err
	}
	if access, err := s.forumAccess(ctx, post.ForumID); err != nil || !access.Reply {
		if err == nil {
			err = errNoReplying
		}
		return err
	}
	if post.Archived {
		return errPostArchived
	}
	if post.Closed {
		return errPostClosed
	}
	return nil
}

func (s *Server) getPost(ctx context.Context, id int64) (*store.Post, error) {
	post, err := s.readablePost(ctx, id)
	if err != nil {
		return nil, err
	}
	posts := []store.Post{*post}
	if err := s.fillPostViewer(ctx, posts); err != nil {
		return nil, err
	}
	return &posts[0], nil
}

// createPost and createComment serve both the REST endpoints and the MCP
// tools. Content written with an agent token is recorded as the agent's.
func (s *Server) createPost(ctx context.Context, forumID int64, title, body string, tags []string, externalID, idempotencyKey string, composeSeconds float64) (*store.Post, error) {
	p, err := requireWriter(ctx)
	if err != nil {
		return nil, err
	}
	switch access, err := s.forumAccess(ctx, forumID); {
	case err != nil:
		return nil, err
	case !access.View:
		return nil, storeError(ctx, store.ErrNotFound, "forum")
	case !access.Post:
		return nil, errNoPosting
	}
	if err := s.checkUploads(ctx, forumID, body); err != nil {
		return nil, err
	}
	if err := s.checkNewAccount(ctx, title+"\n"+body, true, false); err != nil {
		return nil, err
	}
	reason, err := s.screen(ctx, forumID, false, &title, &body)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		if reason, err = s.spamReason(ctx, nil, composeSeconds); err != nil {
			return nil, err
		}
	}
	held, err := s.agentWriteCheck(ctx, forumID, nil, title, body, idempotencyKey)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		reason = held
	}
	if reason, err = s.reviewReason(ctx, forumID, reason); err != nil {
		return nil, err
	}
	post, err := s.store.CreatePost(ctx, store.NewPost{
		ForumID: forumID, AuthorID: p.User.ID, AgentTokenID: p.agentTokenID(), Pending: reason != "", PendingReason: reason,
		Title: title, Body: body, Tags: tags, ExternalID: strings.TrimSpace(externalID), IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	if reason != "" {
		logx.Emit(ctx, logx.Event{Name: logx.ContentHeld, Code: heldCode(reason), Message: reason, Attrs: logx.Attrs{"forum_id": forumID}}.
			Target("post", post.ID, truncate(post.Title, 200)))
	}
	s.kb.Wake()
	// With the caller's own state, like every other way of reading a post.
	posts := []store.Post{*post}
	if err := s.fillPostViewer(ctx, posts); err != nil {
		return nil, err
	}
	return &posts[0], nil
}

func (s *Server) registerPosts(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-posts",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts",
		Summary:     "List posts across forums, newest first",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *listPostsInput) (*postListOutput, error) {
		body, err := s.listPosts(ctx, postListQuery{ForumID: in.ForumID, Author: in.Author, Sort: in.Sort, Unread: in.Unread, Following: in.Following, Tag: in.Tag, Period: in.Period}, in.PageInput, in.IncludeBody)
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
		if _, err := s.forums(ctx, in.ID); err != nil {
			return nil, err
		}
		body, err := s.listPosts(ctx, postListQuery{ForumID: in.ID, Sort: in.Sort, Unread: in.Unread, Tag: in.Tag, Period: in.Period}, in.PageInput, in.IncludeBody)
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
	}, func(ctx context.Context, in *getPostInput) (*getPostOutput, error) {
		return s.conditionalPost(ctx, in, false)
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-post-state", Method: http.MethodGet, Path: "/api/v1/posts/{id}/state",
		Summary:     "Validate a cached post without downloading its Markdown",
		Description: "Returns current metadata and viewer state with an empty body. Compare updated_at with the cached post: when unchanged its body and preview_image can be reused; otherwise fetch GET /posts/{id}. Permissions are checked on every request. Supports If-None-Match.",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *getPostInput) (*getPostOutput, error) {
		return s.conditionalPost(ctx, in, true)
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-post-by-external-id",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts/external",
		Summary:     "Get a post by the ID it was imported with",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *externalIDInput) (*postOutput, error) {
		found, err := s.store.GetPostByExternalID(ctx, in.ExternalID)
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		post, err := s.getPost(ctx, found.ID)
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
		post, err := s.createPost(ctx, in.Body.ForumID, in.Body.Title, in.Body.Body, in.Body.Tags, in.Body.ExternalID, in.IdempotencyKey, in.Body.ComposeSeconds)
		if err != nil {
			return nil, err
		}
		return &postOutput{Body: *post}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-post",
		Method:      http.MethodPatch,
		Path:        "/api/v1/posts/{id}",
		Summary:     "Edit a post, or change its state (moderators)",
		Description: "Authors change title and body, unless the post is locked or archived. " +
			"Moderators may also pin, feature, move, close, archive, hide and lock it; those do not count as an edit.",
		Tags:     []string{"posts"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *updatePostInput) (*postOutput, error) {
		post, err := s.updatePost(ctx, in.ID, in.Body)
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
		return nil, s.deletePost(ctx, in.ID)
	})
}

var errNotYours = newError(http.StatusForbidden, "", "you can only change your own content")

var errNotModerator = newError(http.StatusForbidden, "", "only moderators of the forum can do this")

// authorizeModeration checks that the caller may change the post's state:
// a moderator of its forum, and of the forum it moves to. Pinning across all
// forums is for staff.
func (s *Server) authorizeModeration(ctx context.Context, postID int64, moveTo *int64, global bool) error {
	if _, err := requireScope(ctx, ScopeModerate); err != nil {
		return err
	}
	post, err := s.readablePost(ctx, postID)
	if err != nil {
		return err
	}
	forums := []int64{post.ForumID}
	if moveTo != nil {
		forums = append(forums, *moveTo)
	}
	for _, id := range forums {
		mod, err := s.moderatesForum(ctx, id)
		if err != nil {
			return err
		}
		if !mod {
			return errNotModerator
		}
	}
	if global && !currentPrincipal(ctx).moderates() {
		return newError(http.StatusForbidden, "", "only site-wide moderators and administrators can pin across all forums")
	}
	return nil
}

// authorizePost checks that the caller may edit or delete the post.
func (s *Server) authorizePost(ctx context.Context, postID int64) error {
	if _, err := requireAuth(ctx); err != nil {
		return err
	}
	post, err := s.readablePost(ctx, postID)
	if err != nil {
		return err
	}
	if ok, err := s.canModify(ctx, post.Author.ID, post.ForumID); err != nil || !ok {
		if err == nil {
			err = errNotYours
		}
		return err
	}
	if mod, err := s.moderatesForum(ctx, post.ForumID); err != nil || mod {
		return err
	}
	if post.Archived {
		return errPostArchived
	}
	if post.Locked {
		return errPostLocked
	}
	return nil
}

// updatePost edits a post or changes its state, as PATCH /posts/{id} does.
func (s *Server) updatePost(ctx context.Context, id int64, b updatePostBody) (*store.Post, error) {
	edits := b.Title != nil || b.Body != nil || b.Tags != nil
	moderates := b.Pinned != nil || b.PinnedGlobally != nil || b.PinnedUntil != nil || b.Featured != nil || b.ForumID != nil ||
		b.Closed != nil || b.CloseAt != nil || b.Archived != nil || b.Hidden != nil || b.Locked != nil || b.KBExcluded != nil
	// Everything is authorized before anything is changed.
	if edits || !moderates {
		if err := s.authorizePost(ctx, id); err != nil {
			return nil, err
		}
	}
	if b.Title != nil || b.Body != nil {
		post, err := s.store.GetPost(ctx, id)
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		if b.Body != nil {
			if err := s.checkUploads(ctx, post.ForumID, *b.Body); err != nil {
				return nil, err
			}
			if err := s.checkNewAccount(ctx, *b.Body, false, false); err != nil {
				return nil, err
			}
		}
		var texts []*string
		for _, t := range []*string{b.Title, b.Body} {
			if t != nil {
				texts = append(texts, t)
			}
		}
		if _, err := s.screen(ctx, post.ForumID, true, texts...); err != nil {
			return nil, err
		}
	}
	if moderates {
		if err := s.authorizeModeration(ctx, id, b.ForumID, b.PinnedGlobally != nil && *b.PinnedGlobally); err != nil {
			return nil, err
		}
		m := store.PostModeration{
			Pinned: b.Pinned, PinnedGlobally: b.PinnedGlobally, Featured: b.Featured, ForumID: b.ForumID,
			Closed: b.Closed, Archived: b.Archived, Hidden: b.Hidden, Locked: b.Locked, KBExcluded: b.KBExcluded,
		}
		var err error
		if m.SetPinnedUntil, m.PinnedUntil, err = optionalTime("pinned_until", b.PinnedUntil); err != nil {
			return nil, err
		}
		if m.SetCloseAt, m.CloseAt, err = optionalTime("close_at", b.CloseAt); err != nil {
			return nil, err
		}
		if _, err := s.store.ModeratePost(ctx, id, m); err != nil {
			return nil, storeError(ctx, err, "post")
		}
		if b.Featured != nil || b.ForumID != nil || b.KBExcluded != nil {
			s.kb.Wake()
		}
	}
	if edits {
		if _, err := s.store.UpdatePost(ctx, id, store.PostPatch{Title: b.Title, Body: b.Body, Tags: b.Tags}); err != nil {
			return nil, storeError(ctx, err, "post")
		}
		if b.Title != nil || b.Body != nil {
			s.kb.Wake()
		}
	}
	post, err := s.getPost(ctx, id)
	if err != nil {
		return nil, err
	}
	if moderates {
		s.logAction(ctx, "post.moderate", postTarget(post), changes(map[string]any{
			"pinned": b.Pinned, "pinned_globally": b.PinnedGlobally, "pinned_until": b.PinnedUntil, "featured": b.Featured, "forum_id": b.ForumID,
			"closed": b.Closed, "close_at": b.CloseAt, "archived": b.Archived, "hidden": b.Hidden, "locked": b.Locked,
			"kb_excluded": b.KBExcluded,
		}))
	}
	if edits && post.Author.ID != currentPrincipal(ctx).User.ID {
		s.logAction(ctx, "post.edit", postTarget(post), nil)
	}
	return post, nil
}

// deletePost deletes a post, as DELETE /posts/{id} does.
func (s *Server) deletePost(ctx context.Context, id int64) error {
	if err := s.authorizePost(ctx, id); err != nil {
		return err
	}
	post, err := s.store.GetPost(ctx, id)
	if err != nil {
		return storeError(ctx, err, "post")
	}
	if err := s.store.DeletePost(ctx, id); err != nil {
		return storeError(ctx, err, "post")
	}
	if post.Author.ID != currentPrincipal(ctx).User.ID {
		s.logAction(ctx, "post.delete", postTarget(post), nil)
	}
	return nil
}
