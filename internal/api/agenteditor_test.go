package api_test

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestAgentEditorDraftDoesNotPublish(t *testing.T) {
	s := newAgentSite(t)
	chat := s.chatWith(t, s.user, s.user, "read", "write", "edit")
	postID := s.post(t, s.user, s.kernel, "原有文章")
	for _, tool := range []string{"create_post", "update_post"} {
		fields := map[string]any{"id": postID, "forum_id": s.kernel, "title": "编辑器中的草稿", "body": "这段内容只应该填入编辑器，不能发布或者修改线上帖子。", "tags": []string{"草稿"}}
		raw, _ := json.Marshal(fields)
		status, events, problem := s.user.stream(chat.path+"/messages?editor=1", map[string]any{"body": "调用 " + tool + " " + string(raw)})
		if status != 200 || problem != nil {
			t.Fatalf("stream: %d %v", status, problem)
		}
		found := false
		for _, e := range events {
			if e.Type == "editor_draft" {
				found = true
				if e.Data["title"] != fields["title"] || e.Data["body"] != fields["body"] {
					t.Fatalf("draft: %v", e.Data)
				}
			}
			if e.Type == "message" && e.Data["status"] == "awaiting" {
				t.Fatal("editor draft asked to publish")
			}
		}
		if !found {
			t.Fatalf("missing draft: %v", events)
		}
		if len(s.anon.do("GET", "/api/v1/posts", nil).want(t, 200, "").items()) != 1 {
			t.Fatal("published from editor")
		}
		if s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", postID), nil).want(t, 200, "").body["title"] != "原有文章" {
			t.Fatal("updated published post from editor")
		}
	}
	// Ordinary chats still require confirmation.
	waiting, _ := chat.call("create_post", map[string]any{"forum_id": s.kernel, "title": "普通聊天", "body": "普通聊天仍然需要用户确认后才发布内容。"})
	if waiting == nil {
		t.Fatal("ordinary chat no longer asks for confirmation")
	}
}
