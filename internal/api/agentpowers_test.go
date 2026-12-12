package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// agentChat is one chat with an agent, to have it call tools.
type agentChat struct {
	t    *testing.T
	c    client
	path string
}

func (s agentSite) chatWith(t *testing.T, c client, owner client, tools ...string) agentChat {
	t.Helper()
	id := s.agent(t, owner, map[string]any{"name": "助手", "tools": tools, "visibility": "public"})
	chat := c.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	return agentChat{t: t, c: c, path: fmt.Sprintf("/api/v1/agent-chats/%d", chat)}
}

// call asks for the tool; it gives the message that waits to be confirmed,
// or nil if the tool ran at once, and the last tool result.
func (a agentChat) call(tool string, args map[string]any) (waiting map[string]any, result string) {
	a.t.Helper()
	raw, _ := json.Marshal(args)
	_, events, _ := a.c.stream(a.path+"/messages", map[string]any{"body": "调用 " + tool + " " + string(raw)})
	return a.outcome(events)
}

func (a agentChat) outcome(events []sseEvent) (waiting map[string]any, result string) {
	for _, e := range events {
		if e.Type == "message" && e.Data["role"] == "tool" {
			result = e.Data["body"].(string)
		}
	}
	if m := lastOf(events, "message"); m != nil && m["status"] == "awaiting" {
		waiting = m
	}
	return waiting, result
}

// confirm approves what waits and gives the tool's result.
func (a agentChat) confirm(waiting map[string]any) string {
	a.t.Helper()
	if waiting == nil {
		a.t.Fatal("nothing waits to be confirmed")
	}
	_, events, _ := a.c.stream(a.path+"/approve", map[string]any{"message_id": waiting["id"]})
	_, result := a.outcome(events)
	return result
}

func (a agentChat) offered(s agentSite, tool string) bool {
	reqs := s.fake.Requests()
	for _, t := range reqs[len(reqs)-1].Tools {
		if t.Function.Name == tool {
			return true
		}
	}
	return false
}

func TestAgentEditsOwn(t *testing.T) {
	s := newAgentSite(t)
	post := s.post(t, s.user, s.kernel, "原来的标题")
	comment := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "原来的回复"}).want(t, 201, "").id()

	// Editing what one wrote, each change after confirming it.
	edit := s.chatWith(t, s.user, s.user, "read", "edit")
	waiting, _ := edit.call("update_post", map[string]any{"id": post, "title": "改过的标题"})
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, ""); got.body["title"] != "原来的标题" {
		t.Fatal("changed before confirming")
	}
	if res := edit.confirm(waiting); !strings.Contains(res, "改过的标题") {
		t.Fatalf("update gave %s", res)
	}
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, ""); got.body["title"] != "改过的标题" {
		t.Fatalf("post %v", got.body)
	}
	waiting, _ = edit.call("update_comment", map[string]any{"id": comment, "body": "改过的回复"})
	edit.confirm(waiting)
	waiting, _ = edit.call("delete_comment", map[string]any{"id": comment})
	if res := edit.confirm(waiting); !strings.Contains(res, `"done":true`) {
		t.Fatalf("delete gave %s", res)
	}
	// Not someone else's, and not state, which is for moderators.
	other := s.post(t, s.mod, s.kernel, "版主的帖子")
	waiting, _ = edit.call("delete_post", map[string]any{"id": other})
	if res := edit.confirm(waiting); !strings.Contains(res, "error") {
		t.Fatalf("deleted another's: %s", res)
	}
	if edit.call("moderate_post", map[string]any{"id": post, "pinned": true}); edit.offered(s, "moderate_post") {
		t.Fatal("moderation offered without it turned on")
	}

}

func TestAgentUpdatesOwnAgentPostWithoutConfirmation(t *testing.T) {
	s := newAgentSite(t)
	humanPost := s.post(t, s.user, s.kernel, "人类发的帖子")

	// Agent 1 creates its own post (still requires confirmation to publish).
	a1ID := s.agent(t, s.user, map[string]any{"name": "资讯助手", "tools": []string{"read", "write", "edit"}})
	chat1ID := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", a1ID), nil).want(t, 201, "").id()
	chat1 := agentChat{t: t, c: s.user, path: fmt.Sprintf("/api/v1/agent-chats/%d", chat1ID)}

	waiting, _ := chat1.call("create_post", map[string]any{
		"forum_id": s.kernel,
		"title":    "Agent 自发帖",
		"body":     "这是一篇由 Agent 自己发布的测试正文，长度超过二十个字以通过检查。",
	})
	res := chat1.confirm(waiting)
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(res), &created); err != nil || created.ID == 0 {
		t.Fatalf("create_post result: %s", res)
	}

	// Updating its own post in ordinary chat runs immediately without confirmation.
	waiting, res = chat1.call("update_post", map[string]any{"id": created.ID, "title": "Agent 自发帖（已更新）"})
	if waiting != nil {
		t.Fatalf("updating agent's own post asked for confirmation: %v", waiting)
	}
	if !strings.Contains(res, "Agent 自发帖（已更新）") {
		t.Fatalf("update_post result: %s", res)
	}
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", created.ID), nil).want(t, 200, ""); got.body["title"] != "Agent 自发帖（已更新）" {
		t.Fatalf("post not updated: %v", got.body)
	}

	// Updating a human-authored post by the same owner still requires confirmation.
	waiting, _ = chat1.call("update_post", map[string]any{"id": humanPost, "title": "试图直接改人类帖子"})
	if waiting == nil {
		t.Fatal("updating owner's human post skipped confirmation")
	}
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", humanPost), nil).want(t, 200, ""); got.body["title"] != "人类发的帖子" {
		t.Fatalf("human post changed before confirming: %v", got.body)
	}

	// Another agent of the same owner still requires confirmation to edit Agent 1's post.
	chat2 := s.chatWith(t, s.user, s.user, "read", "edit")
	waiting, _ = chat2.call("update_post", map[string]any{"id": created.ID, "title": "别的 Agent 改的标题"})
	if waiting == nil {
		t.Fatal("another agent updating Agent 1's post skipped confirmation")
	}
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", created.ID), nil).want(t, 200, ""); got.body["title"] != "Agent 自发帖（已更新）" {
		t.Fatalf("post changed by another agent before confirming: %v", got.body)
	}

	// Scheduled task (even without auto_approve) also skips confirmation for the agent's own post.
	taskArgs, _ := json.Marshal(map[string]any{"id": created.ID, "title": "定时任务自动更新的标题"})
	tasksPath := fmt.Sprintf("/api/v1/agents/%d/tasks", a1ID)
	taskID := s.user.do("POST", tasksPath, map[string]any{
		"name":         "自动更新榜单",
		"prompt":       "调用 update_post " + string(taskArgs),
		"schedule":     "daily",
		"hour":         8,
		"enabled":      true,
		"auto_approve": false,
	}).want(t, 201, "").id()
	s.user.do("POST", fmt.Sprintf("/api/v1/agent-tasks/%d/run", taskID), nil).want(t, 202, "")
	var lastStatus any
	for range 120 {
		it := s.user.do("GET", tasksPath, nil).want(t, 200, "").items()[0].(map[string]any)
		if st, ok := it["last_status"].(string); ok && st != "" {
			lastStatus = st
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if lastStatus != "done" {
		t.Fatalf("scheduled update_post on own post status = %v, want done", lastStatus)
	}
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", created.ID), nil).want(t, 200, ""); got.body["title"] != "定时任务自动更新的标题" {
		t.Fatalf("scheduled task did not update own post: %v", got.body)
	}
}

func TestAgentModerates(t *testing.T) {
	s := newAgentSite(t)
	post := s.post(t, s.user, s.kernel, "原来的标题")
	other := s.post(t, s.mod, s.kernel, "版主的帖子")

	// Moderating, where the owner moderates.
	mod := s.chatWith(t, s.mod, s.mod, "read", "moderate")
	waiting, _ := mod.call("moderate_post", map[string]any{"id": post, "pinned": true, "forum_id": s.desktop})
	mod.confirm(waiting)
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, ""); got.body["pinned"] != true || got.body["forum_id"] != float64(s.desktop) {
		t.Fatalf("post %v", got.body)
	}
	// Someone who moderates nothing is refused, though the tool is there.
	userMod := s.chatWith(t, s.user, s.user, "moderate")
	waiting, _ = userMod.call("moderate_post", map[string]any{"id": other, "locked": true})
	if res := userMod.confirm(waiting); !strings.Contains(res, "error") {
		t.Fatalf("moderated without being a moderator: %s", res)
	}

}

func TestAgentMessagesAndForums(t *testing.T) {
	s := newAgentSite(t)

	// Private messages: reading runs at once, sending waits.
	s.mod.do("POST", "/api/v1/messages", map[string]any{"title": "你好", "body": "私下说一句", "usernames": []string{"user"}}).want(t, 201, "")
	dm := s.chatWith(t, s.user, s.user, "messages")
	waiting, res := dm.call("list_messages", map[string]any{})
	if waiting != nil || !strings.Contains(res, "你好") {
		t.Fatalf("list gave %v %s", waiting, res)
	}
	waiting, _ = dm.call("send_message", map[string]any{"title": "回信", "body": "收到", "usernames": []string{"mod"}})
	if res := dm.confirm(waiting); !strings.Contains(res, "conversation_id") {
		t.Fatalf("send gave %s", res)
	}

	// Forums, for an administrator only.
	admin := s.chatWith(t, s.admin, s.admin, "read", "admin")
	waiting, _ = admin.call("create_forum", map[string]any{"name": "AI 新闻", "slug": "ai-news", "icon": "newspaper"})
	if res := admin.confirm(waiting); !strings.Contains(res, `"slug":"ai-news"`) {
		t.Fatalf("create gave %s", res)
	}
	waiting, _ = admin.call("update_forum", map[string]any{"id": s.kernel, "description": "内核的一切"})
	admin.confirm(waiting)
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 200, ""); got.body["description"] != "内核的一切" {
		t.Fatalf("forum %v", got.body)
	}
	waiting, _ = admin.call("create_forum", map[string]any{"name": "坏", "slug": "Bad Slug"})
	if res := admin.confirm(waiting); !strings.Contains(res, "slug") || !strings.Contains(res, "error") {
		t.Fatalf("bad slug gave %s", res)
	}
	notAdmin := s.chatWith(t, s.user, s.user, "read", "admin")
	if notAdmin.call("create_forum", map[string]any{"name": "x", "slug": "x"}); notAdmin.offered(s, "create_forum") {
		t.Fatal("forums offered to someone not an administrator")
	}

}

func TestAgentPowersOwnerOnly(t *testing.T) {
	s := newAgentSite(t)

	// None of it for someone else chatting with a public agent.
	visitor := s.chatWith(t, s.mod, s.user, "read", "write", "edit", "moderate", "messages")
	visitor.call("list_messages", map[string]any{})
	for _, tool := range []string{"create_post", "update_post", "moderate_post", "list_messages", "send_message"} {
		if visitor.offered(s, tool) {
			t.Errorf("%s offered to a visitor", tool)
		}
	}

	// External tokens cannot be given the admin scope.
	s.admin.do("POST", "/api/v1/tokens", map[string]any{"name": "外部", "kind": "agent", "scopes": []string{"read", "admin"}}).want(t, 422, "")
}

func TestAgentCreatesForumGroup(t *testing.T) {
	s := newAgentSite(t)
	admin := s.chatWith(t, s.admin, s.admin, "read", "admin")
	waiting, _ := admin.call("create_forum_group", map[string]any{"name": " AI 专区 ", "position": 3})
	before := s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	if len(before.body["groups"].([]any)) != 0 {
		t.Fatal("created before approval")
	}
	result := admin.confirm(waiting)
	if !strings.Contains(result, `"name":"AI 专区"`) || !strings.Contains(result, `"position":3`) {
		t.Fatalf("create group: %s", result)
	}
	after := s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	if len(after.body["groups"].([]any)) != 1 {
		t.Fatal("group not created")
	}
	_, listed := admin.call("list_forums", map[string]any{})
	if !strings.Contains(listed, `"groups"`) || !strings.Contains(listed, "AI 专区") {
		t.Fatalf("missing groups in list: %s", listed)
	}
	for _, name := range []string{"AI 专区", " ", strings.Repeat("组", 51)} {
		waiting, _ = admin.call("create_forum_group", map[string]any{"name": name})
		if result := admin.confirm(waiting); !strings.Contains(result, "error") {
			t.Fatalf("invalid group created: %s", result)
		}
	}
	for _, tc := range []struct {
		name          string
		caller, owner client
		tools         []string
	}{
		{"user", s.user, s.user, []string{"read", "admin"}},
		{"moderator", s.mod, s.mod, []string{"read", "admin"}},
		{"permission off", s.admin, s.admin, []string{"read"}},
		{"visitor", s.user, s.admin, []string{"read", "admin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat := s.chatWith(t, tc.caller, tc.owner, tc.tools...)
			chat.call("create_forum_group", map[string]any{"name": "unauthorized"})
			if chat.offered(s, "create_forum_group") {
				t.Fatal("group creation offered without permission")
			}
		})
	}
}
