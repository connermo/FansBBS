package api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestSiteAgents(t *testing.T) {
	s := newAgentSite(t)
	admin2 := s.anon.as(register(t, s.anon, "admin2"))
	if _, err := s.st.SetUserRole(context.Background(), "admin2", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	inKernel := s.post(t, s.user, s.kernel, "内核版的帖子")
	inDesktop := s.post(t, s.user, s.desktop, "桌面版的帖子")

	// Only administrators make them, on a site model.
	body := map[string]any{"name": "内核版主", "tools": []string{"read", "write", "moderate"}, "site": true, "forum_ids": []int64{s.kernel}}
	s.user.do("POST", "/api/v1/agents", body).want(t, 403, "")
	id := s.agent(t, s.admin, body)
	got := admin2.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, "")
	if got.body["site"] != true || got.body["owner"].(map[string]any)["username"] != "site" || got.body["settings"] == nil {
		t.Fatalf("site agent %v", got.body)
	}
	s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 404, "")

	// Listed apart from administrators' own.
	if items := s.admin.do("GET", "/api/v1/agents?scope=site", nil).want(t, 200, "").body["items"].([]any); len(items) != 1 {
		t.Fatalf("site agents %v", items)
	}
	if items := s.admin.do("GET", "/api/v1/agents", nil).want(t, 200, "").body["items"].([]any); len(items) != 0 {
		t.Fatalf("an administrator's own agents %v", items)
	}
	s.user.do("GET", "/api/v1/agents?scope=site", nil).want(t, 403, "")

	// Any administrator changes it.
	body["description"] = "管内核版"
	admin2.do("PUT", fmt.Sprintf("/api/v1/agents/%d", id), body).want(t, 200, "")

	// It moderates its forums and no others, whoever talks to it.
	chat := admin2.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	c := agentChat{t: t, c: admin2, path: fmt.Sprintf("/api/v1/agent-chats/%d", chat)}
	waiting, _ := c.call("moderate_post", map[string]any{"id": inKernel, "pinned": true})
	c.confirm(waiting)
	if got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", inKernel), nil).want(t, 200, ""); got.body["pinned"] != true {
		t.Fatalf("not pinned in its forum: %v", got.body)
	}
	waiting, _ = c.call("moderate_post", map[string]any{"id": inDesktop, "locked": true})
	if res := c.confirm(waiting); !strings.Contains(res, "error") {
		t.Fatalf("moderated a forum not its own: %s", res)
	}

	// It writes as the site's account.
	waiting, _ = c.call("create_post", map[string]any{"forum_id": s.kernel, "title": "版规更新", "body": strings.Repeat("内核版的版规有了更新。", 4)})
	res := c.confirm(waiting)
	if !strings.Contains(res, "版规更新") {
		t.Fatalf("create gave %s", res)
	}
	posts := s.anon.do("GET", fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel), nil).want(t, 200, "").body["items"].([]any)
	var author map[string]any
	for _, p := range posts {
		if p.(map[string]any)["title"] == "版规更新" {
			author = p.(map[string]any)["author"].(map[string]any)
		}
	}
	if author == nil || author["username"] != "site" || author["display_name"] != "站务" {
		t.Fatalf("written by %v", author)
	}

	// Its tasks run in the site account's chats, which every administrator
	// sees; their own chats stay theirs.
	task := s.admin.do("POST", fmt.Sprintf("/api/v1/agents/%d/tasks", id), map[string]any{
		"name": "巡查", "prompt": "看看内核版有没有新帖", "schedule": "daily", "hour": 9}).want(t, 201, "").id()
	run := s.admin.do("POST", fmt.Sprintf("/api/v1/agent-tasks/%d/run", task), nil).want(t, 202, "")
	taskChat := int64(run.body["chat_id"].(float64))
	seen := func(c client) (task, own bool) {
		for _, x := range c.do("GET", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 200, "").body["items"].([]any) {
			switch int64(x.(map[string]any)["id"].(float64)) {
			case taskChat:
				task = true
			case chat:
				own = true
			}
		}
		return
	}
	if task, own := seen(s.admin); !task || own {
		t.Fatalf("admin sees the task's chat %v, admin2's %v", task, own)
	}
	if task, own := seen(admin2); !task || !own {
		t.Fatalf("admin2 sees the task's chat %v, their own %v", task, own)
	}
	admin2.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", taskChat), nil).want(t, 200, "")
	s.mod.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", taskChat), nil).want(t, 404, "")

	// An administrator's own agent becomes one of the site's.
	mine := s.agent(t, s.admin, map[string]any{"name": "我的助手"})
	admin2.do("POST", fmt.Sprintf("/api/v1/agents/%d/to-site", mine), nil).want(t, 404, "")
	moved := s.admin.do("POST", fmt.Sprintf("/api/v1/agents/%d/to-site", mine), nil).want(t, 200, "")
	if moved.body["site"] != true || moved.body["owner"].(map[string]any)["username"] != "site" {
		t.Fatalf("moved %v", moved.body)
	}
	s.mod.do("POST", fmt.Sprintf("/api/v1/agents/%d/to-site", s.agent(t, s.mod, map[string]any{"name": "版主的"})), nil).want(t, 403, "")

	// The site's account is no member to count.
	for _, u := range s.user.do("GET", "/api/v1/directory", nil).want(t, 200, "").body["items"].([]any) {
		if u.(map[string]any)["username"] == "site" {
			t.Fatal("the site account is in the directory")
		}
	}
}

// Private forums must be validated as the administrator assigning them,
// rather than as an anonymous visitor. Assignment grants no global access.
func TestSiteAgentPrivateForumAssignment(t *testing.T) {
	s := newAgentSite(t)
	group := s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "管理群"}).want(t, 201, "").id()
	g := fmt.Sprintf("group:%d", group)
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/access", s.kernel), perms([]string{g}, []string{g}, []string{g}, []string{g})).want(t, 200, "")
	s.anon.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 404, "not_found")
	body := map[string]any{"name": "管理群版主", "tools": []string{"read", "write", "moderate"}, "site": true, "forum_ids": []int64{s.kernel, s.kernel}}
	s.user.do("POST", "/api/v1/agents", body).want(t, 403, "")
	id := s.agent(t, s.admin, body)
	path := fmt.Sprintf("/api/v1/agents/%d", id)
	got := s.admin.do("GET", path, nil).want(t, 200, "")
	ids := got.body["settings"].(map[string]any)["forum_ids"].([]any)
	if len(ids) != 1 || ids[0] != float64(s.kernel) {
		t.Fatalf("assigned forums: %v", ids)
	}
	body["forum_ids"] = []int64{s.desktop}
	s.admin.do("PUT", path, body).want(t, 200, "")
	body["forum_ids"] = []int64{s.kernel}
	s.admin.do("PUT", path, body).want(t, 200, "")
	body["forum_ids"] = []int64{99999999}
	s.admin.do("PUT", path, body).want(t, 422, "")
	s.user.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 404, "not_found")
}
