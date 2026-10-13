package api_test

import (
	"fmt"
	"testing"
)

func TestNotifications(t *testing.T) {
	s, _ := newSite(t)
	postID := s.post(t, s.user, s.kernel, "有人回复吗")
	comments := fmt.Sprintf("/api/v1/posts/%d/comments", postID)
	reply := func(c client, body string, quote int64) int64 {
		t.Helper()
		in := map[string]any{"body": body}
		if quote != 0 {
			in["quote_id"] = quote
		}
		return c.do("POST", comments, in).want(t, 201, "").id()
	}
	list := func(c client, query string) (items []any, unread float64) {
		t.Helper()
		r := c.do("GET", "/api/v1/me/notifications"+query, nil).want(t, 200, "")
		return r.items(), r.body["unread_count"].(float64)
	}
	field := func(item any, name string) any { return item.(map[string]any)[name] }

	s.anon.do("GET", "/api/v1/me/notifications", nil).want(t, 401, "")

	// A reply notifies the post's author; replying to yourself does not.
	first := reply(s.mod, "版主的回复，比较长的一段话。", 0)
	mine := reply(s.user, "我自己的回复", 0)
	items, unread := list(s.user, "")
	if len(items) != 1 || unread != 1 {
		t.Fatalf("after one reply by someone else: %d notifications, %v unread", len(items), unread)
	}
	n := items[0].(map[string]any)
	if n["kind"] != "reply" || n["post_id"] != float64(postID) || n["comment_id"] != float64(first) ||
		n["title"] != "有人回复吗" || n["excerpt"] != "版主的回复，比较长的一段话。" || n["read"] != false ||
		n["author"].(map[string]any)["username"] != "mod" || n["author_type"] != "human" {
		t.Errorf("notification = %v", n)
	}
	if items, _ := list(s.mod, ""); len(items) != 0 {
		t.Errorf("the replier was notified of their own reply: %v", items)
	}

	// Quoting the post author's comment notifies them once, as a quote.
	reply(s.mod, "引用楼主", mine)
	items, unread = list(s.user, "")
	if len(items) != 2 || unread != 2 || field(items[0], "kind") != "quote" {
		t.Fatalf("after a quote: %v, %v unread", items, unread)
	}

	// Quoting someone else notifies them, and the post's author of a reply.
	adminComment := reply(s.admin, "管理员路过", 0)
	secret, _ := agentToken(t, s.mod, "bot", "read", "write")
	reply(s.anon.as(secret), "Agent 引用管理员", adminComment)
	items, _ = list(s.admin, "")
	if len(items) != 1 || field(items[0], "kind") != "quote" || field(items[0], "author_type") != "agent" ||
		field(items[0], "agent").(map[string]any)["name"] != "bot" {
		t.Errorf("admin's notifications = %v", items)
	}
	items, unread = list(s.user, "")
	if len(items) != 4 || unread != 4 || field(items[0], "kind") != "reply" {
		t.Fatalf("user's notifications = %v, %v unread", items, unread)
	}
	if n := s.user.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["notifications"]; n != float64(4) {
		t.Errorf("/me/unread notifications = %v, want 4", n)
	}

	// Pages, newest first.
	r := s.user.do("GET", "/api/v1/me/notifications?limit=3", nil).want(t, 200, "")
	if len(r.items()) != 3 || r.body["next_cursor"] == nil {
		t.Fatalf("first page = %v", r.body)
	}
	r = s.user.do("GET", "/api/v1/me/notifications?limit=3&cursor="+r.body["next_cursor"].(string), nil).want(t, 200, "")
	if len(r.items()) != 1 || r.body["next_cursor"] != nil || field(r.items()[0], "comment_id") != float64(first) {
		t.Errorf("second page = %v", r.body)
	}

	// Marking some read; someone else's IDs change nothing.
	oldest := field(r.items()[0], "id")
	s.mod.do("POST", "/api/v1/me/notifications/read", map[string]any{"ids": []any{oldest}}).want(t, 204, "")
	if _, unread := list(s.user, ""); unread != 4 {
		t.Errorf("another user marked my notification read: %v unread", unread)
	}
	s.user.do("POST", "/api/v1/me/notifications/read", map[string]any{"ids": []any{oldest}}).want(t, 204, "")
	items, unread = list(s.user, "?unread=true")
	if len(items) != 3 || unread != 3 {
		t.Errorf("after marking one read: %d listed as unread, %v counted", len(items), unread)
	}

	// A notification goes with the reply it is about.
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", first), nil).want(t, 204, "")
	if items, _ := list(s.user, ""); len(items) != 3 {
		t.Errorf("a deleted reply is still notified: %d notifications", len(items))
	}

	// Opening the post reads what it notified of.
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/read", postID), nil).want(t, 204, "")
	if _, unread := list(s.user, ""); unread != 0 {
		t.Errorf("unread after opening the post = %v", unread)
	}
	if _, unread := list(s.admin, ""); unread != 1 {
		t.Errorf("admin's notification was read by someone else opening the post: %v", unread)
	}
	s.admin.do("POST", "/api/v1/me/notifications/read", map[string]any{}).want(t, 204, "")
	if _, unread := list(s.admin, ""); unread != 0 {
		t.Errorf("unread after marking all = %v", unread)
	}
}
