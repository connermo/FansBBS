package api_test

import (
	"fmt"
	"testing"
)

// A profile's counts, forums, agents and featured posts cover only what the
// viewer may read; pins replace the most liked; followers hear of new posts.
func TestProfileSummary(t *testing.T) {
	s, _ := newSite(t)
	a := s.post(t, s.user, s.kernel, "一")
	b := s.post(t, s.user, s.kernel, "二")
	c := s.post(t, s.user, s.desktop, "三")
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", a), map[string]any{"body": "回复"}).want(t, 201, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", b), nil).want(t, 200, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", b), nil).want(t, 200, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", c), nil).want(t, 200, "")
	bot, _ := agentToken(t, s.user, "helper-bot", "read", "write")
	s.post(t, s.user.as(bot), s.kernel, "Agent 写的")
	// A new token under the same name is the same agent.
	again, _ := agentToken(t, s.user, "helper-bot", "read", "write")
	s.user.as(again).do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", a), map[string]any{"body": "Agent 回复"}).want(t, 201, "")

	sum := s.anon.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body
	if sum["posts"] != float64(4) || sum["replies"] != float64(2) || sum["likes_received"] != float64(3) || sum["last_active_at"] == nil {
		t.Fatalf("summary = %v", sum)
	}
	forums := sum["forums"].([]any)
	if len(forums) != 2 || forums[0].(map[string]any)["forum_id"] != float64(s.kernel) || forums[0].(map[string]any)["count"] != float64(5) {
		t.Fatalf("forums = %v", forums)
	}
	agents := sum["agents"].([]any)
	if a := agents[0].(map[string]any); len(agents) != 1 || a["name"] != "helper-bot" || a["posts"] != float64(1) || a["replies"] != float64(1) {
		t.Fatalf("agents = %v", agents)
	}
	titles := func(sum map[string]any) string {
		var out []string
		for _, p := range sum["featured"].([]any) {
			m := p.(map[string]any)
			out = append(out, fmt.Sprintf("%v:%v", m["title"], m["pinned"]))
		}
		return fmt.Sprint(out)
	}
	if got := titles(sum); got != "[二:false 三:false]" {
		t.Fatalf("featured by likes = %s", got)
	}

	// The desktop forum closed to all but staff: its post leaves the counts.
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/access", s.desktop), perms(nil, nil, nil, nil)).want(t, 200, "")
	sum = s.anon.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body
	if sum["posts"] != float64(3) || sum["likes_received"] != float64(2) || len(sum["forums"].([]any)) != 1 || titles(sum) != "[二:false]" {
		t.Fatalf("summary without the closed forum = %v", sum)
	}
	if sum = s.mod.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body; sum["posts"] != float64(4) {
		t.Fatalf("summary for staff = %v", sum)
	}

	// Pins come first, in order, and only one's own listed posts.
	other := s.post(t, s.mod, s.kernel, "别人的")
	s.user.do("PUT", "/api/v1/me/pins", map[string]any{"post_ids": []int64{other}}).want(t, 422, "bad_pin")
	s.user.do("PUT", "/api/v1/me/pins", map[string]any{"post_ids": []int64{a, b, c, a}}).want(t, 422, "")
	s.user.do("PUT", "/api/v1/me/pins", map[string]any{"post_ids": []int64{c, a}}).want(t, 200, "")
	if got := s.user.do("GET", "/api/v1/me/pins", nil).want(t, 200, "").body["post_ids"]; fmt.Sprint(got) != fmt.Sprintf("[%d %d]", c, a) {
		t.Fatalf("pins = %v", got)
	}
	if got := titles(s.mod.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body); got != "[三:true 一:true]" {
		t.Fatalf("featured with pins = %s", got)
	}
	if got := titles(s.anon.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body); got != "[一:true]" {
		t.Fatalf("featured with a pin out of sight = %s", got)
	}
	s.user.do("PUT", "/api/v1/me/pins", map[string]any{"post_ids": []int64{}}).want(t, 200, "")
	if got := titles(s.anon.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body); got != "[二:false]" {
		t.Fatalf("featured after unpinning = %s", got)
	}

	// Calendar: one day with everything written today.
	days := s.anon.do("GET", "/api/v1/users/user/calendar?tz=Asia/Shanghai", nil).want(t, 200, "").body["days"].([]any)
	if len(days) != 1 || days[0].(map[string]any)["count"] != float64(5) {
		t.Fatalf("calendar = %v", days)
	}
	s.anon.do("GET", "/api/v1/users/user/calendar?tz=Mars/Base", nil).want(t, 422, "unknown_time_zone")
	s.anon.do("GET", "/api/v1/users/nobody/summary", nil).want(t, 404, "")
}

func TestFollow(t *testing.T) {
	s, _ := newSite(t)
	s.anon.do("PUT", "/api/v1/users/user/follow", nil).want(t, 401, "")
	s.user.do("PUT", "/api/v1/users/user/follow", nil).want(t, 422, "self_follow")
	s.user.do("PUT", "/api/v1/users/nobody/follow", nil).want(t, 404, "")
	s.mod.do("PUT", "/api/v1/users/user/follow", nil).want(t, 200, "")
	s.mod.do("PUT", "/api/v1/users/user/follow", nil).want(t, 200, "")
	s.admin.do("PUT", "/api/v1/users/user/follow", nil).want(t, 200, "")

	sum := s.mod.do("GET", "/api/v1/users/user/summary", nil).want(t, 200, "").body
	if sum["followers"] != float64(2) || sum["following"] != float64(0) || sum["followed"] != true {
		t.Fatalf("summary for a follower = %v", sum)
	}
	if sum := s.user.do("GET", "/api/v1/users/mod/summary", nil).want(t, 200, "").body; sum["following"] != float64(1) || sum["followed"] != false {
		t.Fatalf("follower's summary = %v", sum)
	}
	var names []string
	for _, item := range s.anon.do("GET", "/api/v1/users/user/followers", nil).want(t, 200, "").items() {
		names = append(names, item.(map[string]any)["username"].(string))
	}
	if fmt.Sprint(names) != "[admin mod]" {
		t.Fatalf("followers = %v", names)
	}
	if got := s.anon.do("GET", "/api/v1/users/mod/following", nil).want(t, 200, "").items(); len(got) != 1 {
		t.Fatalf("following = %v", got)
	}

	// A new post tells the followers who may read it: the desktop forum is
	// for a group that has the user in it.
	group := s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "桌面组"}).want(t, 201, "").id()
	s.admin.do("PUT", fmt.Sprintf("/api/v1/groups/%d/members/user", group), nil).want(t, 204, "")
	g := []string{fmt.Sprintf("group:%d", group)}
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/access", s.desktop), perms(g, g, g, g)).want(t, 200, "")
	s.mod.do("DELETE", "/api/v1/users/user/follow", nil).want(t, 200, "")
	s.admin.do("PUT", "/api/v1/users/user/follow", nil).want(t, 200, "")
	other := s.anon.as(register(t, s.anon, "carol"))
	other.do("PUT", "/api/v1/users/user/follow", nil).want(t, 200, "")
	s.post(t, s.user, s.kernel, "公开的新帖")
	s.post(t, s.user, s.desktop, "组里的新帖")
	kinds := func(c client) []string {
		var out []string
		for _, item := range c.do("GET", "/api/v1/me/notifications", nil).want(t, 200, "").items() {
			m := item.(map[string]any)
			out = append(out, fmt.Sprintf("%v:%v", m["kind"], m["title"]))
		}
		return out
	}
	if got := kinds(other); fmt.Sprint(got) != "[following:公开的新帖]" {
		t.Fatalf("follower's notifications = %v", got)
	}
	if got := kinds(s.mod); len(got) != 0 {
		t.Fatalf("after unfollowing: %v", got)
	}
	if got := kinds(s.admin); fmt.Sprint(got) != "[following:组里的新帖 following:公开的新帖]" {
		t.Fatalf("staff follower's notifications = %v", got)
	}

	// The posts of whom one follows, in forums one may read.
	s.post(t, s.mod, s.kernel, "没人关注的人的帖子")
	following := func(c client) []string {
		var out []string
		for _, item := range c.do("GET", "/api/v1/posts?following=true", nil).want(t, 200, "").items() {
			out = append(out, item.(map[string]any)["title"].(string))
		}
		return out
	}
	if got := following(other); fmt.Sprint(got) != "[公开的新帖]" {
		t.Fatalf("followed posts = %v", got)
	}
	if got := following(s.mod); len(got) != 0 {
		t.Fatalf("followed posts after unfollowing = %v", got)
	}
	s.anon.do("GET", "/api/v1/posts?following=true", nil).want(t, 401, "")
}

func TestActivityKindsAndLikes(t *testing.T) {
	s, _ := newSite(t)
	a := s.post(t, s.user, s.kernel, "一")
	b := s.post(t, s.user, s.kernel, "二")
	r := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", a), map[string]any{"body": "回复"}).want(t, 201, "").id()
	s.admin.do("PUT", fmt.Sprintf("/api/v1/comments/%d/like", r), nil).want(t, 200, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/comments/%d/like", r), nil).want(t, 200, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", b), nil).want(t, 200, "")
	list := func(query string) string {
		var out []string
		cursor := ""
		for i := 0; i < 5; i++ {
			page := s.anon.do("GET", "/api/v1/users/user/activity?limit=1&"+query+"&cursor="+cursor, nil).want(t, 200, "")
			for _, item := range page.items() {
				m := item.(map[string]any)
				out = append(out, fmt.Sprintf("%v:%v:%v", m["kind"], m["post"].(map[string]any)["title"], m["like_count"]))
			}
			if cursor, _ = page.body["next_cursor"].(string); cursor == "" {
				break
			}
		}
		return fmt.Sprint(out)
	}
	if got := list("kind=reply"); got != "[reply:一:2]" {
		t.Fatalf("replies = %s", got)
	}
	if got := list("kind=post"); got != "[post:二:1 post:一:0]" {
		t.Fatalf("posts = %s", got)
	}
	if got := list("order=likes"); got != "[reply:一:2 post:二:1]" {
		t.Fatalf("most liked = %s", got)
	}
}

func TestProfileLinks(t *testing.T) {
	s, _ := newSite(t)
	s.user.do("PATCH", "/api/v1/me", map[string]any{"website": "javascript:alert(1)"}).want(t, 422, "invalid_website")
	s.user.do("PATCH", "/api/v1/me", map[string]any{"github": "bad name"}).want(t, 422, "")
	me := s.user.do("PATCH", "/api/v1/me", map[string]any{"website": " https://example.com/me ", "github": "torvalds", "location": " 上海 "}).want(t, 200, "").body
	if me["website"] != "https://example.com/me" || me["github"] != "torvalds" || me["location"] != "上海" {
		t.Fatalf("me = %v", me)
	}
	p := s.anon.do("GET", "/api/v1/users/user", nil).want(t, 200, "").body
	if p["website"] != "https://example.com/me" || p["github"] != "torvalds" || p["location"] != "上海" {
		t.Fatalf("profile = %v", p)
	}
	if e := s.anon.do("GET", "/api/v1/directory?q=user", nil).want(t, 200, "").items()[0].(map[string]any); e["website"] != nil {
		t.Fatalf("directory entry carries links: %v", e)
	}
	s.user.do("PATCH", "/api/v1/me", map[string]any{"website": ""}).want(t, 200, "")
}
