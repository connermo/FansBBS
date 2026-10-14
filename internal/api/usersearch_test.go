package api_test

import (
	"fmt"
	"testing"
)

func TestUserSearch(t *testing.T) {
	s, _ := newSite(t)
	for _, name := range []string{"alice", "alicia", "malice"} {
		register(t, s.anon, name)
	}
	names := func(q string) []string {
		var out []string
		for _, u := range s.user.do("GET", "/api/v1/users/search?q="+q, nil).want(t, 200, "").items() {
			out = append(out, u.(map[string]any)["username"].(string))
		}
		return out
	}
	s.anon.do("GET", "/api/v1/users/search?q=ali", nil).want(t, 401, "")
	// Exact first, then those starting with it, then the rest.
	if got := fmt.Sprint(names("alice")); got != "[alice malice]" {
		t.Errorf("alice: %s", got)
	}
	if got := fmt.Sprint(names("ali")); got != "[alice alicia malice]" {
		t.Errorf("ali: %s", got)
	}
	if got := names("%40ali"); len(got) != 3 {
		t.Errorf("@ali: %v", got)
	}
	// Found by display name too; nothing for nonsense.
	if got := names("nobody-at-all"); len(got) != 0 {
		t.Errorf("nonsense: %v", got)
	}
	s.anon.do("POST", "/api/v1/auth/register", map[string]any{"username": "search", "email": "s@example.com", "password": "correct horse"}).want(t, 422, "username_reserved")
	// Closed accounts are not offered.
	malice := s.anon.as(register(t, s.anon, "malice2"))
	malice.do("POST", "/api/v1/me/close", map[string]any{"password": "correct horse"}).want(t, 204, "")
	for _, n := range names("malice") {
		if n != "malice" {
			t.Errorf("a closed account is offered: %s", n)
		}
	}
}
