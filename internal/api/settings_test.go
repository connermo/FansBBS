package api_test

import (
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func TestSettings(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{
		Signup:      api.SignupConfig{PerIPHour: 7, MinFill: 0},
		NewAccounts: api.NewAccountConfig{Age: time.Hour, MaxLinks: 2},
	})
	settings := "/api/v1/admin/settings"
	s.mod.do("GET", settings, nil).want(t, 403, "")
	s.user.do("PUT", settings+"/notice", map[string]any{"value": "x"}).want(t, 403, "")

	// Defaults come from the configuration; nothing is changed yet.
	byKey := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range s.admin.do("GET", settings, nil).want(t, 200, "").items() {
			item := it.(map[string]any)
			out[item["key"].(string)] = item
		}
		return out
	}
	items := byKey()
	if it := items["signup_per_ip_hour"]; it["value"] != "7" || it["default"] != "7" || it["changed"] != false || it["kind"] != "int" || it["group"] != "registration" {
		t.Errorf("signup_per_ip_hour = %v", it)
	}
	if it := items["new_account_max_links"]; it["value"] != "2" {
		t.Errorf("new_account_max_links = %v", it)
	}
	if it := items["site_name"]; it["value"] != "LinuxFans" || it["group"] != "site" {
		t.Errorf("site_name = %v", it)
	}

	// Checked, set, in force at once, and reset.
	s.admin.do("PUT", settings+"/signup_per_ip_hour", map[string]any{"value": "lots"}).want(t, 422, "invalid_setting")
	s.admin.do("PUT", settings+"/signup_per_ip_hour", map[string]any{"value": "-1"}).want(t, 422, "invalid_setting")
	s.admin.do("PUT", settings+"/signup_allow_disposable", map[string]any{"value": "yes"}).want(t, 422, "invalid_setting")
	s.admin.do("PUT", settings+"/terms_url", map[string]any{"value": "ftp://x"}).want(t, 422, "invalid_setting")
	s.admin.do("PUT", settings+"/no_such_setting", map[string]any{"value": "1"}).want(t, 404, "")
	set := s.admin.do("PUT", settings+"/new_account_max_links", map[string]any{"value": "0"}).want(t, 200, "").body
	if set["value"] != "0" || set["changed"] != true || set["default"] != "2" {
		t.Errorf("after setting = %v", set)
	}
	// With the limit off, a new account may link as much as it likes.
	rookie := s.anon.as(register(t, s.anon, "rookie"))
	links := "see https://a.example https://b.example https://c.example"
	rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": links}).want(t, 201, "")
	reset := s.admin.do("PUT", settings+"/new_account_max_links", map[string]any{"value": nil}).want(t, 200, "").body
	if reset["value"] != "2" || reset["changed"] != false {
		t.Errorf("after reset = %v", reset)
	}
	rookie.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": links}).want(t, 422, "too_many_links")

	// The site's own words, through PATCH /site as before, and shown to all.
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"name": "Penguins", "description": "A place", "notice": "Down on Sunday", "terms_url": "https://example.com/terms"}).want(t, 200, "")
	site := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body
	if site["name"] != "Penguins" || site["description"] != "A place" || site["notice"] != "Down on Sunday" || site["terms_url"] != "https://example.com/terms" {
		t.Errorf("site = %v", site)
	}
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"notice": ""}).want(t, 200, "")
	if site := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body; site["notice"] != nil {
		t.Errorf("notice not taken down: %v", site["notice"])
	}

	// Every change is on record with what it was.
	var changes []string
	for _, it := range s.admin.do("GET", "/api/v1/admin/actions?action=setting.change", nil).want(t, 200, "").items() {
		a := it.(map[string]any)
		d := a["details"].(map[string]any)
		changes = append(changes, a["target"].(string)+":"+d["previous"].(string)+">"+d["value"].(string))
	}
	want := "[notice:Down on Sunday> notice:>Down on Sunday terms_url:>https://example.com/terms site_description:>A place site_name:LinuxFans>Penguins new_account_max_links:0>2 new_account_max_links:2>0]"
	if got := "[" + join(changes) + "]"; got != want {
		t.Errorf("changes = %s, want %s", got, want)
	}
}

func TestLoginRequiredSite(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{})
	s.admin.do("PUT", "/api/v1/admin/settings/login_required", map[string]any{"value": "true"}).want(t, 200, "")
	site := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body
	if site["login_required"] != true || site["forums"] != nil || site["tags"] != nil {
		t.Errorf("private site exposes content: %v", site)
	}
	s.anon.do("GET", "/api/v1/forums", nil).want(t, 401, "session_required")
	s.anon.do("GET", "/api/v1/posts", nil).want(t, 401, "session_required")
	s.anon.do("GET", "/media/links/1", nil).want(t, 401, "session_required")
	s.user.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	s.admin.do("PUT", "/api/v1/admin/settings/login_required", map[string]any{"value": "false"}).want(t, 200, "")
	s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
}

func join(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " "
		}
		out += p
	}
	return out
}
