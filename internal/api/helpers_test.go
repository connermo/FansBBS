package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/kb"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// These tests run against a real PostgreSQL and wipe its public schema.
// Point TEST_DATABASE_URL at a throwaway database to enable them.
func newTestServer(t *testing.T, cfg api.Config) (*httptest.Server, *store.Store) {
	t.Helper()
	return newTestServerWith(t, cfg, &fakeEmbedder{})
}

// fakeEmbedder maps a text to a normalized bag of its tokens, hashed into the
// index's dimensions: texts that share words get nearby vectors.
type fakeEmbedder struct {
	fail atomic.Bool
	// texts counts the texts embedded so far.
	texts atomic.Int64
}

func (e *fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	if e.fail.Load() {
		return nil, errors.New("embedding model is down")
	}
	e.texts.Add(int64(len(texts)))
	out := make([][]float32, len(texts))
	for i, text := range texts {
		vec := make([]float32, kb.Dimensions)
		var norm float64
		for _, tok := range kb.Tokenize(text) {
			h := fnv.New32a()
			h.Write([]byte(tok))
			vec[h.Sum32()%kb.Dimensions]++
		}
		for _, x := range vec {
			norm += float64(x * x)
		}
		if norm == 0 {
			vec[0], norm = 1, 1
		}
		for j := range vec {
			vec[j] /= float32(math.Sqrt(norm))
		}
		out[i] = vec
	}
	return out, nil
}

func newTestServerWith(t *testing.T, cfg api.Config, embedder kb.Embedder) (*httptest.Server, *store.Store) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	conn.Close(ctx)

	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	// Running it again must be a no-op.
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	if cfg.AnonRateLimit == 0 {
		cfg.AnonRateLimit = 10000
	}
	if cfg.AuthRateLimit == 0 {
		cfg.AuthRateLimit = 10000
	}
	cfg.SessionTTL = time.Hour
	kbService := kb.New(st, embedder, kb.DefaultMinSimilarity)
	handler := api.New(ctx, st, kbService, cfg)
	indexerDone := make(chan struct{})
	go func() { kbService.Run(ctx); close(indexerDone) }()
	// Stop the indexer and the log before the pool closes under them.
	t.Cleanup(func() { cancel(); <-indexerDone; handler.(*api.Handler).Wait() })
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv, st
}

type client struct {
	t     *testing.T
	base  string
	token string
}

type response struct {
	status int
	header http.Header
	body   map[string]any
}

func (c client) as(token string) client { c.token = token; return c }

func (c client) do(method, path string, body any, headers ...string) response {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := response{status: resp.StatusCode, header: resp.Header}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			c.t.Fatalf("%s %s: non-JSON body %q", method, path, raw)
		}
	}
	return out
}

// want fails the test unless the response has the given status, and for
// errors the given code.
func (r response) want(t *testing.T, status int, code string) response {
	t.Helper()
	if r.status != status {
		t.Fatalf("status = %d, want %d; body = %v", r.status, status, r.body)
	}
	if code != "" && r.body["code"] != code {
		t.Fatalf("error code = %v, want %q; body = %v", r.body["code"], code, r.body)
	}
	return r
}

func (r response) id() int64 { return int64(r.body["id"].(float64)) }

func (r response) items() []any { return r.body["items"].([]any) }

func register(t *testing.T, c client, name string) string {
	t.Helper()
	r := c.do("POST", "/api/v1/auth/register", map[string]any{
		"username": name, "email": name + "@example.com", "password": "correct horse",
	}).want(t, 201, "")
	return r.body["token"].(string)
}

func agentToken(t *testing.T, c client, name string, scopes ...string) (secret string, id int64) {
	t.Helper()
	r := c.do("POST", "/api/v1/tokens", map[string]any{"name": name, "scopes": scopes}).want(t, 201, "")
	return r.body["token"].(string), r.id()
}

// site is a server with an administrator, a moderator, a member and two forums.
type site struct {
	anon, admin, mod, user client
	kernel, desktop        int64
}

func newSite(t *testing.T) (site, *store.Store) {
	t.Helper()
	return newSiteWith(t, api.Config{})
}

func newSiteWith(t *testing.T, cfg api.Config) (site, *store.Store) {
	t.Helper()
	srv, st := newTestServer(t, cfg)
	s := site{anon: client{t: t, base: srv.URL}}
	s.admin = s.anon.as(register(t, s.anon, "admin"))
	s.mod = s.anon.as(register(t, s.anon, "mod"))
	s.user = s.anon.as(register(t, s.anon, "user"))
	for name, role := range map[string]string{"admin": store.RoleAdmin, "mod": store.RoleModerator} {
		if _, err := st.SetUserRole(context.Background(), name, role); err != nil {
			t.Fatal(err)
		}
	}
	s.kernel = s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	s.desktop = s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "desktop", "name": "桌面技术"}).want(t, 201, "").id()
	for _, f := range []int64{s.kernel, s.desktop} {
		if err := st.SetForumAgentPosts(context.Background(), f, "on"); err != nil {
			t.Fatal(err)
		}
	}
	return s, st
}

func (s site) post(t *testing.T, c client, forum int64, title string) int64 {
	t.Helper()
	return c.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": strings.Repeat("正文："+title+"。", 8)}).want(t, 201, "").id()
}

// pages walks a list to its end and returns the IDs in order.
func pages(t *testing.T, c client, path string) []int64 {
	t.Helper()
	var ids []int64
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	cursor := ""
	for i := 0; i < 20; i++ {
		r := c.do("GET", path+sep+"limit=2&cursor="+cursor, nil).want(t, 200, "")
		for _, item := range r.items() {
			ids = append(ids, int64(item.(map[string]any)["id"].(float64)))
		}
		next, _ := r.body["next_cursor"].(string)
		if next == "" {
			return ids
		}
		cursor = next
	}
	t.Fatalf("%s: pagination does not end", path)
	return nil
}

func sameIDs(a, b []int64) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// send makes a request with a raw body and returns the response unparsed.
func (c client) send(method, path string, body []byte, headers ...string) (*http.Response, []byte) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}
