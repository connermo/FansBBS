package api_test

import (
	"context"
	"fmt"
	"git.cocotask.com/connermo/fansbbs/internal/store"
	"net/url"
	"testing"
)

func TestSearchAuthorsTagsAndTodoRelatedFields(t *testing.T) {
	s, st := newSite(t)
	// Resolve IDs rather than depending on registration order.
	u, err := st.UserByName(context.Background(), "user")
	if err != nil {
		t.Fatal(err)
	}
	name := "独特昵称小林"
	if _, err = st.UpdateProfile(context.Background(), u.ID, store.ProfilePatch{DisplayName: &name}); err != nil {
		t.Fatal(err)
	}
	s.admin.do("POST", "/api/v1/tags", map[string]any{"name": "专属搜索标签", "description": "主题检索说明"}).want(t, 201, "")
	post := s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "不含作者或标签的文章", "body": piPost, "tags": []string{"专属搜索标签"}}).want(t, 201, "").id()
	waitKBStatus(t, s.user, post, "indexed")
	for _, q := range []string{name, "@user", "#专属搜索标签", "主题检索说明"} {
		if !search(t, s.user, map[string]any{"query": q, "all": true}).has(post) {
			t.Fatalf("post missing for %q", q)
		}
	}
	r := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "安排任务", "assignee": "user", "body": "整理独特资料", "requirements": "提交独特成果", "post_id": post}).want(t, 201, "")
	id := r.body["todo"].(map[string]any)["id"]
	for _, q := range []string{name, "@user", "admin", "独特资料", "独特成果", "#专属搜索标签", "小林 成果"} {
		items := s.user.do("GET", "/api/v1/me/todos?q="+url.QueryEscape(q), nil).want(t, 200, "").items()
		if len(items) != 1 || items[0].(map[string]any)["id"] != id {
			t.Fatalf("todo missing for %q: %v", q, items)
		}
	}
	other := s.anon.as(register(t, s.anon, "othersearch"))
	if len(other.do("GET", fmt.Sprintf("/api/v1/me/todos?forum_id=%d&q=小林", s.kernel), nil).want(t, 200, "").items()) != 0 {
		t.Fatal("search leaked another user's task")
	}
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 204, "")
	if search(t, s.user, map[string]any{"query": name, "all": true}).has(post) {
		t.Fatal("deleted post searchable by author")
	}
	if len(s.user.do("GET", "/api/v1/me/todos?q="+url.QueryEscape("专属搜索标签"), nil).want(t, 200, "").items()) != 0 {
		t.Fatal("deleted linked post leaked search tags")
	}
}
