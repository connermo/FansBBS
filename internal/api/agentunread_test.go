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
		if listedAgentChat(t, c, aid, chat.ID)["unread"] != true {
			t.Fatal("shared topic not marked unread")
		}
	}
	s.admin.do("POST", fmt.Sprintf("/api/v1/agent-chats/%d/read", chat.ID), map[string]any{"message_id": m.ID}).want(t, 204, "")
	if s.admin.do("GET", path, nil).want(t, 200, "").body["unread"].(bool) {
		t.Fatal("admin still unread")
	}
	if !s.mod.do("GET", path, nil).want(t, 200, "").body["unread"].(bool) {
		t.Fatal("one administrator cleared another's unread state")
	}
	if listedAgentChat(t, s.admin, aid, chat.ID)["unread"] != false || listedAgentChat(t, s.mod, aid, chat.ID)["unread"] != true {
		t.Fatal("shared topic read states are not independent")
	}

}

func listedAgentChat(t *testing.T, c client, agentID, chatID int64) map[string]any {
	t.Helper()
	items := c.do("GET", fmt.Sprintf("/api/v1/agents/%d/chats", agentID), nil).want(t, 200, "").items()
	for _, item := range items {
		row := item.(map[string]any)
		if int64(row["id"].(float64)) == chatID {
			return row
		}
	}
	t.Fatalf("chat %d not listed: %v", chatID, items)
	return nil
}

func TestAgentChatListUnreadAndExecutionState(t *testing.T) {
	s := newAgentSite(t)
	ctx := context.Background()
	aid := s.agent(t, s.user, map[string]any{"name": "话题状态", "visibility": "public"})
	owner, err := s.st.UserByName(ctx, "user")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.st.CreateAgentChat(ctx, aid, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.st.CreateAgentChat(ctx, aid, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	check := func(chatID int64, status string, unread bool, received int64) {
		t.Helper()
		row := listedAgentChat(t, s.user, aid, chatID)
		if row["status"] != status || row["unread"] != unread || int64(row["last_received_id"].(float64)) != received {
			t.Fatalf("chat state: %v", row)
		}
	}
	check(first.ID, "idle", false, 0)
	if ok, err := s.st.ClaimAgentChat(ctx, first.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	m, err := s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: first.ID, Role: "assistant", Status: "streaming", Body: "正在回答"})
	if err != nil {
		t.Fatal(err)
	}
	check(first.ID, "running", false, 0)
	m.Status = "done"
	if err = s.st.SaveAgentMessage(ctx, m); err != nil {
		t.Fatal(err)
	}
	if err = s.st.ReleaseAgentChat(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	check(first.ID, "idle", true, m.ID)
	check(second.ID, "idle", false, 0)
	if items := s.admin.do("GET", fmt.Sprintf("/api/v1/agents/%d/chats", aid), nil).want(t, 200, "").items(); len(items) != 0 {
		t.Fatal("another user's chats leaked", items)
	}
	read := func(id int64) {
		t.Helper()
		s.user.do("POST", fmt.Sprintf("/api/v1/agent-chats/%d/read", first.ID), map[string]any{"message_id": id}).want(t, 204, "")
	}
	read(m.ID)
	check(first.ID, "idle", false, m.ID)
	pending, err := s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: first.ID, Role: "assistant", Status: "awaiting", Body: "等你确认"})
	if err != nil {
		t.Fatal(err)
	}
	check(first.ID, "awaiting", true, pending.ID)
	read(pending.ID)
	check(first.ID, "awaiting", false, pending.ID)
	failed, err := s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: first.ID, Role: "assistant", Status: "error", Error: "模型连接失败"})
	if err != nil {
		t.Fatal(err)
	}
	check(first.ID, "error", true, failed.ID)
	read(pending.ID)
	check(first.ID, "error", true, failed.ID)
	read(failed.ID)
	check(first.ID, "error", false, failed.ID)
	stopped, err := s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: first.ID, Role: "assistant", Status: "stopped", Body: "已生成的部分"})
	if err != nil {
		t.Fatal(err)
	}
	check(first.ID, "stopped", true, stopped.ID)
}
