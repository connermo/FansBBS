package api_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/mail"
)

// flakyMail refuses every mail while failing is set.
type flakyMail struct {
	fakeMail
	failing bool
}

func (f *flakyMail) Send(ctx context.Context, m mail.Message) error {
	if f.failing {
		return errors.New("relay down")
	}
	return f.fakeMail.Send(ctx, m)
}

func TestMailAdmin(t *testing.T) {
	outbox := &flakyMail{fakeMail: *newFakeMail()}
	s, _ := newSiteWith(t, api.Config{Mail: outbox, PublicURL: "https://bbs.example.com"})
	s.mod.do("GET", "/api/v1/admin/mail", nil).want(t, 403, "")

	// Registering sent three confirmation mails, which stay on record.
	for _, to := range []string{"admin@example.com", "mod@example.com", "user@example.com"} {
		outbox.next(t, to)
	}
	var sent []any
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if sent = s.admin.do("GET", "/api/v1/admin/mail?state=sent", nil).want(t, 200, "").items(); len(sent) == 3 {
			break
		}
	}
	if len(sent) != 3 {
		t.Fatalf("sent = %v", sent)
	}
	if m := sent[0].(map[string]any); m["sent_at"] == nil || m["to"] != "user@example.com" || m["body"] != nil {
		t.Errorf("sent entry = %v", m)
	}
	status := s.admin.do("GET", "/api/v1/admin/mail/status", nil).want(t, 200, "").body
	if status["configured"] != true || status["queued"] != float64(0) || status["failed"] != float64(0) {
		t.Errorf("status = %v", status)
	}

	// A test mail goes out at once.
	s.admin.do("POST", "/api/v1/admin/mail/test", map[string]any{"to": "ops@example.com"}).want(t, 202, "")
	if m := outbox.next(t, "ops@example.com"); m.Subject != "LinuxFans 测试邮件" {
		t.Errorf("test mail = %v", m)
	}
	s.admin.do("POST", "/api/v1/admin/mail/test", map[string]any{"to": "not an address"}).want(t, 422, "")

	// A mail the relay refuses waits with its error, then is tried again by hand.
	outbox.failing = true
	s.admin.do("POST", "/api/v1/admin/mail/test", map[string]any{"to": "later@example.com"}).want(t, 202, "")
	var queued []any
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		queued = s.admin.do("GET", "/api/v1/admin/mail?state=queued", nil).want(t, 200, "").items()
		if len(queued) == 1 && queued[0].(map[string]any)["attempts"] == float64(1) {
			break
		}
	}
	if len(queued) != 1 || queued[0].(map[string]any)["last_error"] != "relay down" || queued[0].(map[string]any)["next_attempt_at"] == nil {
		t.Fatalf("queued = %v", queued)
	}
	id := int64(queued[0].(map[string]any)["id"].(float64))
	s.admin.do("POST", fmt.Sprintf("/api/v1/admin/mail/%d/retry", id), nil).want(t, 404, "") // not given up on
	outbox.failing = false
	s.admin.do("GET", "/api/v1/admin/mail?state=odd", nil).want(t, 422, "")

	// Without mail set up, there is nothing to test with.
	plain, _ := newSite(t)
	plain.admin.do("POST", "/api/v1/admin/mail/test", map[string]any{"to": "ops@example.com"}).want(t, 422, "mail_not_configured")
	if st := plain.admin.do("GET", "/api/v1/admin/mail/status", nil).want(t, 200, "").body; st["configured"] != false {
		t.Errorf("status without mail = %v", st)
	}
}
