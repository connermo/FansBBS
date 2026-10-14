package api_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

func TestAccountLimits(t *testing.T) {
	s, _ := newSite(t)
	me := s.user.do("GET", "/api/v1/me", nil).want(t, 200, "")
	userPath := "/api/v1/users/" + fmt.Sprint(int64(me.body["user"].(map[string]any)["id"].(float64)))

	// A suspension can end by itself.
	r := s.admin.do("PATCH", userPath, map[string]any{"suspended": true, "suspend_days": 3, "suspend_reason": "冷静一下"}).want(t, 200, "")
	until, err := time.Parse(time.RFC3339, r.body["suspended_until"].(string))
	if err != nil || until.Before(time.Now().Add(71*time.Hour)) || until.After(time.Now().Add(73*time.Hour)) {
		t.Fatalf("suspended_until: %v", r.body["suspended_until"])
	}
	r = s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "user", "password": "correct horse"}).want(t, 403, "account_suspended")
	if msg := r.body["message"].(string); !strings.Contains(msg, "冷静一下") || !strings.Contains(msg, "until") {
		t.Fatalf("login message: %v", msg)
	}
	r = s.admin.do("PATCH", userPath, map[string]any{"suspended": false}).want(t, 200, "")
	if r.body["suspended_until"] != nil {
		t.Fatalf("lifted: %v", r.body)
	}

	// A mute carries its reason to the writer.
	r = s.admin.do("PATCH", userPath, map[string]any{"mute_days": 1, "mute_reason": "人身攻击"}).want(t, 200, "")
	if r.body["mute_reason"] != "人身攻击" {
		t.Fatalf("muted: %v", r.body)
	}
	r = s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": "b"}).want(t, 403, "muted")
	if !strings.Contains(r.body["message"].(string), "人身攻击") {
		t.Fatalf("mute message: %v", r.body["message"])
	}
	r = s.admin.do("PATCH", userPath, map[string]any{"mute_days": 0}).want(t, 200, "")
	if r.body["mute_reason"] != nil {
		t.Fatalf("unmuted: %v", r.body)
	}

	// Renaming needs the password, keeps names unique and waits a week
	// between changes. Content follows the account.
	post := s.post(t, s.user, s.kernel, "改名前的帖子")
	s.user.do("PUT", "/api/v1/me/username", map[string]any{"username": "renamed", "password": "wrong"}).want(t, 403, "wrong_password")
	s.user.do("PUT", "/api/v1/me/username", map[string]any{"username": "ADMIN", "password": "correct horse"}).want(t, 409, "username_taken")
	r = s.user.do("PUT", "/api/v1/me/username", map[string]any{"username": "renamed", "password": "correct horse"}).want(t, 200, "")
	if r.body["username"] != "renamed" {
		t.Fatalf("renamed: %v", r.body)
	}
	r = s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "")
	if r.body["author"].(map[string]any)["username"] != "renamed" {
		t.Fatalf("author: %v", r.body["author"])
	}
	s.anon.do("GET", "/api/v1/users/user", nil).want(t, 404, "")
	s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "renamed", "password": "correct horse"}).want(t, 200, "")
	s.user.do("PUT", "/api/v1/me/username", map[string]any{"username": "renamed", "password": "correct horse"}).want(t, 200, "")
	s.user.do("PUT", "/api/v1/me/username", map[string]any{"username": "again", "password": "correct horse"}).want(t, 429, "too_soon")
	// An administrator is not held to the wait.
	s.admin.do("PATCH", userPath, map[string]any{"username": "again"}).want(t, 200, "")
	s.admin.do("PATCH", userPath, map[string]any{"username": "mod"}).want(t, 409, "username_taken")

	// Logging out everywhere ends every session but leaves agent tokens.
	agent, _ := agentToken(t, s.user, "bot", "read")
	other := s.anon.as(s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "again", "password": "correct horse"}).want(t, 200, "").body["token"].(string))
	r = s.user.do("POST", "/api/v1/auth/logout-all", nil).want(t, 200, "")
	if r.body["revoked"].(float64) < 2 {
		t.Fatalf("revoked: %v", r.body)
	}
	s.user.do("GET", "/api/v1/me", nil).want(t, 401, "")
	other.do("GET", "/api/v1/me", nil).want(t, 401, "")
	s.anon.as(agent).do("GET", "/api/v1/me", nil).want(t, 200, "")

	// And an administrator can do the same to anyone.
	again := s.anon.as(s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "again", "password": "correct horse"}).want(t, 200, "").body["token"].(string))
	s.mod.do("POST", userPath+"/logout", nil).want(t, 403, "")
	s.admin.do("POST", userPath+"/logout", nil).want(t, 200, "")
	again.do("GET", "/api/v1/me", nil).want(t, 401, "")
}
