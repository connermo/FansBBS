package api_test

import (
	"fmt"
	"testing"
)

func TestClosingAccounts(t *testing.T) {
	s, _ := newSite(t)
	carol := s.anon.as(register(t, s.anon, "carol"))
	post := s.post(t, carol, s.kernel, "carol 的帖子")
	reply := carol.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "自己回复"}).want(t, 201, "").id()
	agent, _ := agentToken(t, carol, "bot", "read")

	// Closing one's own account needs the password, and keeps what was written.
	carol.do("POST", "/api/v1/me/close", map[string]any{"password": "wrong"}).want(t, 403, "")
	carol.do("POST", "/api/v1/me/close", map[string]any{"password": "correct horse"}).want(t, 204, "")
	carol.do("GET", "/api/v1/me", nil).want(t, 401, "")
	s.anon.as(agent).do("GET", "/api/v1/me", nil).want(t, 401, "")
	s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "carol", "password": "correct horse"}).want(t, 401, "")
	got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "")
	author := got.body["author"].(map[string]any)
	if author["display_name"] != "已注销用户" || author["username"] == "carol" {
		t.Fatalf("author after closing = %v", author)
	}
	if items := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d/comments", post), nil).want(t, 200, "").items(); len(items) != 1 ||
		int64(items[0].(map[string]any)["id"].(float64)) != reply {
		t.Fatalf("replies after closing = %v", items)
	}
	// The name is free again; the closed account's own name is not to be had.
	register(t, s.anon, "carol")
	s.anon.do("POST", "/api/v1/auth/register", map[string]any{"username": "deleted_1", "email": "d@example.com", "password": "correct horse"}).want(t, 422, "username_reserved")
	for _, u := range s.anon.do("GET", "/api/v1/directory", nil).want(t, 200, "").items() {
		if u.(map[string]any)["display_name"] == "已注销用户" {
			t.Fatal("a closed account is in the directory")
		}
	}

	// An administrator may close an account and delete what it wrote.
	dave := s.anon.as(register(t, s.anon, "dave"))
	davePost := s.post(t, dave, s.kernel, "dave 的帖子")
	daveReply := dave.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "dave 的回复"}).want(t, 201, "").id()
	daveID := int64(dave.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	s.mod.do("POST", fmt.Sprintf("/api/v1/users/%d/anonymize", daveID), map[string]any{}).want(t, 403, "")
	s.admin.do("POST", fmt.Sprintf("/api/v1/users/%d/anonymize", daveID), map[string]any{"delete_content": true}).want(t, 204, "")
	s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", davePost), nil).want(t, 404, "")
	for _, c := range s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d/comments", post), nil).want(t, 200, "").items() {
		if int64(c.(map[string]any)["id"].(float64)) == daveReply {
			t.Fatal("dave's reply is still listed")
		}
	}
	if n := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "").body["comment_count"]; n != float64(1) {
		t.Fatalf("comment_count after deleting dave's reply = %v", n)
	}
	s.admin.do("POST", fmt.Sprintf("/api/v1/users/%d/anonymize", daveID), map[string]any{}).want(t, 404, "")

	// Merging: everything moves, likes count once, the old account closes.
	erin := s.anon.as(register(t, s.anon, "erin"))
	erin2 := s.anon.as(register(t, s.anon, "erin2"))
	liked := s.post(t, s.user, s.kernel, "被赞的帖子")
	for _, c := range []client{erin, erin2} {
		c.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", liked), nil).want(t, 200, "")
	}
	erinPost := s.post(t, erin2, s.desktop, "erin2 的帖子")
	erin2ID := int64(erin2.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	s.admin.do("POST", fmt.Sprintf("/api/v1/users/%d/merge", erin2ID), map[string]any{"into": "erin2"}).want(t, 422, "")
	s.admin.do("POST", fmt.Sprintf("/api/v1/users/%d/merge", erin2ID), map[string]any{"into": "nobody"}).want(t, 404, "")
	s.admin.do("POST", fmt.Sprintf("/api/v1/users/%d/merge", erin2ID), map[string]any{"into": "erin"}).want(t, 204, "")
	if a := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", erinPost), nil).want(t, 200, "").body["author"].(map[string]any); a["username"] != "erin" {
		t.Fatalf("merged post's author = %v", a)
	}
	if n := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", liked), nil).want(t, 200, "").body["like_count"]; n != float64(1) {
		t.Fatalf("like_count after merging two likers = %v", n)
	}
	erin2.do("GET", "/api/v1/me", nil).want(t, 401, "")

	// Administrators are not closed by others, nor the last one by themselves.
	adminID := int64(s.admin.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	s.admin.do("POST", fmt.Sprintf("/api/v1/users/%d/anonymize", adminID), map[string]any{}).want(t, 422, "")
	s.admin.do("POST", "/api/v1/me/close", map[string]any{"password": "correct horse"}).want(t, 409, "last_admin")
}
