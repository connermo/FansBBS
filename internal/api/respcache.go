package api

import (
	"bytes"
	"context"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// Answers to visitors who are not signed in are the same for all of them,
// so they are kept in memory and handed out again. A kept answer is good
// while no content has changed anywhere and it is younger than the
// configured time: any write through the API moves a version shared by all
// instances, and what changes without one (indexing, a timed close or the
// end of a pin) shows within that time.

// cachedOperations are the reads whose answers are kept.
var cachedOperations = map[string]bool{
	"list-posts": true, "list-forum-posts": true, "get-post-by-external-id": true,
	"list-comments": true, "list-latest-comments": true, "list-comment-replies": true,
	"list-forums": true, "get-forum": true, "get-site": true, "list-tags": true, "list-groups": true, "get-group": true,
	"get-profile": true, "user-activity": true, "user-directory": true, "list-badges": true, "user-badges": true,
}

// responseCacheSize bounds how many answers are kept; past it, the oldest
// half is dropped.
const responseCacheSize = 20000

type cachedResponse struct {
	status  int
	headers [][2]string
	body    []byte
	at      time.Time
}

type responseCache struct {
	ttl time.Duration

	mu      sync.Mutex
	entries map[string]*cachedResponse

	// The content version is read from the shared cache at most every
	// versionCheck, and at once after a write through this instance.
	version   atomic.Int64
	checkedAt atomic.Int64 // unix nanoseconds; 0 forces a check
}

const (
	versionKey   = "content-version"
	versionCheck = 200 * time.Millisecond
)

func newResponseCache(ttl time.Duration) *responseCache {
	return &responseCache{ttl: ttl, entries: map[string]*cachedResponse{}}
}

// contentVersion is the current content version, as far as this instance
// knows it.
func (s *Server) contentVersion(ctx context.Context) int64 {
	c := s.responses
	if time.Now().UnixNano()-c.checkedAt.Load() < int64(versionCheck) {
		return c.version.Load()
	}
	v, err := s.cache.Version(ctx, versionKey)
	if err != nil {
		slog.WarnContext(ctx, "content version: read", "err", err)
		return -1 // matches nothing kept: answer afresh
	}
	c.version.Store(v)
	c.checkedAt.Store(time.Now().UnixNano())
	return v
}

// contentChanged moves the content version on, for every instance.
func (s *Server) contentChanged(ctx context.Context) {
	if s.responses == nil {
		return
	}
	if err := s.cache.Bump(context.WithoutCancel(ctx), versionKey); err != nil {
		slog.WarnContext(ctx, "content version: bump", "err", err)
	}
	s.responses.checkedAt.Store(0)
}

func (c *responseCache) get(key string) *cachedResponse {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil || time.Since(e.at) > c.ttl {
		return nil
	}
	return e
}

func (c *responseCache) put(key string, e *cachedResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= responseCacheSize {
		cut := time.Now().Add(-c.ttl / 2)
		for k, old := range c.entries {
			if old.at.Before(cut) || len(c.entries) >= responseCacheSize {
				delete(c.entries, k)
			}
		}
	}
	c.entries[key] = e
}

// wrapped is huma.Context under another name, so that embedding it does not
// make a field called Context that hides the method of that name.
type wrapped = huma.Context

// capture records the answer an operation writes while passing it on.
type capture struct {
	wrapped
	status  int
	headers [][2]string
	body    bytes.Buffer
}

func (c *capture) SetStatus(code int) {
	c.status = code
	c.wrapped.SetStatus(code)
}

func (c *capture) Status() int { return c.wrapped.Status() }

func (c *capture) SetHeader(name, value string) {
	c.headers = append(c.headers, [2]string{name, value})
	c.wrapped.SetHeader(name, value)
}

func (c *capture) AppendHeader(name, value string) {
	c.headers = append(c.headers, [2]string{name, value})
	c.wrapped.AppendHeader(name, value)
}

func (c *capture) BodyWriter() io.Writer {
	return io.MultiWriter(c.wrapped.BodyWriter(), &c.body)
}

// serveCached answers an anonymous read from what is kept, or runs it and
// keeps the answer. It reports false when the request is not one to cache.
func (s *Server) serveCached(ctx huma.Context, private bool, next func(huma.Context)) bool {
	if s.responses == nil || ctx.Method() != http.MethodGet || !cachedOperations[ctx.Operation().OperationID] {
		return false
	}
	u := ctx.URL()
	scope := "public"
	if private {
		scope = "private"
	}
	key := strconv.FormatInt(s.contentVersion(ctx.Context()), 10) + " " + scope + " " + u.RequestURI()
	if e := s.responses.get(key); e != nil {
		if req := logx.RequestFrom(ctx.Context()); req != nil {
			req.SetCached()
		}
		for _, h := range e.headers {
			ctx.SetHeader(h[0], h[1])
		}
		ctx.SetHeader("X-Cache", "hit")
		ctx.SetStatus(e.status)
		ctx.BodyWriter().Write(e.body)
		return true
	}
	ctx.SetHeader("X-Cache", "miss")
	c := &capture{wrapped: ctx}
	next(c)
	if status := c.status; status == http.StatusOK || status == 0 && ctx.Status() == http.StatusOK {
		s.responses.put(key, &cachedResponse{status: http.StatusOK, headers: c.headers, body: c.body.Bytes(), at: time.Now()})
	}
	return true
}
