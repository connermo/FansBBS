package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestVersionedPostCache(t *testing.T) {
	s, _ := newSite(t)
	body := strings.Repeat("用于验证长期正文缓存和版本校验。", 300)
	id := s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "正文缓存", "body": body}).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/posts/%d", id)
	waitKBStatus(t, s.user, id, "indexed")
	first := s.user.do("GET", path, nil).want(t, 200, "")
	etag := first.header.Get("ETag")
	if etag == "" || !strings.Contains(first.header.Get("Cache-Control"), "private") || !strings.Contains(first.header.Get("Vary"), "Authorization") {
		t.Fatal("missing private cache validators", first.header)
	}
	for range 2 {
		r, data := s.user.send("GET", path, nil, "If-None-Match", etag)
		if r.StatusCode != 304 || len(data) != 0 || r.Header.Get("ETag") != etag {
			t.Fatalf("unchanged: %d %s", r.StatusCode, data)
		}
	}
	before := s.user.do("GET", path+"/state", nil).want(t, 200, "")
	if (before.body["body"] != nil && before.body["body"] != "") || before.body["updated_at"] != first.body["updated_at"] {
		t.Fatal(before.body)
	}
	s.admin.do("PUT", path+"/like", nil).want(t, 200, "")
	s.admin.do("POST", path+"/comments", map[string]any{"body": "这是新回复"}).want(t, 201, "")
	state := s.user.do("GET", path+"/state", nil).want(t, 200, "")
	fullBytes, _ := json.Marshal(first.body)
	stateBytes, _ := json.Marshal(state.body)
	t.Logf("full post %d bytes; revalidated metadata %d bytes", len(fullBytes), len(stateBytes))
	if len(stateBytes)*3 >= len(fullBytes) {
		t.Fatal("metadata unexpectedly includes a large payload")
	}

	if (state.body["body"] != nil && state.body["body"] != "") || state.body["comment_count"] != float64(1) || state.body["like_count"] != float64(1) || state.body["updated_at"] != first.body["updated_at"] || state.header.Get("ETag") == before.header.Get("ETag") {
		t.Fatal("mutable state/body version", state.body)
	}
	r, data := s.user.send("GET", path, nil, "If-None-Match", etag)
	var got map[string]any
	json.Unmarshal(data, &got)
	if r.StatusCode != 200 || got["body"] != body || got["comment_count"] != float64(1) {
		t.Fatalf("updated metadata: %d %v", r.StatusCode, got)
	}
	s.user.do("PATCH", path, map[string]any{"body": "作者修改后的内容"}).want(t, 200, "")
	edited := s.user.do("GET", path, nil).want(t, 200, "")
	if edited.body["body"] != "作者修改后的内容" || edited.header.Get("ETag") == etag {
		t.Fatal("stale body after edit", edited.body)
	}
	anon := s.anon.do("GET", path, nil).want(t, 200, "")
	s.mod.do("PATCH", path, map[string]any{"hidden": true}).want(t, 200, "")
	// Conditional reads never bypass visibility checks, even with a valid old ETag.
	for _, suffix := range []string{"", "/state"} {
		r, _ := s.anon.send("GET", path+suffix, nil, "If-None-Match", anon.header.Get("ETag"))
		if r.StatusCode != 404 || r.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("hidden conditional read %s: %d", suffix, r.StatusCode)
		}
	}
	s.user.do("DELETE", path, nil).want(t, 204, "")
	r, _ = s.user.send("GET", path, nil, "If-None-Match", edited.header.Get("ETag"))
	if r.StatusCode != 404 {
		t.Fatalf("deleted conditional read: %d", r.StatusCode)
	}
}
