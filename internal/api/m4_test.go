package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// site is a server with an administrator, a moderator, a member and two forums.
type site struct {
	anon, admin, mod, user client
	kernel, desktop        int64
}

func newSite(t *testing.T) (site, *store.Store) {
	t.Helper()
	srv, st := newTestServer(t, api.Config{})
	s := site{anon: client{t: t, base: srv.URL}}
	s.admin = s.anon.as(register(t, s.anon, "admin"))
	s.mod = s.anon.as(register(t, s.anon, "mod"))
	s.user = s.anon.as(register(t, s.anon, "user"))
	for name, role := range map[string]string{"admin": store.RoleAdmin, "mod": store.RoleModerator} {
		if _, err := st.SetUserRole(context.Background(), name, role); err != nil {
			t.Fatal(err)
		}
	}
	s.kernel = s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	s.desktop = s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "desktop", "name": "桌面技术"}).want(t, 201, "").id()
	return s, st
}

func (s site) post(t *testing.T, c client, forum int64, title string) int64 {
	t.Helper()
	return c.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": "正文"}).want(t, 201, "").id()
}

// pages walks a list to its end and returns the IDs in order.
func pages(t *testing.T, c client, path string) []int64 {
	t.Helper()
	var ids []int64
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	cursor := ""
	for i := 0; i < 20; i++ {
		r := c.do("GET", path+sep+"limit=2&cursor="+cursor, nil).want(t, 200, "")
		for _, item := range r.items() {
			ids = append(ids, int64(item.(map[string]any)["id"].(float64)))
		}
		next, _ := r.body["next_cursor"].(string)
		if next == "" {
			return ids
		}
		cursor = next
	}
	t.Fatalf("%s: pagination does not end", path)
	return nil
}

func sameIDs(a, b []int64) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func TestSortingAndModeration(t *testing.T) {
	s, _ := newSite(t)
	var p [6]int64
	for i := 1; i <= 5; i++ {
		p[i] = s.post(t, s.user, s.kernel, fmt.Sprintf("帖子 %d", i))
	}
	other := s.post(t, s.mod, s.desktop, "桌面帖")

	forum := fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)
	if got, want := pages(t, s.anon, forum), []int64{p[5], p[4], p[3], p[2], p[1]}; !sameIDs(got, want) {
		t.Errorf("newest = %v, want %v", got, want)
	}

	// A reply moves a post to the front of "active"; likes and replies make it hot.
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", p[2]), map[string]any{"body": "回复"}).want(t, 201, "")
	s.user.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", p[1]), nil).want(t, 200, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", p[1]), nil).want(t, 200, "")
	if got, want := pages(t, s.anon, forum+"?sort=active"), []int64{p[2], p[5], p[4], p[3], p[1]}; !sameIDs(got, want) {
		t.Errorf("active = %v, want %v", got, want)
	}
	if got, want := pages(t, s.anon, forum+"?sort=hot"), []int64{p[1], p[2], p[5], p[4], p[3]}; !sameIDs(got, want) {
		t.Errorf("hot = %v, want %v", got, want)
	}
	if got, want := pages(t, s.anon, "/api/v1/posts?author=mod"), []int64{other}; !sameIDs(got, want) {
		t.Errorf("by author = %v, want %v", got, want)
	}
	// A cursor does not carry over to a differently sorted list.
	first := s.anon.do("GET", forum+"?limit=2", nil).want(t, 200, "")
	s.anon.do("GET", forum+"?sort=active&cursor="+first.body["next_cursor"].(string), nil).want(t, 400, "invalid_cursor")

	// Only moderators pin, feature and move; doing so is not an edit.
	path := fmt.Sprintf("/api/v1/posts/%d", p[3])
	s.user.do("PATCH", path, map[string]any{"pinned": true}).want(t, 403, "forbidden")
	pinned := s.mod.do("PATCH", path, map[string]any{"pinned": true, "featured": true}).want(t, 200, "")
	if pinned.body["pinned"] != true || pinned.body["featured"] != true || pinned.body["updated_at"] != pinned.body["created_at"] {
		t.Errorf("after pinning: %v", pinned.body)
	}
	if got, want := pages(t, s.anon, forum), []int64{p[3], p[5], p[4], p[2], p[1]}; !sameIDs(got, want) {
		t.Errorf("newest with a pinned post = %v, want %v", got, want)
	}
	if got, want := pages(t, s.anon, forum+"?sort=active"), []int64{p[3], p[2], p[5], p[4], p[1]}; !sameIDs(got, want) {
		t.Errorf("active with a pinned post = %v, want %v", got, want)
	}
	// Pinning matters inside the forum only.
	if got := pages(t, s.anon, "/api/v1/posts"); got[0] != other {
		t.Errorf("all forums = %v, want the newest post first", got)
	}

	s.mod.do("PATCH", path, map[string]any{"forum_id": 999}).want(t, 404, "not_found")
	moved := s.mod.do("PATCH", path, map[string]any{"forum_id": s.desktop}).want(t, 200, "")
	if moved.body["forum_id"] != float64(s.desktop) {
		t.Errorf("moved post is in forum %v", moved.body["forum_id"])
	}
	if got := pages(t, s.anon, forum); len(got) != 4 {
		t.Errorf("kernel forum has %d posts after a move, want 4", len(got))
	}

	// A forum with posts cannot be deleted; an empty one can, and its slug is free again.
	desktop := fmt.Sprintf("/api/v1/forums/%d", s.desktop)
	s.mod.do("DELETE", desktop, nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", desktop, nil).want(t, 409, "forum_not_empty")
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", other), nil).want(t, 204, "")
	s.mod.do("DELETE", path, nil).want(t, 204, "")
	s.admin.do("DELETE", desktop, nil).want(t, 204, "")
	s.anon.do("GET", desktop, nil).want(t, 404, "not_found")
	if n := len(s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("%d forums after deleting one, want 1", n)
	}
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.desktop, "title": "t", "body": "b"}).want(t, 404, "not_found")
	s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "desktop", "name": "桌面"}).want(t, 201, "")
}

func TestLikesBookmarksUnread(t *testing.T) {
	s, _ := newSite(t)
	old := s.post(t, s.mod, s.kernel, "注册前的旧帖")
	reader := s.anon.as(register(t, s.anon, "reader"))
	a := s.post(t, s.mod, s.kernel, "帖子 A")
	b := s.post(t, s.mod, s.desktop, "帖子 B")
	postPath := func(id int64) string { return fmt.Sprintf("/api/v1/posts/%d", id) }
	viewer := func(c client, id int64) map[string]any {
		t.Helper()
		v, _ := c.do("GET", postPath(id), nil).want(t, 200, "").body["viewer"].(map[string]any)
		return v
	}

	if v := viewer(s.anon, a); v != nil {
		t.Errorf("anonymous viewer = %v, want none", v)
	}
	if v := viewer(reader, a); v["liked"] != false || v["bookmarked"] != false || v["unread"] != true {
		t.Errorf("fresh viewer = %v", v)
	}
	// The author has read their own post; posts older than the account are not unread.
	if v := viewer(s.mod, a); v["unread"] != false {
		t.Errorf("author's own post is unread: %v", v)
	}
	if v := viewer(reader, old); v["unread"] != false {
		t.Errorf("a post older than the account is unread: %v", v)
	}

	// Likes: repeating either direction changes nothing.
	s.anon.do("PUT", postPath(a)+"/like", nil).want(t, 401, "unauthorized")
	for i := 0; i < 2; i++ {
		if r := reader.do("PUT", postPath(a)+"/like", nil).want(t, 200, ""); r.body["like_count"] != float64(1) || r.body["liked"] != true {
			t.Fatalf("like = %v", r.body)
		}
	}
	if r := s.user.do("PUT", postPath(a)+"/like", nil).want(t, 200, ""); r.body["like_count"] != float64(2) {
		t.Fatalf("second user's like = %v", r.body)
	}
	for i := 0; i < 2; i++ {
		if r := reader.do("DELETE", postPath(a)+"/like", nil).want(t, 200, ""); r.body["like_count"] != float64(1) {
			t.Fatalf("unlike = %v", r.body)
		}
	}
	reader.do("PUT", postPath(999)+"/like", nil).want(t, 404, "not_found")

	// Bookmarks, most recent first.
	reader.do("PUT", postPath(a)+"/bookmark", nil).want(t, 204, "")
	reader.do("PUT", postPath(b)+"/bookmark", nil).want(t, 204, "")
	reader.do("PUT", postPath(a)+"/bookmark", nil).want(t, 204, "")
	if got, want := pages(t, reader, "/api/v1/me/bookmarks"), []int64{b, a}; !sameIDs(got, want) {
		t.Errorf("bookmarks = %v, want %v", got, want)
	}
	if v := viewer(reader, a); v["bookmarked"] != true {
		t.Errorf("viewer after bookmarking = %v", v)
	}
	reader.do("DELETE", postPath(a)+"/bookmark", nil).want(t, 204, "")
	if got := pages(t, reader, "/api/v1/me/bookmarks"); !sameIDs(got, []int64{b}) {
		t.Errorf("bookmarks after removing one = %v", got)
	}
	if got := pages(t, s.user, "/api/v1/me/bookmarks"); len(got) != 0 {
		t.Errorf("another user's bookmarks = %v", got)
	}

	// Unread counts follow reading and new replies.
	unread := func(c client) (total float64, perForum map[int64]float64) {
		t.Helper()
		r := c.do("GET", "/api/v1/me/unread", nil).want(t, 200, "")
		perForum = map[int64]float64{}
		for _, f := range r.body["forums"].([]any) {
			m := f.(map[string]any)
			perForum[int64(m["forum_id"].(float64))] = m["count"].(float64)
		}
		return r.body["total"].(float64), perForum
	}
	if total, per := unread(reader); total != 2 || per[s.kernel] != 1 || per[s.desktop] != 1 {
		t.Errorf("unread = %v %v, want one in each forum", total, per)
	}
	reader.do("POST", postPath(a)+"/read", nil).want(t, 204, "")
	if total, per := unread(reader); total != 1 || per[s.kernel] != 0 {
		t.Errorf("unread after reading A = %v %v", total, per)
	}
	listed := reader.do("GET", fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel), nil).want(t, 200, "").items()
	if v := listed[0].(map[string]any)["viewer"].(map[string]any); v["unread"] != false {
		t.Errorf("list shows a read post as unread: %v", v)
	}
	s.mod.do("POST", postPath(a)+"/comments", map[string]any{"body": "新回复"}).want(t, 201, "")
	if total, _ := unread(reader); total != 2 {
		t.Errorf("unread after a new reply = %v, want 2", total)
	}
	// Replying yourself does not make the post unread for you.
	reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "我也回复"}).want(t, 201, "")
	if v := viewer(reader, a); v["unread"] != false {
		t.Errorf("post is unread right after replying to it: %v", v)
	}
	reader.do("POST", "/api/v1/me/read-all", map[string]any{"forum_id": s.kernel}).want(t, 204, "")
	if total, _ := unread(reader); total != 1 {
		t.Errorf("unread after read-all in another forum = %v, want 1", total)
	}
	reader.do("POST", "/api/v1/me/read-all", map[string]any{}).want(t, 204, "")
	if total, _ := unread(reader); total != 0 {
		t.Errorf("unread after read-all = %v", total)
	}

	// What a user's agent writes is still unread for the user: they have not
	// seen it.
	secret, _ := agentToken(t, reader, "bot", "read", "write")
	bot := s.anon.as(secret)
	byBot := s.post(t, bot, s.kernel, "Agent 代发的帖子")
	if v := viewer(reader, byBot); v["unread"] != true {
		t.Errorf("a post by the user's agent is already read: %v", v)
	}
	reader.do("POST", postPath(byBot)+"/read", nil).want(t, 204, "")
	bot.do("POST", postPath(byBot)+"/comments", map[string]any{"body": "Agent 的回复"}).want(t, 201, "")
	if v := viewer(reader, byBot); v["unread"] != true {
		t.Errorf("a reply by the user's agent left the post read: %v", v)
	}
	reader.do("POST", "/api/v1/me/read-all", map[string]any{}).want(t, 204, "")

	// Comment likes and quoted replies.
	first := s.user.do("POST", postPath(a)+"/comments", map[string]any{"body": "被引用的回复，内容比较长。"}).want(t, 201, "").id()
	elsewhere := s.user.do("POST", postPath(b)+"/comments", map[string]any{"body": "另一帖的回复"}).want(t, 201, "").id()
	reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "x", "quote_id": elsewhere}).want(t, 422, "invalid_quote")
	quoting := reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "同意", "quote_id": first}).want(t, 201, "")
	quote := quoting.body["quote"].(map[string]any)
	if quote["id"] != float64(first) || quote["author"] != "user" || quote["excerpt"] != "被引用的回复，内容比较长。" {
		t.Errorf("quote = %v", quote)
	}
	if r := reader.do("PUT", fmt.Sprintf("/api/v1/comments/%d/like", first), nil).want(t, 200, ""); r.body["like_count"] != float64(1) {
		t.Errorf("comment like = %v", r.body)
	}
	comments := reader.do("GET", postPath(a)+"/comments", nil).want(t, 200, "").items()
	for _, item := range comments {
		c := item.(map[string]any)
		if liked := c["viewer"].(map[string]any)["liked"]; liked != (c["id"] == float64(first)) {
			t.Errorf("comment %v: liked = %v", c["id"], liked)
		}
	}
	// A deleted comment stays quoted, without its text.
	s.user.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", first), nil).want(t, 204, "")
	comments = s.anon.do("GET", postPath(a)+"/comments", nil).want(t, 200, "").items()
	last := comments[len(comments)-1].(map[string]any)["quote"].(map[string]any)
	if last["deleted"] != true || last["excerpt"] != "" {
		t.Errorf("quote of a deleted comment = %v", last)
	}
}

func TestReportsUsersAndMute(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.user, s.kernel, "可疑的帖子")
	comment := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "可疑的回复"}).want(t, 201, "").id()

	// Reports.
	s.anon.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "广告"}).want(t, 401, "unauthorized")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"reason": "广告"}).want(t, 422, "validation_failed")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "comment_id": comment, "reason": "广告"}).want(t, 422, "validation_failed")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"post_id": 999, "reason": "广告"}).want(t, 404, "not_found")
	r1 := s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "广告"}).want(t, 201, "")
	if again := s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "还是广告"}).want(t, 201, ""); again.id() != r1.id() {
		t.Errorf("a repeated report got ID %d, want the open one %d", again.id(), r1.id())
	}
	r2 := s.admin.do("POST", "/api/v1/reports", map[string]any{"comment_id": comment, "reason": "人身攻击"}).want(t, 201, "")
	if r2.body["excerpt"] != "可疑的回复" || r2.body["post_id"] != float64(post) || r2.body["title"] != "可疑的帖子" {
		t.Errorf("comment report = %v", r2.body)
	}
	s.user.do("GET", "/api/v1/reports", nil).want(t, 403, "forbidden")
	if n := len(s.mod.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()); n != 2 {
		t.Errorf("%d open reports, want 2", n)
	}
	s.user.do("PATCH", fmt.Sprintf("/api/v1/reports/%d", r1.id()), map[string]any{"status": "dismissed"}).want(t, 403, "forbidden")
	closed := s.mod.do("PATCH", fmt.Sprintf("/api/v1/reports/%d", r1.id()), map[string]any{"status": "dismissed"}).want(t, 200, "")
	if closed.body["status"] != "dismissed" || closed.body["resolved_at"] == nil {
		t.Errorf("closed report = %v", closed.body)
	}
	if n := len(s.mod.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("%d open reports after closing one, want 1", n)
	}
	if n := len(s.mod.do("GET", "/api/v1/reports?status=all", nil).want(t, 200, "").items()); n != 2 {
		t.Errorf("%d reports in all, want 2", n)
	}
	// The moderator deletes the comment; the report shows that.
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", comment), nil).want(t, 204, "")
	open := s.mod.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()[0].(map[string]any)
	if open["removed"] != true {
		t.Errorf("report on deleted content = %v", open)
	}

	// Profiles.
	me := s.user.do("PATCH", "/api/v1/me", map[string]any{"display_name": " 小明 ", "bio": "写内核的"}).want(t, 200, "")
	if me.body["display_name"] != "小明" || me.body["bio"] != "写内核的" {
		t.Errorf("updated profile = %v", me.body)
	}
	s.user.do("PATCH", "/api/v1/me", map[string]any{"display_name": "  "}).want(t, 422, "validation_failed")
	profile := s.anon.do("GET", "/api/v1/users/USER", nil).want(t, 200, "")
	if profile.body["display_name"] != "小明" || profile.body["bio"] != "写内核的" || profile.body["email"] != nil {
		t.Errorf("public profile = %v", profile.body)
	}
	s.anon.do("GET", "/api/v1/users/nobody", nil).want(t, 404, "not_found")

	// User administration.
	s.mod.do("GET", "/api/v1/users", nil).want(t, 403, "forbidden")
	if n := len(s.admin.do("GET", "/api/v1/users", nil).want(t, 200, "").items()); n != 3 {
		t.Errorf("%d users, want 3", n)
	}
	found := s.admin.do("GET", "/api/v1/users?q=小明", nil).want(t, 200, "").items()
	if len(found) != 1 || found[0].(map[string]any)["username"] != "user" {
		t.Fatalf("search by display name = %v", found)
	}
	userID := int64(found[0].(map[string]any)["id"].(float64))
	adminID := int64(s.admin.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	userPath := fmt.Sprintf("/api/v1/users/%d", userID)
	s.mod.do("PATCH", userPath, map[string]any{"role": "moderator"}).want(t, 403, "forbidden")
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/users/%d", adminID), map[string]any{"role": "user"}).want(t, 422, "own_role")
	s.admin.do("PATCH", "/api/v1/users/999", map[string]any{"role": "user"}).want(t, 404, "not_found")
	if r := s.admin.do("PATCH", userPath, map[string]any{"role": "moderator"}).want(t, 200, ""); r.body["role"] != "moderator" {
		t.Errorf("promoted user = %v", r.body)
	}
	s.user.do("GET", "/api/v1/reports", nil).want(t, 200, "")
	s.admin.do("PATCH", userPath, map[string]any{"role": "user"}).want(t, 200, "")

	// A muted user can read but not write, and neither can their agent.
	bot, _ := agentToken(t, s.user, "bot", "read", "write")
	muted := s.admin.do("PATCH", userPath, map[string]any{"mute_days": 3}).want(t, 200, "")
	if muted.body["muted_until"] == nil {
		t.Fatalf("muted user = %v", muted.body)
	}
	newPost := map[string]any{"forum_id": s.kernel, "title": "t", "body": "b"}
	s.user.do("POST", "/api/v1/posts", newPost).want(t, 403, "muted")
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "b"}).want(t, 403, "muted")
	s.anon.as(bot).do("POST", "/api/v1/posts", newPost).want(t, 403, "muted")
	s.user.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "")
	if r := s.admin.do("PATCH", userPath, map[string]any{"mute_days": 0}).want(t, 200, ""); r.body["muted_until"] != nil {
		t.Errorf("unmuted user = %v", r.body)
	}
	s.user.do("POST", "/api/v1/posts", newPost).want(t, 201, "")
}

func TestAuditLog(t *testing.T) {
	s, _ := newSite(t)
	bot, botID := agentToken(t, s.user, "helper-bot", "read")
	agent := s.anon.as(bot)

	agent.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	agent.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": "b"}).want(t, 403, "insufficient_scope")
	s.user.do("GET", "/api/v1/forums", nil).want(t, 200, "") // sessions of people are not logged

	calls := fmt.Sprintf("/api/v1/tokens/%d/calls", botID)
	var entries []any
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if entries = s.user.do("GET", calls, nil).want(t, 200, "").items(); len(entries) >= 2 {
			break
		}
	}
	if len(entries) != 2 {
		t.Fatalf("audit entries = %v, want 2", entries)
	}
	newest, oldest := entries[0].(map[string]any), entries[1].(map[string]any)
	if newest["action"] != "create-post" || newest["status"] != float64(403) || oldest["action"] != "list-forums" ||
		oldest["status"] != float64(200) || oldest["token_name"] != "helper-bot" || oldest["owner"] != "user" {
		t.Errorf("audit entries = %v", entries)
	}

	// Another user cannot see them; administrators see everything.
	if n := len(s.mod.do("GET", calls, nil).want(t, 200, "").items()); n != 0 {
		t.Errorf("another user sees %d calls of a token that is not theirs", n)
	}
	agent.do("GET", calls, nil).want(t, 403, "session_required")
	s.mod.do("GET", "/api/v1/admin/audit", nil).want(t, 403, "forbidden")
	if n := len(s.admin.do("GET", fmt.Sprintf("/api/v1/admin/audit?token_id=%d", botID), nil).want(t, 200, "").items()); n < 2 {
		t.Errorf("administrator sees %d audit entries, want at least 2", n)
	}

	// Administrators can revoke anyone's agent token.
	tokens := s.admin.do("GET", "/api/v1/admin/tokens", nil).want(t, 200, "").items()
	if len(tokens) != 1 || tokens[0].(map[string]any)["owner"].(map[string]any)["username"] != "user" {
		t.Fatalf("all agent tokens = %v", tokens)
	}
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/admin/tokens/%d", botID), nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/admin/tokens/%d", botID), nil).want(t, 204, "")
	agent.do("GET", "/api/v1/forums", nil).want(t, 401, "unauthorized")
}

// stream reads Server-Sent Events off a connection.
type stream struct {
	events chan store.Event
	cancel context.CancelFunc
}

func openStream(t *testing.T, base, query, lastEventID string) *stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/v1/events"+query, nil)
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("event stream: status %d, type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	st := &stream{events: make(chan store.Event, 32), cancel: cancel}
	go func() {
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			if data, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
				var e store.Event
				if json.Unmarshal([]byte(data), &e) == nil {
					st.events <- e
				}
			}
		}
	}()
	t.Cleanup(cancel)
	return st
}

func (st *stream) next(t *testing.T) store.Event {
	t.Helper()
	select {
	case e := <-st.events:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5s")
		return store.Event{}
	}
}

func (st *stream) quiet(t *testing.T) {
	t.Helper()
	select {
	case e := <-st.events:
		t.Fatalf("unexpected event %+v", e)
	case <-time.After(time.Second):
	}
}

func TestEventStream(t *testing.T) {
	s, _ := newSite(t)
	before := s.post(t, s.user, s.kernel, "连接之前的帖子")
	time.Sleep(time.Second) // let the hub pass it

	all := openStream(t, s.anon.base, "", "")
	desktopOnly := openStream(t, s.anon.base, fmt.Sprintf("?forum_id=%d", s.desktop), "")

	post := s.post(t, s.user, s.kernel, "新帖")
	e1 := all.next(t)
	if e1.Type != "post.created" || e1.PostID != post || e1.ForumID != s.kernel {
		t.Fatalf("first event = %+v", e1)
	}
	comment := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "回复"}).want(t, 201, "").id()
	if e := all.next(t); e.Type != "comment.created" || e.CommentID == nil || *e.CommentID != comment || e.ID <= e1.ID {
		t.Fatalf("second event = %+v", e)
	}
	s.user.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", post), map[string]any{"title": "新帖（改）"}).want(t, 200, "")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", comment), nil).want(t, 204, "")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 204, "")
	for _, want := range []string{"post.updated", "comment.deleted", "post.deleted"} {
		if e := all.next(t); e.Type != want {
			t.Fatalf("event = %+v, want %s", e, want)
		}
	}
	// The filtered stream saw none of that, and does see its own forum.
	desktopOnly.quiet(t)
	other := s.post(t, s.user, s.desktop, "桌面新帖")
	if e := desktopOnly.next(t); e.PostID != other {
		t.Fatalf("filtered stream event = %+v", e)
	}
	all.next(t)

	// Resuming replays everything after the given event, and nothing before.
	all.cancel()
	resumed := openStream(t, s.anon.base, "", fmt.Sprint(e1.ID))
	for _, want := range []string{"comment.created", "post.updated", "comment.deleted", "post.deleted", "post.created"} {
		if e := resumed.next(t); e.Type != want {
			t.Fatalf("replayed event = %+v, want %s", e, want)
		}
	}
	later := s.post(t, s.user, s.kernel, "续传之后的帖子")
	if e := resumed.next(t); e.PostID != later {
		t.Fatalf("live event after replay = %+v", e)
	}
	resumed.quiet(t)

	// From the beginning: the post made before anyone connected is there.
	fromStart := openStream(t, s.anon.base, "", "0")
	if e := fromStart.next(t); e.PostID != before || e.Type != "post.created" {
		t.Fatalf("first event ever = %+v", e)
	}

	resp, err := http.Get(s.anon.base + "/api/v1/events?forum_id=abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("bad forum_id = %d, want 400", resp.StatusCode)
	}
}
