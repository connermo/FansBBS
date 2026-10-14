package api_test

import (
	"fmt"
	"testing"
)

func TestForumModerators(t *testing.T) {
	s, _ := newSite(t)
	carol := s.anon.as(register(t, s.anon, "carol"))
	sub := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "drivers", "name": "驱动", "parent_id": s.kernel}).want(t, 201, "").id()

	// Only administrators name moderators, and only people who exist.
	path := fmt.Sprintf("/api/v1/forums/%d/moderators", s.kernel)
	s.mod.do("PUT", path, map[string]any{"usernames": []string{"carol"}}).want(t, 403, "forbidden")
	s.admin.do("PUT", path, map[string]any{"usernames": []string{"nobody"}}).want(t, 422, "unknown_user")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/moderators", 999), map[string]any{"usernames": []string{}}).want(t, 404, "not_found")
	got := s.admin.do("PUT", path, map[string]any{"usernames": []string{"carol", "Carol"}}).want(t, 200, "")
	if mods := got.body["moderators"].([]any); len(mods) != 1 || mods[0].(map[string]any)["username"] != "carol" {
		t.Fatalf("moderators = %v", got.body["moderators"])
	}
	for _, f := range s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items() {
		f := f.(map[string]any)
		if want := f["id"] == float64(s.kernel); (len(f["moderators"].([]any)) == 1) != want {
			t.Errorf("forum %v lists moderators %v", f["slug"], f["moderators"])
		}
	}

	inKernel := s.post(t, s.user, s.kernel, "内核帖")
	inSub := s.post(t, s.user, sub, "驱动帖")
	inDesktop := s.post(t, s.user, s.desktop, "桌面帖")
	post := func(id int64) string { return fmt.Sprintf("/api/v1/posts/%d", id) }

	// Carol moderates the kernel forum and its sub-forum, and nothing else.
	carol.do("PATCH", post(inKernel), map[string]any{"pinned": true, "hidden": true}).want(t, 200, "")
	carol.do("PATCH", post(inSub), map[string]any{"closed": true}).want(t, 200, "")
	carol.do("PATCH", post(inDesktop), map[string]any{"pinned": true}).want(t, 403, "forbidden")
	carol.do("PATCH", post(inKernel), map[string]any{"forum_id": s.desktop}).want(t, 403, "forbidden")
	carol.do("PATCH", post(inKernel), map[string]any{"forum_id": sub}).want(t, 200, "")
	carol.do("PATCH", post(inKernel), map[string]any{"pinned_globally": true}).want(t, 403, "forbidden")
	s.mod.do("PATCH", post(inKernel), map[string]any{"pinned_globally": true}).want(t, 200, "")

	// She sees the hidden post where she moderates; others do not.
	carol.do("GET", post(inKernel), nil).want(t, 200, "")
	s.anon.do("GET", post(inKernel), nil).want(t, 404, "not_found")
	if ids := pages(t, carol, fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)); len(ids) != 2 {
		t.Errorf("carol lists %v in the kernel forum, want the hidden post too", ids)
	}
	if ids := pages(t, s.anon, fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)); len(ids) != 1 {
		t.Errorf("anonymous lists %v in the kernel forum, want the hidden post left out", ids)
	}

	// She replies to closed posts and edits and deletes others' content there.
	s.user.do("POST", post(inSub)+"/comments", map[string]any{"body": "回复"}).want(t, 403, "post_closed")
	reply := carol.do("POST", post(inSub)+"/comments", map[string]any{"body": "版主回复"}).want(t, 201, "").id()
	other := s.user.do("POST", post(inDesktop)+"/comments", map[string]any{"body": "桌面回复"}).want(t, 201, "").id()
	carol.do("PATCH", post(inSub), map[string]any{"title": "改过的标题"}).want(t, 200, "")
	carol.do("PATCH", post(inDesktop), map[string]any{"title": "改过的标题"}).want(t, 403, "forbidden")
	carol.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", other), nil).want(t, 403, "forbidden")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", reply), nil).want(t, 403, "forbidden")

	// Reports: she sees and handles those about her forums only.
	s.user.do("POST", "/api/v1/reports", map[string]any{"post_id": inSub, "reason": "垃圾"}).want(t, 201, "")
	desktopReport := s.user.do("POST", "/api/v1/reports", map[string]any{"post_id": inDesktop, "reason": "垃圾"}).want(t, 201, "").id()
	reports := carol.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()
	if len(reports) != 1 || reports[0].(map[string]any)["post_id"] != float64(inSub) {
		t.Errorf("carol sees reports %v", reports)
	}
	carol.do("PATCH", fmt.Sprintf("/api/v1/reports/%d", desktopReport), map[string]any{"status": "resolved"}).want(t, 403, "forbidden")
	carol.do("PATCH", fmt.Sprintf("/api/v1/reports/%d", int64(reports[0].(map[string]any)["id"].(float64))), map[string]any{"status": "resolved"}).want(t, 200, "")
	if n := len(s.mod.do("GET", "/api/v1/reports?status=all", nil).want(t, 200, "").items()); n != 2 {
		t.Errorf("a moderator by role sees %d reports, want 2", n)
	}
	s.user.do("GET", "/api/v1/reports", nil).want(t, 403, "forbidden")

	// An agent of hers needs the moderation scope.
	writer, _ := agentToken(t, carol, "w", "read", "write")
	s.anon.as(writer).do("PATCH", post(inSub), map[string]any{"closed": false}).want(t, 403, "insufficient_scope")
	moderator, _ := agentToken(t, carol, "m", "read", "moderate")
	s.anon.as(moderator).do("PATCH", post(inSub), map[string]any{"closed": false}).want(t, 200, "")

	// Taken off the list, she can no longer act.
	s.admin.do("PUT", path, map[string]any{"usernames": []string{}}).want(t, 200, "")
	carol.do("PATCH", post(inSub), map[string]any{"closed": true}).want(t, 403, "forbidden")
	carol.do("GET", "/api/v1/reports", nil).want(t, 403, "forbidden")
}
