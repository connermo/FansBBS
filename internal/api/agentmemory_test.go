package api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestAgentCrossChatMemory(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "记忆助手", "visibility": "public"})
	base := fmt.Sprintf("/api/v1/agents/%d", id)
	memory := base + "/memory"
	chat := s.user.do("POST", base+"/chats", nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat)
	if code, _, _ := s.user.stream(path, map[string]any{"body": "记忆测试偏好：我喜欢简洁的中文回答，正在研究内核调度。"}); code != 200 {
		t.Fatal(code)
	}
	var m map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m = s.user.do("GET", memory, nil).want(t, 200, "").body
		if len(m["items"].([]any)) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(m["items"].([]any)) != 2 {
		t.Fatalf("memory not extracted: %v", m)
	}
	checkPrompt := func(c client, editor bool, wantLong, wantShort bool) {
		t.Helper()
		next := c.do("POST", base+"/chats", nil).want(t, 201, "").id()
		suffix := ""
		if editor {
			suffix = "?editor=1"
		}
		if code, _, _ := c.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages%s", next, suffix), map[string]any{"body": "你好"}); code != 200 {
			t.Fatal(code)
		}
		reqs := s.fake.Requests()
		sys := reqs[len(reqs)-1].Messages[0].Content
		if strings.Contains(sys, "用户偏好简洁的中文回答") != wantLong || strings.Contains(sys, "正在研究内核调度") != wantShort {
			t.Fatalf("unexpected memory in prompt: %s", sys)
		}
	}
	checkPrompt(s.user, false, true, true)
	checkPrompt(s.user, true, true, false)
	other := s.anon.as(register(t, s.anon, "other"))
	if got := other.do("GET", memory, nil).want(t, 200, "").body; len(got["items"].([]any)) != 0 {
		t.Fatal("memory leaked")
	}
	checkPrompt(other, false, false, false)
	m = s.user.do("GET", memory, nil).want(t, 200, "").body
	m = s.user.do("PATCH", memory, map[string]any{"action": "toggle", "revision": m["revision"], "enabled": false}).want(t, 200, "").body
	checkPrompt(s.user, false, false, false)
	s.user.do("PATCH", memory, map[string]any{"action": "clear", "revision": m["revision"]}).want(t, 200, "")
	if got := s.user.do("GET", memory, nil).want(t, 200, "").body; len(got["items"].([]any)) != 0 {
		t.Fatal("clear failed")
	}
	s.anon.do("GET", memory, nil).want(t, 401, "")
}

func TestAgentMemoryEditsAndStaleExtraction(t *testing.T) {
	s := newAgentSite(t)
	ctx := context.Background()
	id := s.agent(t, s.user, map[string]any{"name": "私有助手"})
	base := fmt.Sprintf("/api/v1/agents/%d", id)
	chatID := s.user.do("POST", base+"/chats", nil).want(t, 201, "").id()
	chat, err := s.st.AgentChat(ctx, chatID)
	if err != nil {
		t.Fatal(err)
	}
	path := base + "/memory"
	m := s.user.do("PATCH", path, map[string]any{"action": "save", "revision": 0, "kind": "long", "text": "偏好详细回答"}).want(t, 200, "").body
	old, err := s.st.AgentMemory(ctx, id, chat.UserID)
	if err != nil {
		t.Fatal(err)
	}
	// An in-flight extractor cannot restore a memory after a manual clear.
	s.user.do("PATCH", path, map[string]any{"action": "clear", "revision": m["revision"]}).want(t, 200, "")
	if ok, err := s.st.SaveAgentMemory(ctx, id, chat.UserID, old, 0, 0); err != nil || ok {
		t.Fatalf("stale write accepted: %v %v", ok, err)
	}
	s.user.do("PATCH", path, map[string]any{"action": "save", "revision": 0, "kind": "long", "text": "过时修改"}).want(t, 409, "memory_changed")
	s.user.do("PATCH", path, map[string]any{"action": "save", "revision": 2, "kind": "long", "text": "API key: sk-test-secret-value"}).want(t, 422, "")
	other := s.anon.as(register(t, s.anon, "other"))
	other.do("GET", path, nil).want(t, 404, "")
	// A deleted source conversation cannot publish an extraction in flight.
	message, err := s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: chatID, Role: "assistant", Body: "旧回复", Status: "done"})
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := s.st.AgentMemory(ctx, id, chat.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.st.DeleteAgentChat(ctx, chatID); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.st.SaveAgentMemory(ctx, id, chat.UserID, fresh, chatID, message.ID); err != nil || ok {
		t.Fatalf("deleted source accepted: %v %v", ok, err)
	}
	// Expired short-term entries are no longer recalled or shown.
	current, err := s.st.AgentMemory(ctx, id, chat.UserID)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	current.Items = []store.AgentMemoryItem{{ID: "old", Kind: "short", Text: "已过期进展", ExpiresAt: &past}}
	if ok, err := s.st.SaveAgentMemory(ctx, id, chat.UserID, current, 0, 0); err != nil || !ok {
		t.Fatal(err)
	}
	got, err := s.st.AgentMemory(ctx, id, chat.UserID)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("expired entries: %v %v", got, err)
	}
}
