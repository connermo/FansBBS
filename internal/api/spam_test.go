package api_test

import (
	"fmt"
	"testing"
)

func TestReportRules(t *testing.T) {
	s, _ := newSite(t)
	set := func(key, value string) {
		s.admin.do("PUT", "/api/v1/admin/settings/"+key, map[string]any{"value": value}).want(t, 200, "")
	}
	set("hide_after_reports", "2")
	set("mute_after_reports", "3")
	rookie := s.anon.as(register(t, s.anon, "rookie"))
	other := s.anon.as(register(t, s.anon, "other"))
	post := s.post(t, rookie, s.kernel, "dubious")
	reply := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "me too"}).want(t, 201, "").id()
	base := s.post(t, s.user, s.kernel, "base")
	rookieReply := rookie.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", base), map[string]any{"body": "hmm"}).want(t, 201, "").id()

	// One report does nothing; the second person's hides the post.
	s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "spam"}).want(t, 201, "")
	s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "spam again"}).want(t, 201, "") // the same person again
	if p := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "").body; p["hidden"] != false {
		t.Errorf("post hidden after one reporter: %v", p)
	}
	s.mod.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "spam"}).want(t, 201, "")
	s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 404, "")
	if p := s.mod.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "").body; p["hidden"] != true {
		t.Errorf("post not hidden for the moderator: %v", p)
	}

	// A reply reported by two goes back to review, with the reason.
	s.admin.do("POST", "/api/v1/reports", map[string]any{"comment_id": reply, "reason": "spam"}).want(t, 201, "")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"comment_id": reply, "reason": "spam"}).want(t, 201, "")
	queue := s.mod.do("GET", "/api/v1/review", nil).want(t, 200, "").items()
	if len(queue) != 1 || queue[0].(map[string]any)["reason"] != "被 2 人举报" || queue[0].(map[string]any)["kind"] != "comment" {
		t.Errorf("review queue = %v", queue)
	}
	if p := s.mod.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "").body; p["comment_count"] != float64(0) {
		t.Errorf("held reply still counted: %v", p["comment_count"])
	}
	s.mod.do("POST", fmt.Sprintf("/api/v1/review/comment/%d", reply), map[string]any{"action": "approve"}).want(t, 204, "")
	if p := s.mod.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "").body; p["comment_count"] != float64(1) {
		t.Errorf("approved reply not counted: %v", p["comment_count"])
	}

	// Three people reporting a new account's writing mute the account;
	// not an established one's.
	other.do("POST", "/api/v1/reports", map[string]any{"comment_id": rookieReply, "reason": "spam"}).want(t, 201, "")
	rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "more", "body": "x"}).want(t, 403, "muted")
	actions := s.admin.do("GET", "/api/v1/admin/actions?action=auto.", nil).want(t, 200, "").items()
	var kinds []string
	for _, it := range actions {
		a := it.(map[string]any)
		if a["actor"] != nil {
			t.Errorf("a rule's action has an actor: %v", a)
		}
		kinds = append(kinds, a["action"].(string))
	}
	if fmt.Sprint(kinds) != "[auto.mute auto.review auto.hide]" {
		t.Errorf("rule actions = %v", kinds)
	}
	// Both rules off at 0.
	set("hide_after_reports", "0")
	set("mute_after_reports", "0")
	another := s.post(t, s.user, s.kernel, "fine")
	for _, c := range []client{s.admin, s.mod, other} {
		c.do("POST", "/api/v1/reports", map[string]any{"post_id": another, "reason": "meh"}).want(t, 201, "")
	}
	s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", another), nil).want(t, 200, "")
	if u := s.user.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any); u["muted_until"] != nil {
		t.Errorf("muted with the rule off: %v", u)
	}
}

func TestNewAccountRules(t *testing.T) {
	s, _ := newSite(t)
	set := func(key, value string) {
		s.admin.do("PUT", "/api/v1/admin/settings/"+key, map[string]any{"value": value}).want(t, 200, "")
	}
	post := s.post(t, s.user, s.kernel, "thread")
	rookie := s.anon.as(register(t, s.anon, "rookie"))

	// Written faster than the limit, a new account's post or reply waits.
	set("fast_post_seconds", "10")
	quick := rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "hi", "body": "there", "compose_seconds": 2}).want(t, 201, "")
	if quick.body["pending"] != true {
		t.Errorf("a post written in 2s was not held: %v", quick.body)
	}
	slow := rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "hi", "body": "there", "compose_seconds": 30}).want(t, 201, "")
	unknown := rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "hi", "body": "there"}).want(t, 201, "")
	if slow.body["pending"] != false || unknown.body["pending"] != false {
		t.Errorf("held without cause: %v %v", slow.body, unknown.body)
	}
	fast := rookie.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "k", "compose_seconds": 1}).want(t, 201, "")
	if fast.body["pending"] != true {
		t.Errorf("a reply written in 1s was not held: %v", fast.body)
	}
	queue := s.mod.do("GET", "/api/v1/review", nil).want(t, 200, "").items()
	if len(queue) != 2 || queue[0].(map[string]any)["reason"] != "填写过快（2 秒）" {
		t.Errorf("review queue = %v", queue)
	}
	// Established accounts and staff are not timed.
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "hi", "body": "there", "compose_seconds": 1}).want(t, 201, "")
	s.admin.do("PATCH", "/api/v1/users/"+fmt.Sprint(int64(rookie.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))), map[string]any{"trust_level": 1}).want(t, 200, "")
	if made := rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "hi", "body": "there", "compose_seconds": 1}).want(t, 201, "").body; made["pending"] != false {
		t.Errorf("a trusted account's quick post was held: %v", made)
	}

	// A new account replying from the address the post's author registered
	// from waits, once the rule is on; everyone here shares one address.
	twin := s.anon.as(register(t, s.anon, "twin"))
	if made := twin.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "nice"}).want(t, 201, "").body; made["pending"] != false {
		t.Errorf("held with the rule off: %v", made)
	}
	set("sockpuppet_review", "true")
	made := twin.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "nice again"}).want(t, 201, "")
	if made.body["pending"] != true {
		t.Errorf("a reply from the author's address was not held: %v", made.body)
	}
	own := twin.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "mine", "body": "x"}).want(t, 201, "").id()
	if made := twin.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", own), map[string]any{"body": "on my own post"}).want(t, 201, "").body; made["pending"] != false {
		t.Errorf("a reply to one's own post was held: %v", made)
	}
}
