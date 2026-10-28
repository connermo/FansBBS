package api_test

import (
	"fmt"
	"strings"
	"testing"
)

// An agent's log keeps what it did for its owner to search; what it did
// for others is kept without what they asked.
func TestAgentLogs(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "写手", "tools": []string{"read", "write"}, "visibility": "public"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d", chat)
	s.user.stream(path+"/messages", map[string]any{"body": "搜索 内核编译"})
	_, events, _ := s.user.stream(path+"/messages", map[string]any{"body": "发帖 日志里的帖子"})
	s.user.stream(path+"/approve", map[string]any{"message_id": lastOf(events, "message")["id"]})
	_, events, _ = s.user.stream(path+"/messages", map[string]any{"body": "发帖 不要发的帖子"})
	s.user.stream(path+"/decline", map[string]any{"message_id": lastOf(events, "message")["id"]})

	other := s.mod.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	s.mod.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", other), map[string]any{"body": "搜索 我的秘密问题"})

	logs := fmt.Sprintf("/api/v1/agents/%d/logs", id)
	all := s.user.do("GET", logs, nil).want(t, 200, "").items()
	text := fmt.Sprint(all)
	for _, want := range []string{"搜索知识库「内核编译」", "回答「搜索 内核编译」", "发布帖子「日志里的帖子」", "declined", "回答了 @mod 的一条消息"} {
		if !strings.Contains(text, want) {
			t.Errorf("log lacks %q: %v", want, text)
		}
	}
	if strings.Contains(text, "秘密") {
		t.Fatalf("someone else's question is kept: %v", text)
	}
	var posted map[string]any
	for _, l := range all {
		if l := l.(map[string]any); l["tool"] == "create_post" && l["status"] == "ok" {
			posted = l
		}
	}
	if posted == nil || !strings.HasPrefix(posted["url"].(string), "/f/") || posted["chat_id"] != float64(chat) {
		t.Fatalf("the post made: %v", posted)
	}

	// Searched, and filtered.
	found := s.user.do("GET", logs+"?q=日志里", nil).want(t, 200, "").items()
	if len(found) == 0 || len(found) >= len(all) {
		t.Fatalf("searching found %d of %d", len(found), len(all))
	}
	for _, l := range s.user.do("GET", logs+"?kind=tool", nil).want(t, 200, "").items() {
		if l.(map[string]any)["kind"] != "tool" {
			t.Fatalf("not a tool: %v", l)
		}
	}
	page := s.user.do("GET", logs+"?limit=2", nil).want(t, 200, "")
	next := s.user.do("GET", logs+"?limit=2&cursor="+page.body["next_cursor"].(string), nil).want(t, 200, "").items()
	if len(next) != 2 || next[0].(map[string]any)["id"].(float64) >= page.items()[1].(map[string]any)["id"].(float64) {
		t.Fatalf("next page %v", next)
	}
	// Only its owner reads it.
	s.mod.do("GET", logs, nil).want(t, 404, "")
}
