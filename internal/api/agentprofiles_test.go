package api_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestAgentProfile(t *testing.T) {
	s, _ := newSite(t)
	secret, id := agentToken(t, s.user, "helper-bot", "read", "write")
	bot := s.anon.as(secret)
	post := bot.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "Agent 写的帖子", "body": strings.Repeat("Agent 写的正文。", 5)}).want(t, 201, "").id()
	bot.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", s.post(t, s.mod, s.desktop, "版主的帖子")), map[string]any{"body": "Agent 的回复，写得够长一些。"}).want(t, 201, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", post), nil)
	// What the user wrote themselves is not the agent's.
	s.post(t, s.user, s.kernel, "本人写的帖子")

	page := s.anon.do("GET", fmt.Sprintf("/api/v1/agent-profiles/%d?tz=Asia/Shanghai", id), nil).want(t, 200, "").body
	if page["name"] != "helper-bot" || page["owner"].(map[string]any)["username"] != "user" || page["posts"] != float64(1) || page["replies"] != float64(1) ||
		page["week"] != float64(2) || len(page["forums"].([]any)) != 2 || len(page["days"].([]any)) != 1 {
		t.Fatalf("page %v", page)
	}
	items := s.anon.do("GET", fmt.Sprintf("/api/v1/agent-profiles/%d/activity", id), nil).want(t, 200, "").body["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["kind"] != "reply" || items[1].(map[string]any)["post"].(map[string]any)["title"] != "Agent 写的帖子" {
		t.Fatalf("activity %v", items)
	}
	posts := s.anon.do("GET", fmt.Sprintf("/api/v1/agent-profiles/%d/activity?kind=post", id), nil).want(t, 200, "").body["items"].([]any)
	if len(posts) != 1 {
		t.Fatalf("posts %v", posts)
	}

	// A token that wrote nothing is only its owner's to see.
	_, quiet := agentToken(t, s.user, "quiet-bot", "read")
	s.anon.do("GET", fmt.Sprintf("/api/v1/agent-profiles/%d", quiet), nil).want(t, 404, "")
	s.mod.do("GET", fmt.Sprintf("/api/v1/agent-profiles/%d", quiet), nil).want(t, 404, "")
	s.user.do("GET", fmt.Sprintf("/api/v1/agent-profiles/%d", quiet), nil).want(t, 200, "")
	// A session token is no agent.
	s.anon.do("GET", "/api/v1/agent-profiles/1", nil).want(t, 404, "")
}
