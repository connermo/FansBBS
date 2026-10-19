package api_test

import (
	"fmt"
	"testing"
)

func TestOverview(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.user, s.kernel, "counted")
	s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "a reply"}).want(t, 201, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", post), nil).want(t, 200, "")
	s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "looks off"}).want(t, 201, "")

	s.user.do("GET", "/api/v1/admin/overview", nil).want(t, 403, "")
	s.anon.do("GET", "/api/v1/admin/overview", nil).want(t, 401, "")
	s.admin.do("GET", "/api/v1/admin/overview?tz=Nowhere/Bad", nil).want(t, 422, "")

	o := s.mod.do("GET", "/api/v1/admin/overview?tz=Asia/Shanghai", nil).want(t, 200, "").body
	today := o["today"].(map[string]any)
	if today["signups"] != float64(3) || today["posts"] != float64(1) || today["comments"] != float64(1) || today["likes"] != float64(1) || today["active"] != float64(2) {
		t.Errorf("today = %v", today)
	}
	if month := o["month"].(map[string]any); month["posts"] != float64(1) {
		t.Errorf("month = %v", month)
	}
	totals := o["totals"].(map[string]any)
	if totals["users"] != float64(3) || totals["posts"] != float64(1) || totals["comments"] != float64(1) {
		t.Errorf("totals = %v", totals)
	}
	pending := o["pending"].(map[string]any)
	if pending["reports"] != float64(1) || pending["review"] != float64(0) || pending["mail_failed"] != float64(0) {
		t.Errorf("pending = %v", pending)
	}
	days := o["days"].([]any)
	if len(days) != 30 {
		t.Fatalf("days = %d, want 30", len(days))
	}
	last := days[29].(map[string]any)
	if last["posts"] != float64(1) || last["comments"] != float64(1) || last["signups"] != float64(3) {
		t.Errorf("today's day = %v", last)
	}
	if roles := o["roles"].(map[string]any); roles["admin"] != float64(1) || roles["moderator"] != float64(1) || roles["user"] != float64(1) {
		t.Errorf("roles = %v", roles)
	}
	if levels := o["trust_levels"].([]any); len(levels) != 5 || levels[0] != float64(3) {
		t.Errorf("trust levels = %v", levels)
	}
}
