package api_test

import (
	"fmt"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func TestSuspension(t *testing.T) {
	s, _ := newSite(t)
	me := s.user.do("GET", "/api/v1/me", nil).want(t, 200, "")
	userID := int64(me.body["user"].(map[string]any)["id"].(float64))
	userPath := "/api/v1/users/" + fmt.Sprint(userID)
	agent, _ := agentToken(t, s.user, "bot", "read")
	s.anon.as(agent).do("GET", "/api/v1/me", nil).want(t, 200, "")

	s.mod.do("PATCH", userPath, map[string]any{"suspended": true}).want(t, 403, "")
	adminID := int64(s.admin.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	s.admin.do("PATCH", "/api/v1/users/"+fmt.Sprint(adminID), map[string]any{"suspended": true}).want(t, 422, "own_role")

	r := s.admin.do("PATCH", userPath, map[string]any{"suspended": true, "suspend_reason": "刷广告"}).want(t, 200, "")
	if r.body["suspended_at"] == nil || r.body["suspend_reason"] != "刷广告" {
		t.Fatalf("suspended: %v", r.body)
	}
	// Sessions, agent tokens and new logins all stop at once.
	s.user.do("GET", "/api/v1/me", nil).want(t, 403, "account_suspended")
	s.user.do("GET", "/api/v1/posts", nil).want(t, 403, "account_suspended")
	s.anon.as(agent).do("GET", "/api/v1/me", nil).want(t, 403, "account_suspended")
	r = s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "user", "password": "correct horse"}).want(t, 403, "account_suspended")
	if !strings.Contains(r.body["message"].(string), "刷广告") {
		t.Fatalf("login message: %v", r.body["message"])
	}
	// The profile is still there.
	s.anon.do("GET", "/api/v1/users/user", nil).want(t, 200, "")

	r = s.admin.do("PATCH", userPath, map[string]any{"suspended": false}).want(t, 200, "")
	if r.body["suspended_at"] != nil || r.body["suspend_reason"] != nil {
		t.Fatalf("lifted: %v", r.body)
	}
	s.user.do("GET", "/api/v1/me", nil).want(t, 200, "")
	s.anon.as(agent).do("GET", "/api/v1/me", nil).want(t, 200, "")
}

func TestInvites(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{PublicURL: "https://bbs.example.com"})
	site := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, "")
	if site.body["registration"] != "open" || site.body["mail"] != false {
		t.Fatalf("site: %v", site.body)
	}
	s.user.do("PATCH", "/api/v1/site", map[string]any{"registration": "invite"}).want(t, 403, "")
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"registration": "closed"}).want(t, 422, "")
	if r := s.admin.do("PATCH", "/api/v1/site", map[string]any{"registration": "invite"}).want(t, 200, ""); r.body["registration"] != "invite" {
		t.Fatalf("set: %v", r.body)
	}

	reg := func(name, invite string) response {
		return s.anon.do("POST", "/api/v1/auth/register", map[string]any{
			"username": name, "email": name + "@example.com", "password": "correct horse", "invite": invite,
		})
	}
	reg("nobody", "").want(t, 403, "invite_required")
	reg("nobody", "wrong-code").want(t, 403, "invalid_invite")

	s.user.do("POST", "/api/v1/invites", map[string]any{"max_uses": 2}).want(t, 403, "")
	r := s.admin.do("POST", "/api/v1/invites", map[string]any{"max_uses": 2, "note": "给小组", "expires_in_days": 7}).want(t, 201, "")
	code := r.body["code"].(string)
	if r.body["link"] != "https://bbs.example.com/register?invite="+code || r.body["expires_at"] == nil || r.body["creator"] != "admin" {
		t.Fatalf("invite: %v", r.body)
	}
	if !strings.HasPrefix(code, r.body["prefix"].(string)) {
		t.Fatalf("prefix %v of %q", r.body["prefix"], code)
	}
	check := func(c string) bool {
		return s.anon.do("GET", "/api/v1/invites/check?code="+c, nil).want(t, 200, "").body["usable"].(bool)
	}
	if !check(code) || check("wrong-code") {
		t.Fatal("check")
	}
	reg("dave", code).want(t, 201, "")
	reg("dave", code).want(t, 409, "username_taken")
	reg("erin", code).want(t, 201, "")
	// Two uses: spent.
	reg("frank", code).want(t, 403, "invalid_invite")
	if check(code) {
		t.Fatal("a spent invite checks as usable")
	}
	list := s.admin.do("GET", "/api/v1/invites", nil).want(t, 200, "").items()
	if len(list) != 1 || list[0].(map[string]any)["uses"] != 2.0 {
		t.Fatalf("list: %v", list)
	}

	// A revoked invite is dead even with uses left; unlimited ones have none.
	r = s.admin.do("POST", "/api/v1/invites", map[string]any{"max_uses": 0}).want(t, 201, "")
	forever := r.body["code"].(string)
	reg("gina", forever).want(t, 201, "")
	s.admin.do("DELETE", "/api/v1/invites/"+fmt.Sprint(r.id()), nil).want(t, 204, "")
	s.admin.do("DELETE", "/api/v1/invites/999", nil).want(t, 404, "")
	reg("hank", forever).want(t, 403, "invalid_invite")

	// Open again: no code needed, but one given is still spent.
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"registration": "open"}).want(t, 200, "")
	reg("hank", "").want(t, 201, "")
	reg("ivy", forever).want(t, 403, "invalid_invite")
}
