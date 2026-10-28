package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// The user directory ranks people by what they did; a user's activity is
// what they posted and replied.

type directoryInput struct {
	PageInput
	Period string `query:"period" enum:"day,week,month,year,all" default:"all" doc:"Count only what was done within the last day, week, month or year."`
	Order  string `query:"order" enum:"posts,replies,likes_received,likes_given" default:"likes_received" doc:"What to rank by, most first."`
	Query  string `query:"q" maxLength:"64" doc:"Only users whose username or display name contains this."`
}

type directoryOutput struct {
	Body struct {
		Items      []store.DirectoryEntry `json:"items"`
		NextCursor string                 `json:"next_cursor,omitempty"`
	}
}

type activityInput struct {
	PageInput
	Username string `path:"username" maxLength:"32"`
	Kind     string `query:"kind" enum:"all,post,reply" default:"all" doc:"Only posts, or only replies."`
	Order    string `query:"order" enum:"new,likes" default:"new" doc:"new: newest first. likes: what was liked, most liked first."`
}

type activityOutput struct {
	Body struct {
		Items      []store.Activity `json:"items"`
		NextCursor string           `json:"next_cursor,omitempty"`
	}
}

func (s *Server) directory(ctx context.Context, in *directoryInput) (*directoryOutput, error) {
	offset := 0
	if in.Cursor != "" {
		raw, err := decodeCursorText(in.Cursor)
		if err != nil {
			return nil, err
		}
		if offset, err = strconv.Atoi(raw); err != nil || offset < 0 || offset > 100000 {
			return nil, errInvalidCursor
		}
	}
	entries, err := s.rankings(ctx, in, offset)
	if err != nil {
		return nil, err
	}
	out := &directoryOutput{}
	if len(entries) > in.Limit {
		entries = entries[:in.Limit]
		out.Body.NextCursor = encodeCursorText(strconv.Itoa(offset + in.Limit))
	}
	out.Body.Items = entries
	return out, nil
}

// rankings returns a page of the directory, from the cache every instance
// shares when it was counted lately for someone who may read the same
// forums. Only one count of a page runs at a time in an instance.
func (s *Server) rankings(ctx context.Context, in *directoryInput, offset int) ([]store.DirectoryEntry, error) {
	count := func(ctx context.Context) ([]store.DirectoryEntry, error) {
		return s.store.Directory(ctx, viewerID(ctx), periodStart(in.Period), in.Order, strings.TrimSpace(in.Query), offset, in.Limit+1)
	}
	if s.cfg.RankingTTL <= 0 {
		entries, err := count(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return entries, nil
	}
	readable, err := s.store.ReadableForums(ctx, viewerID(ctx))
	if err != nil {
		return nil, storeError(ctx, err, "forum")
	}
	forums := make([]int64, 0, len(readable))
	for id := range readable {
		forums = append(forums, id)
	}
	slices.Sort(forums)
	sum := sha256.Sum256(fmt.Appendf(nil, "%v|%s|%s|%s|%d|%d", forums, in.Period, in.Order, strings.TrimSpace(in.Query), offset, in.Limit))
	key := "directory:" + hex.EncodeToString(sum[:12])

	if raw, ok, err := s.cache.Get(ctx, key); err == nil && ok {
		var entries []store.DirectoryEntry
		if json.Unmarshal(raw, &entries) == nil {
			return entries, nil
		}
	}
	v, err, _ := s.counting.Do(key, func() (any, error) {
		entries, err := count(context.WithoutCancel(ctx))
		if err != nil {
			return nil, err
		}
		if raw, err := json.Marshal(entries); err == nil {
			if err := s.cache.Set(ctx, key, raw, s.cfg.RankingTTL); err != nil {
				slog.WarnContext(ctx, "directory: keep", "err", err)
			}
		}
		return entries, nil
	})
	if err != nil {
		return nil, storeError(ctx, err, "user")
	}
	return v.([]store.DirectoryEntry), nil
}

func (s *Server) activity(ctx context.Context, in *activityInput) (*activityOutput, error) {
	return s.activityOf(ctx, in, func(q store.ActivityQuery) ([]store.Activity, error) {
		return s.store.UserActivity(ctx, viewerID(ctx), in.Username, q)
	})
}

// activityOf lists a page of what list gives, as in asks.
func (s *Server) activityOf(ctx context.Context, in *activityInput, list func(store.ActivityQuery) ([]store.Activity, error)) (*activityOutput, error) {
	q := store.ActivityQuery{Limit: in.Limit + 1, ByLikes: in.Order == "likes"}
	if in.Kind != "all" {
		q.Kind = in.Kind
	}
	if in.Cursor != "" {
		raw, err := decodeCursorText(in.Cursor)
		if err != nil {
			return nil, err
		}
		if q.ByLikes {
			if q.Offset, err = strconv.Atoi(raw); err != nil || q.Offset < 0 || q.Offset > 100000 {
				return nil, errInvalidCursor
			}
		} else {
			parts := strings.Split(raw, ":")
			if len(parts) != 3 || parts[1] != "post" && parts[1] != "reply" {
				return nil, errInvalidCursor
			}
			micros, err1 := strconv.ParseInt(parts[0], 10, 64)
			id, err2 := strconv.ParseInt(parts[2], 10, 64)
			if err1 != nil || err2 != nil {
				return nil, errInvalidCursor
			}
			q.After = &store.ActivityPosition{At: time.UnixMicro(micros), Kind: parts[1], ID: id}
		}
	}
	items, err := list(q)
	if err != nil {
		return nil, storeError(ctx, err, "user")
	}
	out := &activityOutput{}
	if len(items) > in.Limit {
		items = items[:in.Limit]
		last := items[len(items)-1]
		id := last.Post.ID
		if last.CommentID != nil {
			id = *last.CommentID
		}
		if q.ByLikes {
			out.Body.NextCursor = encodeCursorText(strconv.Itoa(q.Offset + in.Limit))
		} else {
			out.Body.NextCursor = encodeCursorText(fmt.Sprintf("%d:%s:%d", last.CreatedAt.UnixMicro(), last.Kind, id))
		}
	}
	for i := range items {
		items[i].Excerpt = excerptOf(items[i].Excerpt)
	}
	out.Body.Items = items
	return out, nil
}

func (s *Server) registerDirectory(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "user-directory",
		Method:      http.MethodGet,
		Path:        "/api/v1/directory",
		Summary:     "Users ranked by what they did",
		Description: "Posts, replies and likes counted over a period. Content on hidden or deleted posts does not count; suspended accounts are left out.",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *directoryInput) (*directoryOutput, error) {
		return s.directory(ctx, in)
	})

	huma.Register(api, huma.Operation{
		OperationID: "user-activity",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}/activity",
		Summary:     "What a user posted and replied, newest or most liked first",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *activityInput) (*activityOutput, error) {
		return s.activity(ctx, in)
	})
}
