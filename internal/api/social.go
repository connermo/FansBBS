package api

import (
	"context"
	"net/http"
	"time"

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
		Tags   []tagUnread   `json:"tags" doc:"Tags with unread posts; a post counts once under each of its tags."`
		// Notifications rides along so that a client needs one request for
		// all of its badges.
		Notifications int `json:"notifications" doc:"Unread notifications; see /api/v1/me/notifications."`
		Messages      int `json:"messages" doc:"Conversations with unread private messages; see /api/v1/messages. 0 for an agent without the messages scope."`
		Review        int `json:"review" doc:"For moderators: posts and replies waiting for approval in their forums; see /api/v1/review."`
		Agents        int `json:"agents" doc:"Chats with the site's agents in which an action waits for the caller to confirm it, as a scheduled task's may. 0 for an agent token."`
	}
}

type forumUnread struct {
	ForumID int64 `json:"forum_id"`
	Count   int   `json:"count"`
}

type tagUnread struct {
	TagID int64 `json:"tag_id"`
	Count int   `json:"count"`
}

type readAllInput struct {
	Body struct {
		ForumID int64 `json:"forum_id,omitempty" minimum:"1" doc:"Only this forum. Omit for all forums."`
	}
}

type readAllOutput struct {
	Body store.ReadAll
}

type undoReadAllInput struct {
	Body struct {
		store.ReadAll
	}
}

type bookmarksInput struct {
	PageInput
	IncludeBody bool `query:"include_body" doc:"Include each post's Markdown body."`
}

// Likes, bookmarks and read marks belong to the user, whichever of their
// tokens sets them.
type likersInput struct {
	ID    int64 `path:"id"`
	Limit int   `query:"limit" minimum:"1" maximum:"100" default:"20"`
}

type likersOutput struct {
	Body struct {
		Items []store.Author `json:"items"`
	}
}

func (s *Server) registerSocial(api huma.API) {
	like := func(id, summary, path, tag string, method string, on bool, set func(context.Context, int64, int64, bool) (int, error), what string) {
		huma.Register(api, huma.Operation{
			OperationID: id, Method: method, Path: path, Summary: summary,
			Tags: []string{tag}, Security: bearerAuth,
		}, func(ctx context.Context, in *postIDInput) (*likeOutput, error) {
			p, err := requireVerified(ctx, ScopeWrite)
			if err != nil {
				return nil, err
			}
			postID := in.ID
			if what == "comment" {
				comment, err := s.store.GetComment(ctx, in.ID)
				if err != nil {
					return nil, storeError(ctx, err, what)
				}
				postID = comment.PostID
			}
			post, err := s.readablePost(ctx, postID)
			if err != nil {
				return nil, err
			}
			if post.Archived {
				return nil, errPostArchived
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
	huma.Register(api, huma.Operation{
		OperationID: "list-post-likers",
		Method:      http.MethodGet,
		Path:        "/api/v1/posts/{id}/likers",
		Summary:     "Who liked a post, latest first",
		Description: "The post's like_count says how many there are in all.",
		Tags:        []string{"posts"},
	}, func(ctx context.Context, in *likersInput) (*likersOutput, error) {
		if _, err := s.readablePost(ctx, in.ID); err != nil {
			return nil, err
		}
		users, err := s.store.PostLikers(ctx, in.ID, in.Limit)
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		out := &likersOutput{}
		out.Body.Items = users
		return out, nil
	})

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
			if _, err := s.readablePost(ctx, in.ID); err != nil {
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
		if _, err := s.readablePost(ctx, in.ID); err != nil {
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
		Summary:     "Unread post counts per forum and per tag, and unread notifications",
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
		tagCounts, err := s.store.UnreadTagCounts(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "tag")
		}
		out.Body.Tags = make([]tagUnread, 0, len(tagCounts))
		for tagID, n := range tagCounts {
			out.Body.Tags = append(out.Body.Tags, tagUnread{TagID: tagID, Count: n})
		}
		if out.Body.Notifications, err = s.store.UnreadNotifications(ctx, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "notification")
		}
		if p.can(ScopeModerate) {
			forums, ok := []int64(nil), p.isStaff()
			if !ok {
				if forums, err = s.store.ModeratedForums(ctx, p.User.ID); err != nil {
					return nil, storeError(ctx, err, "forum")
				}
				ok = len(forums) > 0
			}
			if ok {
				if out.Body.Review, err = s.store.CountPending(ctx, forums); err != nil {
					return nil, storeError(ctx, err, "review")
				}
			}
		}
		if p.can(ScopeMessages) {
			if out.Body.Messages, err = s.store.UnreadConversations(ctx, p.User.ID); err != nil {
				return nil, storeError(ctx, err, "message")
			}
		}
		if !p.isAgent() {
			whose := []int64{p.User.ID}
			if p.User.Role == store.RoleAdmin {
				// What the site's agents' tasks wait on is for administrators.
				whose = append(whose, s.siteUserID(ctx))
			}
			if out.Body.Agents, err = s.store.AwaitingAgentChats(ctx, whose...); err != nil {
				return nil, storeError(ctx, err, "chat")
			}
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "mark-all-read",
		Method:      http.MethodPost,
		Path:        "/api/v1/me/read-all",
		Summary:     "Mark every post read, in one forum or everywhere",
		Description: "Posts with no activity after now count as read. The response says how many were unread, " +
			"and can be sent back unchanged to POST /api/v1/me/read-all/undo.",
		Tags:     []string{"me"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *readAllInput) (*readAllOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		r, err := s.store.MarkAllRead(ctx, p.User.ID, in.Body.ForumID)
		if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		return &readAllOutput{Body: *r}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "undo-mark-all-read",
		Method:        http.MethodPost,
		Path:          "/api/v1/me/read-all/undo",
		Summary:       "Undo marking all read",
		Description:   "Takes what POST /api/v1/me/read-all returned. Posts read one by one since then stay read.",
		Tags:          []string{"me"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *undoReadAllInput) (*struct{}, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		r := in.Body.ReadAll
		if r.ReadBefore != nil && r.ReadBefore.After(time.Now()) {
			return nil, newError(http.StatusUnprocessableEntity, "", "read_before cannot be in the future")
		}
		if len(r.PostIDs) > 10000 {
			return nil, newError(http.StatusUnprocessableEntity, "", "too many post_ids")
		}
		if r.PostIDs == nil {
			r.PostIDs = []int64{}
		}
		if err := s.store.UndoReadAll(ctx, p.User.ID, r); err != nil {
			return nil, storeError(ctx, err, "post")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "mark-post-unread",
		Method:        http.MethodDelete,
		Path:          "/api/v1/posts/{id}/read",
		Summary:       "Mark a post as unread",
		Description:   "It stays unread, even under mark-all-read, until it is marked read again.",
		Tags:          []string{"posts"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *postIDInput) (*struct{}, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.readablePost(ctx, in.ID); err != nil {
			return nil, err
		}
		if err := s.store.MarkUnread(ctx, p.User.ID, in.ID); err != nil {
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
