package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestAgentSelectiveConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		selected []string
		omit     bool
		want     int
	}{
		{name: "one selected", selected: []string{"write-1"}, want: 1},
		{name: "explicitly empty", selected: []string{}, want: 0},
		{name: "all selected", selected: []string{"write-1", "write-2"}, want: 2},
		{name: "legacy approval", omit: true, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newAgentSite(t)
			chat := s.chatWith(t, s.user, s.user, "read", "write")
			waiting, _ := chat.call("create_post", map[string]any{"forum_id": s.kernel, "title": "第一项待确认", "body": "第一项待确认动作的帖子正文，只有选择它才可以发布。"})
			if waiting == nil {
				t.Fatal("no pending confirmation")
			}
			chatID, _ := strconv.ParseInt(strings.TrimPrefix(chat.path, "/api/v1/agent-chats/"), 10, 64)
			ctx := context.Background()
			message, err := s.st.LatestAgentMessage(ctx, chatID)
			if err != nil {
				t.Fatal(err)
			}
			makeCall := func(id, name string, args any) llm.ToolCall {
				raw, _ := json.Marshal(args)
				return llm.ToolCall{ID: id, Type: "function", Function: llm.FunctionCall{Name: name, Arguments: string(raw)}}
			}
			// Model turns may mix reads already completed with several pending writes.
			message.ToolCalls, _ = json.Marshal([]llm.ToolCall{
				makeCall("read-done", "list_forums", map[string]any{}),
				makeCall("write-1", "create_post", map[string]any{"forum_id": s.kernel, "title": "第一项待确认", "body": "第一项待确认动作的帖子正文，只有选择它才可以发布。"}),
				makeCall("write-2", "create_post", map[string]any{"forum_id": s.kernel, "title": "第二项待确认", "body": "第二项独立动作的帖子正文，不选择时必须取消发布。"}),
			})
			if err := s.st.SaveAgentMessage(ctx, message); err != nil {
				t.Fatal(err)
			}
			if _, err := s.st.AddAgentMessage(ctx, store.AgentMessage{ChatID: chatID, Role: "tool", ToolCallID: "read-done", ToolName: "list_forums", Body: `{"items":[]}`, Status: "done"}); err != nil {
				t.Fatal(err)
			}
			for _, ids := range [][]string{{"unknown"}, {"write-1", "write-1"}, {"read-done"}} {
				status, _, _ := s.user.stream(chat.path+"/approve", map[string]any{"message_id": message.ID, "tool_call_ids": ids})
				if status != 400 {
					t.Fatalf("invalid selection %v accepted: %d", ids, status)
				}
			}
			body := map[string]any{"message_id": message.ID}
			if !tc.omit {
				body["tool_call_ids"] = tc.selected
			}
			status, events, problem := s.user.stream(chat.path+"/approve", body)
			if status != 200 || problem != nil {
				t.Fatalf("confirm: %d %v", status, problem)
			}
			decisions := map[string]string{}
			for _, event := range events {
				if event.Type == "message" && event.Data["role"] == "tool" {
					decisions[event.Data["tool_call_id"].(string)] = event.Data["body"].(string)
				}
			}
			for _, id := range []string{"write-1", "write-2"} {
				wantSelected := tc.omit
				for _, selected := range tc.selected {
					if selected == id {
						wantSelected = true
					}
				}
				if got := decisions[id]; got == "" || strings.Contains(got, `"declined"`) == wantSelected || strings.Contains(got, `"error"`) {
					t.Fatalf("wrong decision for %s: %s", id, got)
				}
			}
			if _, ok := decisions["read-done"]; ok {
				t.Fatal("completed read ran again")
			}
			posts := s.user.do("GET", fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel), nil).want(t, 200, "").items()
			if len(posts) != tc.want {
				t.Fatalf("published %d posts; want %d", len(posts), tc.want)
			}
			if status, _, _ := s.user.stream(chat.path+"/approve", body); status != 409 {
				t.Fatalf("confirmation replay returned %d", status)
			}
		})
	}
}
