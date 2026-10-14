package api_test

import (
	"fmt"
	"testing"
)

func TestTags(t *testing.T) {
	s, _ := newSite(t)
	tag := func(c client, name string, group any) response {
		body := map[string]any{"name": name}
		if group != nil {
			body["group_id"] = group
		}
		return c.do("POST", "/api/v1/tags", body)
	}

	// Moderators keep the list.
	tag(s.user, "rust", nil).want(t, 403, "")
	tag(s.mod, "带 空格", nil).want(t, 422, "invalid_tag_name")
	rust := tag(s.mod, "rust", nil).want(t, 201, "").id()
	tag(s.mod, "Rust", nil).want(t, 409, "name_taken")
	tag(s.mod, "c++", nil).want(t, 201, "")
	status := s.mod.do("POST", "/api/v1/tag-groups", map[string]any{"name": "状态", "one_per_post": true}).want(t, 201, "").id()
	tag(s.mod, "已解决", status).want(t, 201, "")
	tag(s.mod, "待解决", status).want(t, 201, "")
	tag(s.mod, "孤儿", 999).want(t, 404, "")

	// Authors pick existing tags, of a one-per-post group only one.
	create := func(title string, tags ...string) response {
		return s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": title, "body": "正文", "tags": tags})
	}
	r := create("内存安全", "Rust", "已解决").want(t, 201, "")
	a := r.id()
	if fmt.Sprint(r.body["tags"]) != "[rust 已解决]" {
		t.Fatalf("tags: %v", r.body["tags"])
	}
	create("未知", "go").want(t, 422, "unknown_tag")
	create("冲突", "已解决", "待解决").want(t, 422, "tag_group_conflict")
	create("太多", "a", "b", "c", "d", "e", "f").want(t, 422, "")
	b := create("模板元编程", "c++").want(t, 201, "").id()
	s.post(t, s.user, s.desktop, "没标签")

	// Listed by tag, here and in search.
	if ids := pages(t, s.anon, "/api/v1/posts?tag=RUST"); !sameIDs(ids, []int64{a}) {
		t.Fatalf("by tag: %v", ids)
	}
	if ids := pages(t, s.anon, fmt.Sprintf("/api/v1/forums/%d/posts?tag=c%%2B%%2B", s.kernel)); !sameIDs(ids, []int64{b}) {
		t.Fatalf("forum by tag: %v", ids)
	}

	// Retagging is not an edit of the content.
	before := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", a), nil).want(t, 200, "").body["updated_at"]
	r = s.user.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", a), map[string]any{"tags": []string{"待解决"}}).want(t, 200, "")
	if fmt.Sprint(r.body["tags"]) != "[待解决]" || r.body["updated_at"] != before {
		t.Fatalf("retagged: %v %v", r.body["tags"], r.body["updated_at"])
	}
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", a), map[string]any{"tags": []string{"rust", "待解决"}}).want(t, 200, "")

	// Counts, renaming and deleting.
	r = s.anon.do("GET", "/api/v1/tags", nil).want(t, 200, "")
	counts := map[string]float64{}
	for _, item := range r.items() {
		m := item.(map[string]any)
		counts[m["name"].(string)] = m["post_count"].(float64)
	}
	if counts["rust"] != 1 || counts["c++"] != 1 || counts["已解决"] != 0 || len(r.body["groups"].([]any)) != 1 {
		t.Fatalf("tags: %v", r.body)
	}
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/tags/%d", rust), map[string]any{"name": "rust-lang"}).want(t, 200, "")
	r = s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", a), nil).want(t, 200, "")
	if fmt.Sprint(r.body["tags"]) != "[rust-lang 待解决]" {
		t.Fatalf("renamed: %v", r.body["tags"])
	}
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/tags/%d", rust), nil).want(t, 204, "")
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/tag-groups/%d", status), nil).want(t, 204, "")
	r = s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", a), nil).want(t, 200, "")
	if fmt.Sprint(r.body["tags"]) != "[待解决]" {
		t.Fatalf("after deletes: %v", r.body["tags"])
	}
	// Without the group, its tags may be combined.
	create("都行", "已解决", "待解决").want(t, 201, "")
}
