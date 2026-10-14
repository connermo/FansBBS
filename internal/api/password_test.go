package api_test

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/mail"
)

var resetLink = regexp.MustCompile(`/reset-password\?token=(\S+)`)

func resetToken(t *testing.T, m mail.Message) string {
	t.Helper()
	match := resetLink.FindStringSubmatch(m.Body)
	if match == nil {
		t.Fatalf("no reset link in %q", m.Body)
	}
	plain, err := url.QueryUnescape(match[1])
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func TestPasswordReset(t *testing.T) {
	outbox := newFakeMail()
	srv, _ := newTestServer(t, api.Config{Mail: outbox, PublicURL: "https://bbs.example.com"})
	anon := client{t: t, base: srv.URL}
	alice := anon.as(register(t, anon, "alice"))
	outbox.next(t, "alice@example.com")
	// A second session, to be logged out by the reset.
	other := anon.as(anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "alice", "password": "correct horse"}).want(t, 200, "").body["token"].(string))

	request := func(login string) response {
		return anon.do("POST", "/api/v1/auth/password-reset", map[string]any{"login": login})
	}
	// Unknown accounts get the same answer and no mail.
	request("nobody").want(t, 202, "")
	request("ALICE@example.com").want(t, 202, "")
	m := outbox.next(t, "alice@example.com")
	if !strings.Contains(m.Subject, "重设") || !strings.Contains(m.Body, "https://bbs.example.com/reset-password?token=") {
		t.Fatalf("reset mail: %+v", m)
	}
	// Not again within a minute, and still 202.
	request("alice").want(t, 202, "")
	select {
	case extra := <-outbox.sent:
		t.Fatalf("a second mail was sent: %+v", extra)
	default:
	}

	confirm := func(token, password string) response {
		return anon.do("POST", "/api/v1/auth/password-reset/confirm", map[string]any{"token": token, "password": password})
	}
	confirm("nonsense", "new password 1").want(t, 400, "invalid_link")
	confirm(resetToken(t, m), "short").want(t, 422, "")
	r := confirm(resetToken(t, m), "new password 1").want(t, 200, "")
	if r.body["user"].(map[string]any)["email_verified"] != true {
		t.Fatalf("the link proves the address: %v", r.body)
	}
	fresh := anon.as(r.body["token"].(string))
	confirm(resetToken(t, m), "new password 2").want(t, 400, "invalid_link")

	// The old password is gone, and so are the old sessions.
	anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "alice", "password": "correct horse"}).want(t, 401, "invalid_credentials")
	anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "alice", "password": "new password 1"}).want(t, 200, "")
	alice.do("GET", "/api/v1/me", nil).want(t, 401, "")
	other.do("GET", "/api/v1/me", nil).want(t, 401, "")
	fresh.do("GET", "/api/v1/me", nil).want(t, 200, "")
}

func TestChangePassword(t *testing.T) {
	s, _ := newSite(t)
	other := s.anon.as(s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "user", "password": "correct horse"}).want(t, 200, "").body["token"].(string))
	change := func(c client, current, next string) response {
		return c.do("PUT", "/api/v1/me/password", map[string]any{"current_password": current, "new_password": next})
	}
	change(s.user, "wrong", "new password 1").want(t, 403, "wrong_password")
	change(s.user, "correct horse", "short").want(t, 422, "")
	change(s.user, "correct horse", "new password 1").want(t, 204, "")
	s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "user", "password": "new password 1"}).want(t, 200, "")
	// This session stays; the other is out.
	s.user.do("GET", "/api/v1/me", nil).want(t, 200, "")
	other.do("GET", "/api/v1/me", nil).want(t, 401, "")
	// Agent tokens are not sessions and keep working.
	agent, _ := agentToken(t, s.user, "bot", "read")
	change(s.user, "new password 1", "new password 2").want(t, 204, "")
	s.anon.as(agent).do("GET", "/api/v1/me", nil).want(t, 200, "")
	s.anon.as(agent).do("PUT", "/api/v1/me/password", map[string]any{"current_password": "x", "new_password": "new password 3"}).want(t, 403, "session_required")

	// Without mail there is no link to send.
	s.anon.do("POST", "/api/v1/auth/password-reset", map[string]any{"login": "user"}).want(t, 409, "no_mail")
}
