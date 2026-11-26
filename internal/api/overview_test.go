package api_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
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

func TestOverviewOperations(t *testing.T) {
	s, _ := newSite(t)
	quiet := s.post(t, s.user, s.kernel, "needs a reply")
	discussion := s.post(t, s.user, s.kernel, "has a reply")
	review := s.post(t, s.user, s.kernel, "pending")
	s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", discussion), map[string]any{"body": "a reply"}).want(t, 201, "")
	s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": quiet, "reason": "look into this"}).want(t, 201, "")

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, update := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE users SET created_at = now() - interval '10 days'`, nil},
		{`UPDATE posts SET created_at = now() - interval '5 days' WHERE id IN ($1, $2)`, []any{quiet, discussion}},
		{`UPDATE comments SET created_at = now() - interval '5 days' WHERE post_id = $1`, []any{discussion}},
		{`UPDATE posts SET pending_at = now() - interval '3 hours' WHERE id = $1`, []any{review}},
		{`UPDATE reports SET created_at = now() - interval '2 days' WHERE post_id = $1`, []any{quiet}},
	} {
		if _, err := conn.Exec(ctx, update.sql, update.args...); err != nil {
			t.Fatal(err)
		}
	}

	o := s.mod.do("GET", "/api/v1/admin/overview", nil).want(t, 200, "").body
	pending := o["pending"].(map[string]any)
	if pending["reports"] != float64(1) || pending["review"] != float64(1) ||
		pending["oldest_report_at"] == nil || pending["oldest_review_at"] == nil {
		t.Errorf("pending = %v", pending)
	}
	weeks := o["week_comparison"].(map[string]any)
	current, previous := weeks["current"].(map[string]any), weeks["previous"].(map[string]any)
	if current["posts"] != float64(2) || current["comments"] != float64(1) || current["active"] != float64(2) || previous["signups"] != float64(3) {
		t.Errorf("week comparison = %v", weeks)
	}
	unanswered := o["unanswered"].(map[string]any)
	items := unanswered["items"].([]any)
	if unanswered["total"] != float64(1) || len(items) != 1 || items[0].(map[string]any)["id"] != float64(quiet) {
		t.Errorf("unanswered = %v", unanswered)
	}
	forums := o["forums"].([]any)
	if len(forums) == 0 {
		t.Fatal("missing forum statistics")
	}
	kernel := forums[0].(map[string]any)
	if kernel["id"] != float64(s.kernel) || kernel["posts"] != float64(2) || kernel["comments"] != float64(1) || kernel["contributors"] != float64(2) {
		t.Errorf("most active forum = %v", kernel)
	}
	newcomers := o["newcomers"].(map[string]any)
	if newcomers["eligible"] != float64(3) || newcomers["participated"] != float64(2) {
		t.Errorf("newcomers = %v", newcomers)
	}
}
