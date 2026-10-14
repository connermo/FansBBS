package api_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestReviewNewAccounts(t *testing.T) {
	s, st := newSite(t)
	newbie := s.anon.as(register(t, s.anon, "newbie"))
	carol := s.anon.as(register(t, s.anon, "carol"))
	me := func(c client) map[string]any {
		return c.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)
	}
	if lvl := me(newbie)["trust_level"]; lvl != float64(0) {
		t.Fatalf("a new account's trust level = %v", lvl)
	}
	carolID := int64(me(carol)["id"].(float64))
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/users/%d", carolID), map[string]any{"trust_level": 2}).want(t, 200, "")

	// Off by default: a new account posts straight away.
	open := s.post(t, newbie, s.kernel, "审核开启前")
	if p := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", open), nil).want(t, 200, ""); p.body["pending"] != false {
		t.Fatalf("pending with review off: %v", p.body["pending"])
	}

	s.user.do("PATCH", "/api/v1/site", map[string]any{"review": "new_users"}).want(t, 403, "")
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"review": "new_users"}).want(t, 200, "")
	if r := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, ""); r.body["review"] != "new_users" {
		t.Fatalf("site review = %v", r.body["review"])
	}

	// The new account's post waits: its author sees it, nobody else.
	held := newbie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "等待审核", "body": "新人的帖子"}).want(t, 201, "")
	if held.body["pending"] != true {
		t.Fatalf("a new account's post is not pending: %v", held.body)
	}
	heldID := held.id()
	newbie.do("GET", fmt.Sprintf("/api/v1/posts/%d", heldID), nil).want(t, 200, "")
	s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", heldID), nil).want(t, 404, "")
	s.mod.do("GET", fmt.Sprintf("/api/v1/posts/%d", heldID), nil).want(t, 200, "")
	for _, id := range pages(t, s.anon, "/api/v1/posts") {
		if id == heldID {
			t.Fatal("a pending post is listed")
		}
	}
	// A trusted account's post does not wait, nor does a moderator's.
	if p := carol.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "老用户", "body": "直接发"}).want(t, 201, ""); p.body["pending"] != false {
		t.Fatal("a trusted account's post waits")
	}
	// A reply waits too, and does not count until approved.
	reply := newbie.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", open), map[string]any{"body": "新人的回复"}).want(t, 201, "")
	if reply.body["pending"] != true {
		t.Fatalf("a new account's reply is not pending: %v", reply.body)
	}
	if p := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", open), nil).want(t, 200, ""); p.body["comment_count"] != float64(0) {
		t.Fatalf("a pending reply was counted: %v", p.body["comment_count"])
	}
	if n := len(s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d/comments", open), nil).want(t, 200, "").items()); n != 0 {
		t.Fatalf("anonymous sees %d replies, want none", n)
	}
	if n := len(newbie.do("GET", fmt.Sprintf("/api/v1/posts/%d/comments", open), nil).want(t, 200, "").items()); n != 1 {
		t.Fatalf("the author sees %d replies, want their own", n)
	}

	// Moderators see the queue and its count; others may not.
	if n := s.mod.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["review"]; n != float64(2) {
		t.Fatalf("review count = %v", n)
	}
	s.user.do("GET", "/api/v1/review", nil).want(t, 403, "")
	queue := s.mod.do("GET", "/api/v1/review", nil).want(t, 200, "").items()
	if len(queue) != 2 || queue[0].(map[string]any)["kind"] != "post" || queue[1].(map[string]any)["kind"] != "comment" {
		t.Fatalf("queue = %v", queue)
	}
	// To anyone else it is not there at all.
	s.user.do("POST", fmt.Sprintf("/api/v1/review/post/%d", heldID), map[string]any{"action": "approve"}).want(t, 404, "")

	// Approved, the post is out like any other; rejected, the reply is gone.
	s.mod.do("POST", fmt.Sprintf("/api/v1/review/post/%d", heldID), map[string]any{"action": "approve"}).want(t, 204, "")
	s.mod.do("POST", fmt.Sprintf("/api/v1/review/post/%d", heldID), map[string]any{"action": "approve"}).want(t, 404, "")
	s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", heldID), nil).want(t, 200, "")
	s.mod.do("POST", fmt.Sprintf("/api/v1/review/comment/%d", reply.id()), map[string]any{"action": "reject"}).want(t, 204, "")
	if n := len(newbie.do("GET", fmt.Sprintf("/api/v1/posts/%d/comments", open), nil).want(t, 200, "").items()); n != 0 {
		t.Fatalf("a rejected reply is still there: %d", n)
	}
	second := newbie.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", open), map[string]any{"body": "第二条回复"}).want(t, 201, "").id()
	s.mod.do("POST", fmt.Sprintf("/api/v1/review/comment/%d", second), map[string]any{"action": "approve"}).want(t, 204, "")
	if p := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", open), nil).want(t, 200, ""); p.body["comment_count"] != float64(1) {
		t.Fatalf("comment_count after approving = %v", p.body["comment_count"])
	}
	if n := s.mod.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["review"]; n != float64(0) {
		t.Fatalf("review count after deciding = %v", n)
	}

	// A day on, with something published, the account is trusted.
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(context.Background(), `UPDATE users SET created_at = now() - interval '2 days' WHERE username = 'newbie'`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PromoteTrust(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lvl := me(newbie)["trust_level"]; lvl != float64(1) {
		t.Fatalf("trust level after a day = %v", lvl)
	}
	if p := newbie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "升级之后", "body": "直接发"}).want(t, 201, ""); p.body["pending"] != false {
		t.Fatal("a level 1 account's post waits")
	}
}
