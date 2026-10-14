package api_test

import (
	"fmt"
	"testing"
)

func TestPrivateMessages(t *testing.T) {
	s, _ := newSite(t)
	carol := s.anon.as(register(t, s.anon, "carol"))
	dave := s.anon.as(register(t, s.anon, "dave"))

	// Starting a conversation: someone to send to, people who exist.
	start := func(c client, body map[string]any) response {
		return c.do("POST", "/api/v1/messages", body)
	}
	s.anon.do("POST", "/api/v1/messages", map[string]any{"title": "t", "body": "b", "usernames": []string{"carol"}}).want(t, 401, "")
	start(s.user, map[string]any{"title": "t", "body": "b"}).want(t, 422, "")
	start(s.user, map[string]any{"title": "t", "body": "b", "usernames": []string{"nobody"}}).want(t, 422, "unknown_user")
	conv := start(s.user, map[string]any{"title": "周末聚会", "body": "周六有空吗？", "usernames": []string{"carol"}}).want(t, 201, "")
	id := conv.id()
	if users := conv.body["users"].([]any); len(users) != 2 {
		t.Fatalf("participants = %v", users)
	}
	path := fmt.Sprintf("/api/v1/messages/%d", id)

	// Only those taking part see it.
	for _, c := range []client{dave, s.admin, s.anon} {
		c.do("GET", path, nil).want(t, map[bool]int{true: 401, false: 404}[c.token == ""], "")
	}
	dave.do("POST", path+"/messages", map[string]any{"body": "插话"}).want(t, 404, "not_found")
	if items := dave.do("GET", "/api/v1/messages", nil).want(t, 200, "").items(); len(items) != 0 {
		t.Fatalf("dave's inbox = %v", items)
	}

	// Carol has it unread, replies, and it is read for her but unread for the starter.
	unread := func(c client) float64 {
		return c.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["messages"].(float64)
	}
	if n := unread(carol); n != 1 {
		t.Fatalf("carol's unread conversations = %v", n)
	}
	inbox := carol.do("GET", "/api/v1/messages", nil).want(t, 200, "").items()
	if len(inbox) != 1 || inbox[0].(map[string]any)["unread_count"] != float64(1) {
		t.Fatalf("carol's inbox = %v", inbox)
	}
	carol.do("POST", path+"/read", nil).want(t, 204, "")
	reply := carol.do("POST", path+"/messages", map[string]any{"body": "有空"}, "Idempotency-Key", "r1").want(t, 201, "")
	if again := carol.do("POST", path+"/messages", map[string]any{"body": "有空"}, "Idempotency-Key", "r1").want(t, 201, ""); again.id() != reply.id() {
		t.Fatal("a repeated reply was sent twice")
	}
	if unread(carol) != 0 || unread(s.user) != 1 {
		t.Fatalf("unread after a reply: carol %v, user %v", unread(carol), unread(s.user))
	}
	msgs := s.user.do("GET", path+"/messages", nil).want(t, 200, "").items()
	if len(msgs) != 2 || msgs[1].(map[string]any)["body"] != "有空" {
		t.Fatalf("messages = %v", msgs)
	}

	// Only the author deletes a message; it stays, without its text.
	msgPath := fmt.Sprintf("%s/messages/%d", path, reply.id())
	s.user.do("DELETE", msgPath, nil).want(t, 403, "forbidden")
	carol.do("DELETE", msgPath, nil).want(t, 204, "")
	if m := s.user.do("GET", path+"/messages", nil).want(t, 200, "").items()[1].(map[string]any); m["deleted"] != true || m["body"] != "" {
		t.Fatalf("deleted message = %v", m)
	}

	// Groups: members may message their own; others only one that is open.
	group := s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "版务组"}).want(t, 201, "").id()
	s.admin.do("PUT", fmt.Sprintf("/api/v1/groups/%d/members/dave", group), nil).want(t, 204, "")
	toGroup := map[string]any{"title": "求助", "body": "有人发广告", "group_ids": []int64{group}}
	start(s.user, toGroup).want(t, 403, "group_closed")
	start(s.user, map[string]any{"title": "x", "body": "y", "group_ids": []int64{999}}).want(t, 422, "unknown_group")
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/groups/%d", group), map[string]any{"messageable": true}).want(t, 200, "")
	gconv := start(s.user, toGroup).want(t, 201, "").id()
	gpath := fmt.Sprintf("/api/v1/messages/%d", gconv)
	dave.do("GET", gpath, nil).want(t, 200, "")
	dave.do("POST", gpath+"/messages", map[string]any{"body": "收到"}).want(t, 201, "")
	carol.do("GET", gpath, nil).want(t, 404, "not_found")
	// Brought in later, carol reads it all; leaving the group takes dave out.
	s.user.do("POST", gpath+"/participants", map[string]any{"usernames": []string{"carol"}}).want(t, 200, "")
	if n := len(carol.do("GET", gpath+"/messages", nil).want(t, 200, "").items()); n != 2 {
		t.Fatalf("carol sees %d messages, want 2", n)
	}
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/groups/%d/members/dave", group), nil).want(t, 204, "")
	dave.do("GET", gpath, nil).want(t, 404, "not_found")
	carol.do("DELETE", gpath+"/participants/me", nil).want(t, 204, "")
	carol.do("GET", gpath, nil).want(t, 404, "not_found")

	// The sent box holds what one started.
	if n := len(s.user.do("GET", "/api/v1/messages?started=true", nil).want(t, 200, "").items()); n != 2 {
		t.Fatalf("user's sent box has %d", n)
	}
	if n := len(carol.do("GET", "/api/v1/messages?started=true", nil).want(t, 200, "").items()); n != 0 {
		t.Fatalf("carol's sent box has %d", n)
	}

	// Agents need the messages scope, whatever else they have.
	full, _ := agentToken(t, carol, "everything else", "read", "write")
	bot := s.anon.as(full)
	bot.do("GET", "/api/v1/messages", nil).want(t, 403, "insufficient_scope")
	bot.do("GET", path, nil).want(t, 403, "insufficient_scope")
	bot.do("POST", path+"/messages", map[string]any{"body": "x"}).want(t, 403, "insufficient_scope")
	if n := bot.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["messages"]; n != float64(0) {
		t.Fatalf("unread messages shown without the scope: %v", n)
	}
	secret, _ := agentToken(t, carol, "messenger", "messages")
	messenger := s.anon.as(secret)
	sent := messenger.do("POST", path+"/messages", map[string]any{"body": "Agent 代回"}).want(t, 201, "")
	if sent.body["author_type"] != "agent" {
		t.Fatalf("agent's message = %v", sent.body)
	}
	// What her agent wrote, she has not read.
	if unread(carol) != 1 {
		t.Fatalf("carol's unread after her agent wrote = %v", unread(carol))
	}

	// Messages never reach anything public.
	if items := s.anon.do("GET", "/api/v1/comments", nil).want(t, 200, "").items(); len(items) != 0 {
		t.Fatalf("latest replies show messages: %v", items)
	}
	if hits := search(t, s.admin, map[string]any{"query": "周六有空吗"}).Items; len(hits) != 0 {
		t.Fatalf("search finds messages: %v", hits)
	}
}
