package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// Watch levels say how closely the user follows a post or forum: what they
// are notified of, and whether it counts as unread.

type watchPostInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Level string `json:"level" enum:"watching,normal,muted,default" doc:"watching: be told of every reply. normal: only of replies to you, quotes and mentions. muted: nothing, and never unread. default: follow the forum's level."`
	}
}

type watchForumInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Level string `json:"level" enum:"watching,normal,muted" doc:"watching: be told of every new post and reply in the forum. normal: as for any forum. muted: nothing from it, and none of its posts unread. A post's own level overrides this."`
	}
}

type watchesOutput struct {
	Body struct {
		Forums []forumWatch `json:"forums" doc:"Forums you watch or have muted. Others are normal."`
	}
}

type forumWatch struct {
	ForumID int64  `json:"forum_id"`
	Level   string `json:"level" enum:"watching,muted"`
}

func (s *Server) watchPost(ctx context.Context, postID int64, level string) error {
	p, err := requireScope(ctx, ScopeWrite)
	if err != nil {
		return err
	}
	if _, err := s.readablePost(ctx, postID); err != nil {
		return err
	}
	if level == "default" {
		level = ""
	}
	if err := s.store.SetPostWatch(ctx, p.User.ID, postID, level); err != nil {
		return storeError(ctx, err, "post")
	}
	return nil
}

func (s *Server) watchForum(ctx context.Context, forumID int64, level string) error {
	p, err := requireScope(ctx, ScopeWrite)
	if err != nil {
		return err
	}
	if err := s.store.SetForumWatch(ctx, p.User.ID, forumID, level); err != nil {
		return storeError(ctx, err, "forum")
	}
	return nil
}

func (s *Server) registerWatches(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "watch-post",
		Method:        http.MethodPut,
		Path:          "/api/v1/posts/{id}/watch",
		Summary:       "Set how you follow a post",
		Description:   "The level shows as viewer.watch_level on the post.",
		Tags:          []string{"posts"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *watchPostInput) (*struct{}, error) {
		return nil, s.watchPost(ctx, in.ID, in.Body.Level)
	})

	huma.Register(api, huma.Operation{
		OperationID:   "watch-forum",
		Method:        http.MethodPut,
		Path:          "/api/v1/forums/{id}/watch",
		Summary:       "Set how you follow a forum",
		Tags:          []string{"forums"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *watchForumInput) (*struct{}, error) {
		return nil, s.watchForum(ctx, in.ID, in.Body.Level)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-watches",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/watches",
		Summary:     "Forums you watch or have muted",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*watchesOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		levels, err := s.store.ForumWatches(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		out := &watchesOutput{}
		out.Body.Forums = make([]forumWatch, 0, len(levels))
		for id, level := range levels {
			out.Body.Forums = append(out.Body.Forums, forumWatch{ForumID: id, Level: level})
		}
		return out, nil
	})
}
