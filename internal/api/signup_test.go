package api_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

// solve finds a solution to a challenge, as a browser does.
func solve(challenge string, need int) string {
	for n := 0; ; n++ {
		sum := sha256.Sum256([]byte(challenge + ":" + strconv.Itoa(n)))
		zeros := 0
		for _, b := range sum {
			zeros += bits.LeadingZeros8(b)
			if b != 0 {
				break
			}
		}
		if zeros >= need {
			return strconv.Itoa(n)
		}
	}
}

func TestSignupChecks(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{
		TrustProxy: true,
		Signup:     api.SignupConfig{ProofBits: 8, PerIPHour: 2, PerNetDay: 3, BlockDisposable: true},
	})
	anon := client{t: t, base: srv.URL}
	challenge := func() (string, string) {
		r := anon.do("POST", "/api/v1/auth/challenge", nil).want(t, 200, "")
		if r.body["bits"] != float64(8) {
			t.Fatalf("challenge = %v", r.body)
		}
		c := r.body["challenge"].(string)
		return c, solve(c, 8)
	}
	n := 0
	signup := func(from string, extra map[string]any, status int, code string) response {
		t.Helper()
		n++
		body := map[string]any{"username": fmt.Sprintf("user%d", n), "email": fmt.Sprintf("user%d@example.com", n), "password": "correct horse"}
		for k, v := range extra {
			body[k] = v
		}
		return anon.do("POST", "/api/v1/auth/register", body, "X-Forwarded-For", from).want(t, status, code)
	}

	signup("10.0.0.1", nil, 422, "challenge_required")
	c, solution := challenge()
	wrong := strconv.Itoa(func() int { v, _ := strconv.Atoi(solution); return v + 1 }())
	if sum := sha256.Sum256([]byte(c + ":" + wrong)); sum[0] != 0 {
		signup("10.0.0.1", map[string]any{"challenge": c, "solution": wrong}, 422, "invalid_challenge")
	}
	payload, mac, _ := strings.Cut(c, ".")
	signup("10.0.0.1", map[string]any{"challenge": payload + "x." + mac, "solution": solution}, 422, "invalid_challenge")
	// Filled in, the field people do not see refuses it.
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution, "website": "http://spam.example"}, 422, "registration_refused")
	// Throwaway addresses, and names under them.
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution, "email": "x@mailinator.com"}, 422, "disposable_email")
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution, "email": "x@a.Mailinator.com"}, 422, "disposable_email")
	// A failed registration leaves the challenge to try again with; one
	// that succeeds spends it.
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution, "username": "first"}, 201, "")
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution, "username": "first"}, 422, "invalid_challenge")

	// Two an hour from one address; three a day from its network.
	c, solution = challenge()
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution}, 201, "")
	c, solution = challenge()
	signup("10.0.0.1", map[string]any{"challenge": c, "solution": solution}, 429, "signup_rate_limited")
	signup("10.0.0.2", map[string]any{"challenge": c, "solution": solution}, 201, "")
	c, solution = challenge()
	signup("10.0.0.3", map[string]any{"challenge": c, "solution": solution}, 429, "signup_rate_limited")
	signup("10.0.1.3", map[string]any{"challenge": c, "solution": solution}, 201, "")
	c, solution = challenge()
	signup("2001:db8::1", map[string]any{"challenge": c, "solution": solution}, 201, "")
}

func TestSignupTooFast(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{Signup: api.SignupConfig{MinFill: time.Hour}})
	anon := client{t: t, base: srv.URL}
	r := anon.do("POST", "/api/v1/auth/challenge", nil).want(t, 200, "")
	if r.body["bits"] != float64(0) {
		t.Errorf("bits = %v, want 0 when no work is asked", r.body["bits"])
	}
	anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "quick", "email": "quick@example.com", "password": "correct horse", "challenge": r.body["challenge"], "solution": "0",
	}).want(t, 422, "too_fast")
}

func TestNewAccountLimits(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{
		PublicURL:   "https://bbs.example.org",
		NewAccounts: api.NewAccountConfig{Age: time.Hour, PostsPerHour: 2, RepliesPerHour: 2, MaxLinks: 1},
	})
	newPost := func(c client, body string, status int, code string) response {
		t.Helper()
		return c.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "标题", "body": body}).want(t, status, code)
	}
	// Links to the site itself, and one address however often, are fine.
	first := newPost(s.user, "看 https://docs.kernel.org/ 和 [它](https://docs.kernel.org/)，还有 https://bbs.example.org/f/1", 201, "")
	newPost(s.user, "https://a.example/ https://b.example/", 422, "too_many_links")
	newPost(s.user, "第二篇", 201, "")
	newPost(s.user, "第三篇", 429, "new_account_rate_limited")
	path := fmt.Sprintf("/api/v1/posts/%d", first.id())
	s.user.do("PATCH", path, map[string]any{"body": "https://a.example/ https://b.example/"}).want(t, 422, "too_many_links")

	for i := range 2 {
		s.user.do("POST", path+"/comments", map[string]any{"body": fmt.Sprintf("回复 %d", i)}).want(t, 201, "")
	}
	s.user.do("POST", path+"/comments", map[string]any{"body": "再来一条"}).want(t, 429, "new_account_rate_limited")

	// Staff, and those given a trust level, are not held to it.
	newPost(s.mod, "https://a.example/ https://b.example/", 201, "")
	me := s.user.do("GET", "/api/v1/me", nil).want(t, 200, "")
	userID := int64(me.body["user"].(map[string]any)["id"].(float64))
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/users/%d", userID), map[string]any{"trust_level": 1}).want(t, 200, "")
	newPost(s.user, "https://a.example/ https://b.example/", 201, "")
}

func TestFirstRegisteredUserBecomesAdmin(t *testing.T) {
	srv, st := newTestServer(t, api.Config{})
	// Even if the internal system account exists first, the first real user becomes admin.
	if _, err := st.SiteUser(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	anon := client{t: t, base: srv.URL}

	if got := anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body["needs_setup"]; got != true {
		t.Fatalf("before first signup needs_setup = %v, want true", got)
	}

	first := anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "founder", "email": "founder@example.com", "password": "correct horse",
	}).want(t, 201, "")
	if got := first.body["user"].(map[string]any)["role"]; got != "admin" {
		t.Fatalf("first user role = %v, want admin", got)
	}
	if got := anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body["needs_setup"]; got != false {
		t.Fatalf("after first signup needs_setup = %v, want false", got)
	}

	second := anon.do("POST", "/api/v1/auth/register", map[string]any{
		"username": "member", "email": "member@example.com", "password": "correct horse",
	}).want(t, 201, "")
	if got := second.body["user"].(map[string]any)["role"]; got != "user" {
		t.Fatalf("second user role = %v, want user", got)
	}
}

func TestConcurrentFirstSignupsGrantSingleAdmin(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{})
	const n = 5
	roles := make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			c := client{t: t, base: srv.URL}
			r := c.do("POST", "/api/v1/auth/register", map[string]any{
				"username": fmt.Sprintf("race%d", i),
				"email":    fmt.Sprintf("race%d@example.com", i),
				"password": "correct horse",
			}).want(t, 201, "")
			roles[i] = r.body["user"].(map[string]any)["role"].(string)
		}(i)
	}
	close(start)
	wg.Wait()

	admins := 0
	for _, role := range roles {
		if role == "admin" {
			admins++
		} else if role != "user" {
			t.Fatalf("unexpected role %q in %v", role, roles)
		}
	}
	if admins != 1 {
		t.Fatalf("admins = %d, want 1 (roles = %v)", admins, roles)
	}
}
