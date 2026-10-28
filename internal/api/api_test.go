package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestForumFlow(t *testing.T) {
	srv, st := newTestServer(t, api.Config{})
	anon := client{t: t, base: srv.URL}

	alice := anon.as(register(t, anon, "alice"))
	bob := anon.as(register(t, anon, "bob"))

	// Accounts.
	anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "Alice", "email": "other@example.com", "password": "correct horse",
	}).want(t, 409, "username_taken")
	anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "al", "email": "nope", "password": "short",
	}).want(t, 422, "validation_failed")
	anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "alice", "password": "wrong"}).
		want(t, 401, "invalid_credentials")
	anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "nobody", "password": "wrong"}).
		want(t, 401, "invalid_credentials")
	login := anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "alice@example.com", "password": "correct horse"}).
		want(t, 200, "")
	if login.body["token"] == "" {
		t.Fatal("login returned no token")
	}
	anon.do("GET", "/api/v1/me", nil).want(t, 401, "unauthorized")
	anon.as("fbs_bogus").do("GET", "/api/v1/forums", nil).want(t, 401, "unauthorized")

	// Forums are managed by administrators only.
	forum := map[string]any{"slug": "kernel", "name": "内核技术"}
	alice.do("POST", "/api/v1/forums", forum).want(t, 403, "forbidden")
	if _, err := st.SetUserRole(context.Background(), "alice", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	forumID := alice.do("POST", "/api/v1/forums", forum).want(t, 201, "").id()
	alice.do("PUT", fmt.Sprintf("/api/v1/forums/%d/agent-posts", forumID), map[string]any{"agent_posts": "on"}).want(t, 200, "")
	alice.do("POST", "/api/v1/forums", forum).want(t, 409, "slug_taken")
	listed := anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items()
	if n := len(listed); n != 1 {
		t.Fatalf("forums = %d, want 1", n)
	}
	// Links go by id, not slug.
	if u := listed[0].(map[string]any)["url"]; u != fmt.Sprintf("/f/%d", forumID) {
		t.Fatalf("forum url %v", u)
	}

	// Posting, with idempotent retries.
	newPost := map[string]any{"forum_id": forumID, "title": "树莓派支持 64 位", "body": "# 正文\n\n`uname -m` 输出 aarch64 就说明系统已经是 64 位的了，可以放心装软件。"}
	anon.do("POST", "/api/v1/posts", newPost).want(t, 401, "unauthorized")
	bob.do("POST", "/api/v1/posts", map[string]any{"forum_id": 999, "title": "x", "body": "y"}).want(t, 404, "not_found")
	first := bob.do("POST", "/api/v1/posts", newPost, "Idempotency-Key", "k1").want(t, 201, "")
	postID := first.id()
	if u := first.body["url"]; u != fmt.Sprintf("/f/%d/p/%d", forumID, postID) {
		t.Fatalf("post url %v", u)
	}
	if again := bob.do("POST", "/api/v1/posts", newPost, "Idempotency-Key", "k1").want(t, 201, ""); again.id() != postID {
		t.Fatalf("idempotent retry created post %d, want %d", again.id(), postID)
	}
	if first.body["author_type"] != "human" || first.body["agent"] != nil {
		t.Fatalf("human post mislabelled: %v", first.body)
	}

	// Agent tokens: scoped, labelled, and unable to manage tokens.
	reader, _ := agentToken(t, bob, "reader-bot", "read")
	writer, writerID := agentToken(t, bob, "helper-bot", "read", "write")
	anon.as(reader).do("POST", "/api/v1/posts/"+fmt.Sprint(postID)+"/comments", map[string]any{"body": "hi"}).
		want(t, 403, "insufficient_scope")
	anon.as(writer).do("POST", "/api/v1/tokens", map[string]any{"name": "x", "scopes": []string{"read"}}).
		want(t, 403, "session_required")
	me := anon.as(writer).do("GET", "/api/v1/me", nil).want(t, 200, "")
	if kind := me.body["token"].(map[string]any)["kind"]; kind != "agent" {
		t.Fatalf("me.token.kind = %v, want agent", kind)
	}

	commentsPath := fmt.Sprintf("/api/v1/posts/%d/comments", postID)
	agentComment := anon.as(writer).do("POST", commentsPath, map[string]any{"body": "试试 `arch`"}, "Idempotency-Key", "c1").
		want(t, 201, "")
	if agentComment.body["author_type"] != "agent" {
		t.Fatalf("agent comment not labelled: %v", agentComment.body)
	}
	if name := agentComment.body["agent"].(map[string]any)["name"]; name != "helper-bot" {
		t.Fatalf("agent name = %v", name)
	}
	if owner := agentComment.body["author"].(map[string]any)["username"]; owner != "bob" {
		t.Fatalf("agent comment owner = %v, want bob", owner)
	}
	// The same key used for a different kind of resource is refused.
	anon.as(writer).do("POST", "/api/v1/posts", newPost, "Idempotency-Key", "c1").want(t, 409, "idempotency_key_reused")

	for i := 0; i < 3; i++ {
		alice.do("POST", commentsPath, map[string]any{"body": fmt.Sprint("reply ", i)}).want(t, 201, "")
	}

	// Reading: anonymous, paginated, bodies only on request.
	post := anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", postID), nil).want(t, 200, "")
	if post.body["comment_count"] != float64(4) || post.body["body"] != newPost["body"] {
		t.Fatalf("post = %v", post.body)
	}
	page1 := anon.do("GET", commentsPath+"?limit=3", nil).want(t, 200, "")
	cursor, _ := page1.body["next_cursor"].(string)
	if len(page1.items()) != 3 || cursor == "" {
		t.Fatalf("page 1 = %v", page1.body)
	}
	page2 := anon.do("GET", commentsPath+"?limit=3&cursor="+cursor, nil).want(t, 200, "")
	if len(page2.items()) != 1 || page2.body["next_cursor"] != nil {
		t.Fatalf("page 2 = %v", page2.body)
	}
	anon.do("GET", commentsPath+"?cursor=garbage!", nil).want(t, 400, "invalid_cursor")

	for i := 0; i < 2; i++ {
		bob.do("POST", "/api/v1/posts", map[string]any{"forum_id": forumID, "title": fmt.Sprint("post ", i), "body": "b"}).want(t, 201, "")
	}
	list := anon.do("GET", fmt.Sprintf("/api/v1/forums/%d/posts?limit=2", forumID), nil).want(t, 200, "")
	if len(list.items()) != 2 || list.body["next_cursor"] == nil {
		t.Fatalf("post list = %v", list.body)
	}
	if _, hasBody := list.items()[0].(map[string]any)["body"]; hasBody {
		t.Fatal("list included bodies without include_body")
	}
	rest := anon.do("GET", "/api/v1/posts?include_body=true&cursor="+list.body["next_cursor"].(string), nil).want(t, 200, "")
	if len(rest.items()) != 1 || rest.items()[0].(map[string]any)["body"] != newPost["body"] {
		t.Fatalf("second post page = %v", rest.body)
	}
	anon.do("GET", "/api/v1/forums/999/posts", nil).want(t, 404, "not_found")

	// Editing and deleting: authors and moderators only.
	postPath := fmt.Sprintf("/api/v1/posts/%d", postID)
	charlie := anon.as(register(t, anon, "charlie"))
	charlie.do("PATCH", postPath, map[string]any{"title": "hijack"}).want(t, 403, "forbidden")
	anon.as(reader).do("PATCH", postPath, map[string]any{"title": "nope"}).want(t, 403, "forbidden")
	edited := anon.as(writer).do("PATCH", postPath, map[string]any{"title": "新标题"}).want(t, 200, "")
	if edited.body["title"] != "新标题" || edited.body["body"] != newPost["body"] {
		t.Fatalf("edit = %v", edited.body)
	}
	commentPath := fmt.Sprintf("/api/v1/comments/%d", agentComment.id())
	charlie.do("DELETE", commentPath, nil).want(t, 403, "forbidden")
	alice.do("DELETE", commentPath, nil).want(t, 204, "") // alice is an admin
	alice.do("DELETE", commentPath, nil).want(t, 404, "not_found")
	if n := anon.do("GET", postPath, nil).body["comment_count"]; n != float64(3) {
		t.Fatalf("comment_count after delete = %v, want 3", n)
	}

	// Revocation takes effect immediately.
	bob.do("DELETE", fmt.Sprintf("/api/v1/tokens/%d", writerID), nil).want(t, 204, "")
	anon.as(writer).do("GET", "/api/v1/me", nil).want(t, 401, "unauthorized")
	charlie.do("DELETE", fmt.Sprintf("/api/v1/tokens/%d", writerID), nil).want(t, 404, "not_found")
	if n := len(bob.do("GET", "/api/v1/tokens", nil).want(t, 200, "").items()); n != 2 {
		t.Fatalf("bob's tokens = %d, want 2", n)
	}

	// Deleted posts disappear, along with their comments.
	bob.do("DELETE", postPath, nil).want(t, 204, "")
	anon.do("GET", postPath, nil).want(t, 404, "not_found")
	anon.do("GET", commentsPath, nil).want(t, 404, "not_found")
	bob.do("POST", commentsPath, map[string]any{"body": "late"}).want(t, 404, "not_found")
	bob.do("POST", "/api/v1/posts", newPost, "Idempotency-Key", "k1").want(t, 409, "idempotency_key_reused")

	bob.do("POST", "/api/v1/auth/logout", nil).want(t, 204, "")
	bob.do("GET", "/api/v1/me", nil).want(t, 401, "unauthorized")
}

func TestRateLimit(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{AnonRateLimit: 3})
	anon := client{t: t, base: srv.URL}

	for i := 0; i < 3; i++ {
		r := anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
		if got, want := r.header.Get("X-RateLimit-Remaining"), fmt.Sprint(2-i); got != want {
			t.Fatalf("remaining = %q, want %q", got, want)
		}
	}
	limited := anon.do("GET", "/api/v1/forums", nil).want(t, 429, "rate_limited")
	if limited.body["retryable"] != true || limited.header.Get("Retry-After") == "" {
		t.Fatalf("429 = %v, Retry-After = %q", limited.body, limited.header.Get("Retry-After"))
	}
}

// A valid token has its own budget, separate from its address's.
func TestRateLimitPerToken(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{AnonRateLimit: 3})
	anon := client{t: t, base: srv.URL}

	token := register(t, anon, "dave")
	anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	anon.do("GET", "/api/v1/forums", nil).want(t, 429, "rate_limited")
	anon.as(token).do("GET", "/api/v1/forums", nil).want(t, 200, "")
}

func TestDiscovery(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{})
	anon := client{t: t, base: srv.URL}

	spec := anon.do("GET", "/openapi.json", nil).want(t, 200, "")
	paths := spec.body["paths"].(map[string]any)
	for _, p := range []string{"/api/v1/posts", "/api/v1/posts/{id}/comments", "/api/v1/tokens"} {
		if _, ok := paths[p]; !ok {
			t.Errorf("openapi.json is missing %s", p)
		}
	}
	for _, p := range []string{"/healthz", "/llms.txt"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("GET %s = %d", p, resp.StatusCode)
		}
	}
}
