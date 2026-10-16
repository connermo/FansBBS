package api_test

import (
	"fmt"
	"strings"
	"testing"
)

// A forum's home counts it with its sub-forums, as far as the viewer may
// read them; the site's counts every forum they may read.
func TestForumSummary(t *testing.T) {
	s, _ := newSite(t)
	sub := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "drivers", "name": "驱动", "parent_id": s.kernel}).want(t, 201, "").id()
	s.mod.do("POST", "/api/v1/tags", map[string]any{"name": "rust"}).want(t, 201, "")
	a := s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "一", "body": "正文", "tags": []string{"rust"}}).
		want(t, 201, "").id()
	b := s.post(t, s.mod, sub, "二")
	s.post(t, s.user, s.desktop, "三")
	s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", a), map[string]any{"body": "回复"}).want(t, 201, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", b), nil).want(t, 200, "")
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", a), map[string]any{"pinned": true}).want(t, 200, "")
	bot, _ := agentToken(t, s.user, "helper-bot", "read", "write")
	s.post(t, s.user.as(bot), s.kernel, "Agent 写的")
	s.user.do("PUT", fmt.Sprintf("/api/v1/forums/%d/watch", s.kernel), map[string]any{"level": "watching"}).want(t, 204, "")

	path := fmt.Sprintf("/api/v1/forums/%d/summary", s.kernel)
	sum := s.anon.do("GET", path, nil).want(t, 200, "").body
	if sum["posts"] != float64(3) || sum["replies"] != float64(1) || sum["posts_this_week"] != float64(3) ||
		sum["watchers"] != float64(1) || sum["last_active_at"] == nil {
		t.Fatalf("summary = %v", sum)
	}
	field := func(list any, key string) string {
		var out []string
		for _, item := range list.([]any) {
			out = append(out, fmt.Sprint(item.(map[string]any)[key]))
		}
		return strings.Join(out, ",")
	}
	if got := field(sum["pinned"], "title"); got != "一" {
		t.Fatalf("pinned = %s", got)
	}
	if got := field(sum["hot"], "title"); got != "二,一" {
		t.Fatalf("hot = %s", got)
	}
	if got := field(sum["forums"], "id"); got != fmt.Sprint(sub) {
		t.Fatalf("sub-forums = %s", got)
	}
	// The user wrote two of their own, and their agent one; the moderator
	// a post and a reply.
	if got := field(sum["people"], "username") + " " + field(sum["people"], "count"); got != "mod,user 2,1" {
		t.Fatalf("people = %s", got)
	}
	if got := field(sum["agents"], "name"); got != "helper-bot" {
		t.Fatalf("agents = %s", got)
	}
	if got := field(sum["tags"], "name"); got != "rust" {
		t.Fatalf("tags = %s", got)
	}
	if len(sum["newcomers"].([]any)) != 0 {
		t.Fatalf("a forum has no newcomers: %v", sum["newcomers"])
	}

	// The sub-forum closed to all but staff leaves the counts.
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/access", sub), perms(nil, nil, nil, nil)).want(t, 200, "")
	sum = s.anon.do("GET", path, nil).want(t, 200, "").body
	if sum["posts"] != float64(2) || len(sum["forums"].([]any)) != 0 || field(sum["hot"], "title") != "一" {
		t.Fatalf("summary without the closed sub-forum = %v", sum)
	}
	s.anon.do("GET", fmt.Sprintf("/api/v1/forums/%d/summary", sub), nil).want(t, 404, "")
	s.anon.do("GET", fmt.Sprintf("/api/v1/forums/%d/calendar?tz=Asia/Shanghai", sub), nil).want(t, 404, "")

	days := s.anon.do("GET", path[:len(path)-len("summary")]+"calendar?tz=Asia/Shanghai", nil).want(t, 200, "").body["days"].([]any)
	if len(days) != 1 || days[0].(map[string]any)["count"] != float64(3) {
		t.Fatalf("calendar = %v", days)
	}
	s.anon.do("GET", path[:len(path)-len("summary")]+"calendar?tz=Mars/Base", nil).want(t, 422, "unknown_time_zone")

	// The site counts every forum the viewer may read, and the newest
	// members.
	site := s.anon.do("GET", "/api/v1/site/summary", nil).want(t, 200, "").body
	if site["posts"] != float64(3) || site["watchers"] != float64(3) || len(site["newcomers"].([]any)) != 3 {
		t.Fatalf("site summary = %v", site)
	}
	if got := field(site["forums"], "id"); got != fmt.Sprintf("%d,%d", s.kernel, s.desktop) {
		t.Fatalf("site forums = %s", got)
	}
	if site = s.mod.do("GET", "/api/v1/site/summary", nil).want(t, 200, "").body; site["posts"] != float64(4) {
		t.Fatalf("site summary for staff = %v", site)
	}
	if days := s.anon.do("GET", "/api/v1/site/calendar?tz=UTC", nil).want(t, 200, "").body["days"].([]any); len(days) != 1 {
		t.Fatalf("site calendar = %v", days)
	}
}

// A forum's moderators write its rules; administrators the site's.
func TestForumAbout(t *testing.T) {
	s, _ := newSite(t)
	carol := s.anon.as(register(t, s.anon, "carol"))
	sub := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "drivers", "name": "驱动", "parent_id": s.kernel}).want(t, 201, "").id()
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/moderators", s.kernel), map[string]any{"usernames": []string{"carol"}}).want(t, 200, "")

	about := func(id int64) string {
		return fmt.Sprint(s.anon.do("GET", fmt.Sprintf("/api/v1/forums/%d/summary", id), nil).want(t, 200, "").body["about"])
	}
	set := func(c client, id int64, text string) response {
		return c.do("PUT", fmt.Sprintf("/api/v1/forums/%d/about", id), map[string]any{"about": text})
	}
	set(s.user, s.kernel, "我说了算").want(t, 403, "")
	set(s.anon, s.kernel, "我说了算").want(t, 401, "")
	set(carol, s.desktop, "别处").want(t, 403, "")
	set(carol, s.kernel, "## 版规\n\n友善交流。").want(t, 200, "")
	set(carol, sub, "驱动版规").want(t, 200, "")
	set(s.mod, s.desktop, "桌面版规").want(t, 200, "")
	set(carol, 999, "无").want(t, 404, "")
	set(carol, s.kernel, strings.Repeat("长", 10001)).want(t, 422, "")
	if about(s.kernel) != "## 版规\n\n友善交流。" || about(sub) != "驱动版规" || about(s.desktop) != "桌面版规" {
		t.Fatalf("about = %q %q %q", about(s.kernel), about(sub), about(s.desktop))
	}
	// An agent writes them only with the scope to moderate.
	tok, _ := agentToken(t, carol, "bot", "read", "write")
	set(carol.as(tok), s.kernel, "Agent 写的").want(t, 403, "")

	s.mod.do("PUT", "/api/v1/site/about", map[string]any{"about": "站规"}).want(t, 403, "")
	s.admin.do("PUT", "/api/v1/site/about", map[string]any{"about": "站规"}).want(t, 200, "")
	if got := s.anon.do("GET", "/api/v1/site/summary", nil).want(t, 200, "").body["about"]; got != "站规" {
		t.Fatalf("site about = %v", got)
	}
}
