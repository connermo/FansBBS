package api_test

import (
	"fmt"
	"testing"
)

func TestCommentEditing(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.admin, s.kernel, "帖子")
	comments := fmt.Sprintf("/api/v1/posts/%d/comments", post)
	id := s.user.do("POST", comments, map[string]any{"body": "初稿"}).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/comments/%d", id)

	// The author edits; so may staff, but nobody else.
	s.anon.do("PATCH", path, map[string]any{"body": "x"}).want(t, 401, "unauthorized")
	other := s.anon.as(register(t, s.anon, "other"))
	other.do("PATCH", path, map[string]any{"body": "x"}).want(t, 403, "forbidden")
	other.do("DELETE", path, nil).want(t, 403, "forbidden")
	s.user.do("PATCH", path, map[string]any{"body": ""}).want(t, 422, "validation_failed")

	edited := s.user.do("PATCH", path, map[string]any{"body": "改过的"}).want(t, 200, "")
	if edited.body["body"] != "改过的" || edited.body["updated_at"] == edited.body["created_at"] {
		t.Fatalf("after edit: %v", edited.body)
	}
	listed := s.anon.do("GET", comments, nil).want(t, 200, "").items()
	if len(listed) != 1 || listed[0].(map[string]any)["body"] != "改过的" {
		t.Fatalf("list after edit: %v", listed)
	}
	s.mod.do("PATCH", path, map[string]any{"body": "版主改的"}).want(t, 200, "")

	// A deleted comment is gone for everyone and leaves the count right.
	s.user.do("DELETE", path, nil).want(t, 204, "")
	s.user.do("PATCH", path, map[string]any{"body": "x"}).want(t, 404, "not_found")
	s.user.do("DELETE", path, nil).want(t, 404, "not_found")
	got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "")
	if got.body["comment_count"] != float64(0) {
		t.Fatalf("comment_count after delete = %v", got.body["comment_count"])
	}
	s.user.do("PATCH", "/api/v1/comments/999", map[string]any{"body": "x"}).want(t, 404, "not_found")
}
