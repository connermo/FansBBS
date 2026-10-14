package api_test

import (
	"fmt"
	"testing"
)

func TestReadMarks(t *testing.T) {
	s, _ := newSite(t)
	a := s.post(t, s.admin, s.kernel, "内核 A")
	b := s.post(t, s.admin, s.kernel, "内核 B")
	c := s.post(t, s.admin, s.desktop, "桌面 C")
	reader := s.user
	postPath := func(id int64) string { return fmt.Sprintf("/api/v1/posts/%d", id) }
	unreadIDs := func(path string) []int64 { return pages(t, reader, path) }
	total := func() float64 {
		return reader.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["total"].(float64)
	}

	// Only unread: in a forum, across forums, and not for visitors.
	kernelUnread := fmt.Sprintf("/api/v1/forums/%d/posts?unread=true", s.kernel)
	if got := unreadIDs(kernelUnread); !sameIDs(got, []int64{b, a}) {
		t.Fatalf("unread in kernel = %v", got)
	}
	reader.do("POST", postPath(a)+"/read", nil).want(t, 204, "")
	if got := unreadIDs(kernelUnread); !sameIDs(got, []int64{b}) {
		t.Errorf("unread in kernel after reading A = %v", got)
	}
	if got := unreadIDs("/api/v1/posts?unread=true&sort=active"); !sameIDs(got, []int64{c, b}) {
		t.Errorf("unread everywhere = %v", got)
	}
	s.anon.do("GET", "/api/v1/posts?unread=true", nil).want(t, 401, "")
	s.anon.do("GET", "/api/v1/posts", nil).want(t, 200, "")

	// Marking unread brings a read post back, until it is opened.
	reader.do("DELETE", postPath(a)+"/read", nil).want(t, 204, "")
	reader.do("DELETE", postPath(999999)+"/read", nil).want(t, 404, "")
	if got := unreadIDs(kernelUnread); !sameIDs(got, []int64{b, a}) {
		t.Errorf("after marking A unread = %v", got)
	}

	// Mark all read in one forum: one mark, and what undo needs.
	r := reader.do("POST", "/api/v1/me/read-all", map[string]any{"forum_id": s.kernel}).want(t, 200, "")
	if r.body["marked"] != 2.0 || r.body["forum_id"] != float64(s.kernel) || r.body["read_before"] != nil {
		t.Fatalf("read-all = %v", r.body)
	}
	if ids := r.body["post_ids"].([]any); len(ids) != 1 || ids[0] != float64(a) {
		t.Errorf("post_ids = %v, want the one marked unread", ids)
	}
	if got := unreadIDs(kernelUnread); len(got) != 0 {
		t.Errorf("unread in kernel after read-all = %v", got)
	}
	if total() != 1 {
		t.Errorf("total after read-all in kernel = %v, want desktop's one", total())
	}
	// Undo puts it all back, including the post marked unread.
	undo := r.body
	reader.do("POST", "/api/v1/me/read-all/undo", undo).want(t, 204, "")
	if got := unreadIDs(kernelUnread); !sameIDs(got, []int64{b, a}) {
		t.Errorf("after undo = %v", got)
	}

	// A reply after the mark makes that post unread again.
	reader.do("POST", "/api/v1/me/read-all", map[string]any{}).want(t, 200, "")
	if total() != 0 {
		t.Errorf("total after read-all = %v", total())
	}
	s.mod.do("POST", postPath(b)+"/comments", map[string]any{"body": "新回复"}).want(t, 201, "")
	if got := unreadIDs("/api/v1/posts?unread=true"); !sameIDs(got, []int64{b}) {
		t.Errorf("unread after a new reply = %v", got)
	}
	// Marking unread outlasts a mark made before it, and a later mark clears it.
	reader.do("DELETE", postPath(c)+"/read", nil).want(t, 204, "")
	if total() != 2 {
		t.Errorf("total = %v, want B and C", total())
	}
	again := reader.do("POST", "/api/v1/me/read-all", map[string]any{}).want(t, 200, "")
	if again.body["marked"] != 2.0 || again.body["read_before"] == nil {
		t.Errorf("second read-all = %v", again.body)
	}
	if total() != 0 {
		t.Errorf("total after second read-all = %v", total())
	}

	reader.do("POST", "/api/v1/me/read-all/undo", map[string]any{"forum_id": 0, "read_before": "2999-01-01T00:00:00Z", "post_ids": []int64{}}).want(t, 422, "")
	// Another user's state is untouched throughout.
	if n := s.mod.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["total"].(float64); n == 0 {
		t.Errorf("the moderator's unread count went to zero with the reader's")
	}
}
