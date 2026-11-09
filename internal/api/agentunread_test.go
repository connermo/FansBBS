package api_test

import (
	"context"
	"fmt"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestAgentUnreadIsPerReaderAndReadCursor(t *testing.T) {
	s := newAgentSite(t)
	aid := s.agent(t, s.user, map[string]any{"name": "未读助手", "visibility": "public"})
	owner, err := s.st.UserByName(context.Background(), "user")
	if err != nil {
		t.Fatal(err)
	}
	chat, err := s.st.CreateAgentChat(context.Background(), aid, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/agents/%d", aid)
	unread := func(c client) bool { t.Helper(); return c.do("GET", path, nil).want(t, 200, "").body["unread"].(bool) }
	if unread(s.user) {
		t.Fatal("idle agent is unread")
	}
	add := func(role, status string) *store.AgentMessage {
		t.Helper()
		m, err := s.st.AddAgentMessage(context.Background(), store.AgentMessage{ChatID: chat.ID, Role: role, Status: status, Body: "测试消息"})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	add("user", "done")
	add("assistant", "streaming")
	if unread(s.user) {
		t.Fatal("user or unfinished message marked unread")
	}
	first := add("assistant", "done")
	if !unread(s.user) {
		t.Fatal("background assistant message is not unread")
	}
	if unread(s.admin) {
		t.Fatal("another person's public conversation leaked unread state")
	}
	readPath := fmt.Sprintf("/api/v1/agent-chats/%d/read", chat.ID)
	s.admin.do("POST", readPath, map[string]any{"message_id": first.ID}).want(t, 404, "not_found")
	s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat.ID), nil).want(t, 200, "")
	if !unread(s.user) {
		t.Fatal("fetching history incorrectly marked it read")
	}
	second := add("assistant", "done")
	s.user.do("POST", readPath, map[string]any{"message_id": first.ID}).want(t, 204, "")
	if !unread(s.user) {
		t.Fatal("concurrent new answer was marked read")
	}
	s.user.do("POST", readPath, map[string]any{"message_id": second.ID}).want(t, 204, "")
	if unread(s.user) {
		t.Fatal("still unread after reading")
	}
	s.user.do("POST", readPath, map[string]any{"message_id": first.ID}).want(t, 204, "")
	if unread(s.user) {
		t.Fatal("cursor moved backwards")
	}
}

func TestSiteAgentUnreadIndependentAdministrators(t *testing.T) {
	s := newAgentSite(t)
	if _, err := s.st.SetUserRole(context.Background(), "mod", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	aid := s.admin.do("POST", "/api/v1/agents", map[string]any{"name": "站务未读", "site": true, "model_id": s.model}).want(t, 201, "").id()
	owner, err := s.st.SiteUser(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := s.st.CreateAgentChat(context.Background(), aid, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.st.AddAgentMessage(context.Background(), store.AgentMessage{ChatID: chat.ID, Role: "assistant", Body: "共享任务有新消息"})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/agents/%d", aid)
	for _, c := range []client{s.admin, s.mod} {
		if !c.do("GET", path, nil).want(t, 200, "").body["unread"].(bool) {
			t.Fatal("admin not notified")
		}
	}
	s.admin.do("POST", fmt.Sprintf("/api/v1/agent-chats/%d/read", chat.ID), map[string]any{"message_id": m.ID}).want(t, 204, "")
	if s.admin.do("GET", path, nil).want(t, 200, "").body["unread"].(bool) {
		t.Fatal("admin still unread")
	}
	if !s.mod.do("GET", path, nil).want(t, 200, "").body["unread"].(bool) {
		t.Fatal("one administrator cleared another's unread state")
	}
}
