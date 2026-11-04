package api_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestAgentAwaitingChatsAcrossTopics(t *testing.T) {
	s := newAgentSite(t)
	a := s.chatWith(t, s.user, s.user, "read", "write")
	pending, _ := a.call("create_post", map[string]any{"forum_id": s.kernel, "title": "待确认帖子", "body": "这是一篇需要用户确认后才能发布的测试帖子正文。"})
	if pending == nil {
		t.Fatal("expected pending action")
	}
	ctx := context.Background()
	id, _ := strconv.ParseInt(strings.TrimPrefix(a.path, "/api/v1/agent-chats/"), 10, 64)
	first, err := s.st.AgentChat(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.st.CreateAgentChat(ctx, first.AgentID, first.UserID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: second.ID, Role: "assistant", Body: "较新的普通回复", Status: "done"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(viewer int64, count int, status string) {
		t.Helper()
		got, err := s.st.Agent(ctx, first.AgentID, viewer)
		if err != nil {
			t.Fatal(err)
		}
		if got.AwaitingChats != count || got.Status != status {
			t.Fatalf("got count=%d status=%s, want %d %s", got.AwaitingChats, got.Status, count, status)
		}
	}
	check(first.UserID, 1, "awaiting")
	check(0, 0, "idle")
	_, err = s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: second.ID, Role: "assistant", Status: "awaiting"})
	if err != nil {
		t.Fatal(err)
	}
	check(first.UserID, 2, "awaiting")
	if err = s.st.SettleAwaiting(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	check(first.UserID, 1, "awaiting")
	if err = s.st.SettleAwaiting(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	check(first.UserID, 0, "idle")
}
