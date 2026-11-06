package api

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Only immutable Markdown versions are shared. Permissions, counters and viewer
// state are always read afresh before consulting this bounded process cache.
const postBodyCacheBytes = 32 << 20
const postBodyCacheEntries = 512

type bodyVersion struct {
	id      int64
	version time.Time
	body    string
}
type postBodyCache struct {
	mu      sync.Mutex
	entries map[int64]*list.Element
	lru     list.List
	bytes   int
}

func (c *postBodyCache) get(id int64, version time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[id]
	if e == nil || !e.Value.(bodyVersion).version.Equal(version) {
		return "", false
	}
	c.lru.MoveToFront(e)
	return e.Value.(bodyVersion).body, true
}
func (c *postBodyCache) put(id int64, version time.Time, body string) {
	if len(body) > postBodyCacheBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[int64]*list.Element{}
	}
	if old := c.entries[id]; old != nil {
		c.bytes -= len(old.Value.(bodyVersion).body)
		c.lru.Remove(old)
	}
	c.entries[id] = c.lru.PushFront(bodyVersion{id, version, body})
	c.bytes += len(body)
	for c.bytes > postBodyCacheBytes || c.lru.Len() > postBodyCacheEntries {
		old := c.lru.Back()
		v := old.Value.(bodyVersion)
		c.bytes -= len(v.body)
		delete(c.entries, v.id)
		c.lru.Remove(old)
	}
}

type getPostInput struct {
	ID          int64  `path:"id"`
	IfNoneMatch string `header:"If-None-Match" maxLength:"4096"`
}
type getPostOutput struct {
	Status       int
	ETag         string `header:"ETag"`
	CacheControl string `header:"Cache-Control"`
	Vary         string `header:"Vary"`
	Body         *store.Post
}

func postETag(post *store.Post) string {
	meta := *post
	// Both depend only on the content version, already in UpdatedAt.
	meta.Body, meta.PreviewImage = "", ""
	data, _ := json.Marshal(meta)
	sum := sha256.Sum256(data)
	return `W/"post-v1-` + hex.EncodeToString(sum[:]) + `"`
}
func etagMatches(header, etag string) bool {
	trim := func(value string) string { return strings.TrimPrefix(strings.TrimSpace(value), "W/") }
	for _, value := range strings.Split(header, ",") {
		if strings.TrimSpace(value) == "*" || trim(value) == trim(etag) {
			return true
		}
	}
	return false
}
func (s *Server) conditionalPost(ctx context.Context, in *getPostInput, metadataOnly bool) (*getPostOutput, error) {
	post, err := s.readablePostData(ctx, in.ID, true)
	if err != nil {
		return nil, err
	}
	posts := []store.Post{*post}
	if err = s.fillPostViewer(ctx, posts); err != nil {
		return nil, err
	}
	post = &posts[0]
	out := &getPostOutput{Status: http.StatusOK, ETag: postETag(post), CacheControl: "private, no-cache, must-revalidate", Vary: "Authorization, Cookie, Accept, Accept-Encoding"}
	if etagMatches(in.IfNoneMatch, out.ETag) {
		out.Status = http.StatusNotModified
		return out, nil
	}
	if metadataOnly {
		out.Body = post
		return out, nil
	}
	body, ok := s.postBodies.get(post.ID, post.UpdatedAt)
	if !ok {
		body, err = s.store.PostBodyVersion(ctx, post.ID, post.UpdatedAt)
		if errors.Is(err, store.ErrNotFound) {
			// An edit raced with validation: repeat the complete visibility check and
			// return a consistent fresh snapshot rather than combining two versions.
			post, err = s.getPost(ctx, post.ID)
			if err != nil {
				return nil, err
			}
			body = post.Body
			out.ETag = postETag(post)
		} else if err != nil {
			return nil, storeError(ctx, err, "post")
		}
		s.postBodies.put(post.ID, post.UpdatedAt, body)
	}
	post.Body = body
	post.PreviewImage = postImage(body)
	out.Body = post
	return out, nil
}
