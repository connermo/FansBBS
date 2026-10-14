package api_test

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/mail"
)

// fakeMail keeps what the site sends.
type fakeMail struct {
	sent chan mail.Message
}

func newFakeMail() *fakeMail { return &fakeMail{sent: make(chan mail.Message, 20)} }

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.sent <- m
	return nil
}

// next waits for the next mail, which must go to the given address.
func (f *fakeMail) next(t *testing.T, to string) mail.Message {
	t.Helper()
	select {
	case m := <-f.sent:
		if m.To != to {
			t.Fatalf("mail to %q, want %q (subject %q)", m.To, to, m.Subject)
		}
		return m
	case <-time.After(5 * time.Second):
		t.Fatalf("no mail to %s", to)
		return mail.Message{}
	}
}

var linkToken = regexp.MustCompile(`/verify-email\?token=(\S+)`)

// token is the secret in the link a mail carries.
func token(t *testing.T, m mail.Message) string {
	t.Helper()
	match := linkToken.FindStringSubmatch(m.Body)
	if match == nil {
		t.Fatalf("no link in %q", m.Body)
	}
	plain, err := url.QueryUnescape(match[1])
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func TestEmailVerification(t *testing.T) {
	outbox := newFakeMail()
	srv, st := newTestServer(t, api.Config{Mail: outbox, PublicURL: "https://bbs.example.com"})
	anon := client{t: t, base: srv.URL}
	admin := anon.as(register(t, anon, "admin"))
	outbox.next(t, "admin@example.com")
	if _, err := st.VerifyEmailByName(context.Background(), "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetUserRole(context.Background(), "admin", "admin"); err != nil {
		t.Fatal(err)
	}
	forum := admin.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	post := admin.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": "已验证", "body": "正文"}).want(t, 201, "").id()

	// A new account reads but does not write.
	r := anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "alice", "email": "alice@example.com", "password": "correct horse",
	}).want(t, 201, "")
	if r.body["user"].(map[string]any)["email_verified"] != false {
		t.Fatalf("new account: %v", r.body["user"])
	}
	alice := anon.as(r.body["token"].(string))
	welcome := outbox.next(t, "alice@example.com")
	if !strings.Contains(welcome.Body, "https://bbs.example.com/verify-email?token=") || !strings.Contains(welcome.Subject, "验证") {
		t.Fatalf("welcome mail: %+v", welcome)
	}
	alice.do("GET", "/api/v1/posts", nil).want(t, 200, "")
	alice.do("PUT", "/api/v1/posts/"+fmt.Sprint(post)+"/bookmark", nil).want(t, 204, "")
	alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": "t", "body": "b"}).want(t, 403, "email_unverified")
	alice.do("POST", "/api/v1/posts/"+fmt.Sprint(post)+"/comments", map[string]any{"body": "b"}).want(t, 403, "email_unverified")
	alice.do("PUT", "/api/v1/posts/"+fmt.Sprint(post)+"/like", nil).want(t, 403, "email_unverified")
	alice.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "spam"}).want(t, 403, "email_unverified")
	alice.do("POST", "/api/v1/tokens", map[string]any{"name": "bot", "scopes": []string{"read"}}).want(t, 403, "email_unverified")

	// The link can be asked for again, but not straight away.
	alice.do("POST", "/api/v1/me/email/verification", nil).want(t, 429, "")

	anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": "nonsense"}).want(t, 400, "invalid_link")
	r = anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token(t, welcome)}).want(t, 200, "")
	if r.body["email_verified"] != true {
		t.Fatalf("after confirming: %v", r.body)
	}
	anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token(t, welcome)}).want(t, 400, "invalid_link")
	alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": "t", "body": "b"}).want(t, 201, "")
	alice.do("POST", "/api/v1/me/email/verification", nil).want(t, 409, "already_verified")

	// A confirmed address is only replaced once the new one is confirmed.
	change := func(c client, email, password string) response {
		return c.do("PUT", "/api/v1/me/email", map[string]any{"email": email, "password": password})
	}
	change(alice, "alice@new.example.com", "wrong password").want(t, 403, "wrong_password")
	change(alice, "ADMIN@example.com", "correct horse").want(t, 409, "email_taken")
	r = change(alice, "alice@new.example.com", "correct horse").want(t, 200, "")
	if r.body["pending_email"] != "alice@new.example.com" || r.body["user"].(map[string]any)["email"] != "alice@example.com" {
		t.Fatalf("change: %v", r.body)
	}
	confirm := outbox.next(t, "alice@new.example.com")
	notice := outbox.next(t, "alice@example.com")
	if !strings.Contains(notice.Body, "alice@new.example.com") || linkToken.MatchString(notice.Body) {
		t.Fatalf("notice to the old address: %q", notice.Body)
	}
	if me := alice.do("GET", "/api/v1/me", nil).want(t, 200, ""); me.body["pending_email"] != "alice@new.example.com" {
		t.Fatalf("me while pending: %v", me.body)
	}
	// Still confirmed and writing while the change waits.
	alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": "t2", "body": "b"}).want(t, 201, "")
	r = anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token(t, confirm)}).want(t, 200, "")
	if r.body["email"] != "alice@new.example.com" || r.body["email_verified"] != true {
		t.Fatalf("after confirming the change: %v", r.body)
	}
	if me := alice.do("GET", "/api/v1/me", nil).want(t, 200, ""); me.body["pending_email"] != nil {
		t.Fatalf("me after the change: %v", me.body)
	}
	anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "alice@new.example.com", "password": "correct horse"}).want(t, 200, "")

	// An unconfirmed address is replaced at once, and the old link stops
	// working.
	bob := anon.as(register(t, anon, "bob"))
	first := outbox.next(t, "bob@example.com")
	r = change(bob, "bob@typo-fixed.example.com", "correct horse").want(t, 200, "")
	if u := r.body["user"].(map[string]any); u["email"] != "bob@typo-fixed.example.com" || u["email_verified"] != false || r.body["pending_email"] != nil {
		t.Fatalf("unconfirmed change: %v", r.body)
	}
	second := outbox.next(t, "bob@typo-fixed.example.com")
	anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token(t, first)}).want(t, 400, "invalid_link")
	anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token(t, second)}).want(t, 200, "")

	// An administrator can vouch for an address.
	carol := anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "carol", "email": "carol@example.com", "password": "correct horse",
	}).want(t, 201, "")
	outbox.next(t, "carol@example.com")
	carolID := int64(carol.body["user"].(map[string]any)["id"].(float64))
	alice.do("PATCH", "/api/v1/users/"+fmt.Sprint(carolID), map[string]any{"email_verified": true}).want(t, 403, "")
	r = admin.do("PATCH", "/api/v1/users/"+fmt.Sprint(carolID), map[string]any{"email_verified": true}).want(t, 200, "")
	if r.body["email_verified"] != true {
		t.Fatalf("vouched: %v", r.body)
	}
}

func TestEmailLimits(t *testing.T) {
	outbox := newFakeMail()
	srv, _ := newTestServer(t, api.Config{Mail: outbox})
	anon := client{t: t, base: srv.URL}
	dave := anon.as(register(t, anon, "dave"))
	outbox.next(t, "dave@example.com")
	// The welcome mail and four changes make five links in a day.
	for i := range 4 {
		addr := "dave" + fmt.Sprint(i) + "@example.com"
		dave.do("PUT", "/api/v1/me/email", map[string]any{"email": addr, "password": "correct horse"}).want(t, 200, "")
		outbox.next(t, addr)
	}
	dave.do("PUT", "/api/v1/me/email", map[string]any{"email": "dave9@example.com", "password": "correct horse"}).want(t, 429, "")
}

func TestNoMailTakesAddressesAsGiven(t *testing.T) {
	s, _ := newSite(t)
	me := s.user.do("GET", "/api/v1/me", nil).want(t, 200, "")
	if me.body["user"].(map[string]any)["email_verified"] != true {
		t.Fatalf("without mail: %v", me.body)
	}
	s.user.do("POST", "/api/v1/me/email/verification", nil).want(t, 409, "no_mail")
	r := s.user.do("PUT", "/api/v1/me/email", map[string]any{"email": "user@new.example.com", "password": "correct horse"}).want(t, 200, "")
	if u := r.body["user"].(map[string]any); u["email"] != "user@new.example.com" || u["email_verified"] != true {
		t.Fatalf("change without mail: %v", r.body)
	}
}
