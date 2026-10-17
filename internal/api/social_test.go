package api_test

import (
	"fmt"
	"testing"
)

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
	// The answer to creating a post says so too, for the list it is put into.
	created := s.mod.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "刚发的", "body": "正文"}).want(t, 201, "")
	if v, _ := created.body["viewer"].(map[string]any); v == nil || v["unread"] != false {
		t.Errorf("created post viewer = %v, want read", v)
	}
	s.mod.do("DELETE", postPath(created.id()), nil).want(t, 204, "")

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
	reader.do("PUT", postPath(a)+"/like", nil).want(t, 200, "")
	var likers []string
	for _, item := range s.anon.do("GET", postPath(a)+"/likers", nil).want(t, 200, "").items() {
		likers = append(likers, item.(map[string]any)["username"].(string))
	}
	if fmt.Sprint(likers) != "[reader user]" {
		t.Errorf("likers = %v", likers)
	}
	s.anon.do("GET", postPath(999)+"/likers", nil).want(t, 404, "")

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
	reader.do("POST", "/api/v1/me/read-all", map[string]any{"forum_id": s.kernel}).want(t, 200, "")
	if total, _ := unread(reader); total != 1 {
		t.Errorf("unread after read-all in another forum = %v, want 1", total)
	}
	reader.do("POST", "/api/v1/me/read-all", map[string]any{}).want(t, 200, "")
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
	reader.do("POST", "/api/v1/me/read-all", map[string]any{}).want(t, 200, "")

	// Comment likes and quoted replies.
	first := s.user.do("POST", postPath(a)+"/comments", map[string]any{"body": "被引用的回复，内容比较长。"}).want(t, 201, "").id()
	elsewhere := s.user.do("POST", postPath(b)+"/comments", map[string]any{"body": "另一帖的回复"}).want(t, 201, "").id()
	reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "x", "quote_id": elsewhere}).want(t, 422, "invalid_quote")
	quoting := reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "同意", "quote_id": first}).want(t, 201, "")
	quote := quoting.body["quote"].(map[string]any)
	if quote["id"] != float64(first) || quote["author"] != "user" || quote["excerpt"] != "被引用的回复，内容比较长。" {
		t.Errorf("quote = %v", quote)
	}
	// Part of a reply, as selected on the page: its markup and a link's
	// target are not part of what was selected.
	marked := s.user.do("POST", postPath(a)+"/comments", map[string]any{"body": "先看 **dmesg** 的输出，再查 [内核文档](https://docs.kernel.org/)。"}).want(t, 201, "").id()
	part := reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "对", "quote_id": marked, "quote_text": " dmesg 的输出，再查内核文档 "}).want(t, 201, "")
	if got := part.body["quote"].(map[string]any)["excerpt"]; got != "dmesg 的输出，再查内核文档" {
		t.Errorf("partial quote excerpt = %v", got)
	}
	reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "x", "quote_id": marked, "quote_text": "没有说过的话"}).want(t, 422, "invalid_quote_text")
	reader.do("POST", postPath(a)+"/comments", map[string]any{"body": "x", "quote_text": "dmesg"}).want(t, 422, "invalid_quote_text")
	// Each reply counts those quoting it.
	for _, item := range reader.do("GET", postPath(a)+"/comments", nil).want(t, 200, "").items() {
		c := item.(map[string]any)
		want := map[float64]float64{float64(first): 1, float64(marked): 1}[c["id"].(float64)]
		if c["reply_count"] != want {
			t.Errorf("comment %v: reply_count = %v, want %v", c["id"], c["reply_count"], want)
		}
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
	for _, item := range comments {
		if c := item.(map[string]any); c["id"] == float64(quoting.id()) {
			if q := c["quote"].(map[string]any); q["deleted"] != true || q["excerpt"] != "" {
				t.Errorf("quote of a deleted comment = %v", q)
			}
		}
	}
}
