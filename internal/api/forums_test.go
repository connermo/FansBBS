package api_test

import (
	"fmt"
	"testing"
)

func TestForumManagement(t *testing.T) {
	s, _ := newSite(t)
	path := fmt.Sprintf("/api/v1/forums/%d", s.kernel)

	// Only an administrator's own session manages forums.
	edit := map[string]any{"name": "内核与驱动"}
	s.anon.do("PATCH", path, edit).want(t, 401, "unauthorized")
	s.user.do("PATCH", path, edit).want(t, 403, "forbidden")
	s.mod.do("PATCH", path, edit).want(t, 403, "forbidden")
	secret, _ := agentToken(t, s.admin, "bot", "read", "write", "moderate")
	s.anon.as(secret).do("PATCH", path, edit).want(t, 403, "session_required")

	// A patch changes what it names and leaves the rest.
	renamed := s.admin.do("PATCH", path, edit).want(t, 200, "")
	if renamed.body["name"] != "内核与驱动" || renamed.body["slug"] != "kernel" {
		t.Fatalf("after rename: %v", renamed.body)
	}
	described := s.admin.do("PATCH", path, map[string]any{"description": "调度、内存、驱动", "position": 5}).want(t, 200, "")
	if described.body["name"] != "内核与驱动" || described.body["description"] != "调度、内存、驱动" || described.body["position"] != float64(5) {
		t.Fatalf("after second patch: %v", described.body)
	}
	s.admin.do("PATCH", path, map[string]any{"name": ""}).want(t, 422, "validation_failed")
	s.admin.do("PATCH", "/api/v1/forums/999", edit).want(t, 404, "not_found")

	// The position decides the order of the list.
	forums := s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items()
	if len(forums) != 2 || forums[0].(map[string]any)["slug"] != "desktop" {
		t.Fatalf("forum order: %v", forums)
	}

	s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "重复"}).want(t, 409, "slug_taken")

	// A forum goes only once it is empty.
	post := s.post(t, s.user, s.kernel, "还在这里")
	s.admin.do("DELETE", path, nil).want(t, 409, "forum_not_empty")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 204, "")
	s.user.do("DELETE", path, nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", path, nil).want(t, 204, "")
	s.anon.do("GET", path, nil).want(t, 404, "not_found")
	s.admin.do("DELETE", path, nil).want(t, 404, "not_found")
}

func TestSubforums(t *testing.T) {
	s, _ := newSite(t)
	forum := func(body map[string]any) response { return s.admin.do("POST", "/api/v1/forums", body) }
	r := forum(map[string]any{"slug": "kernel-debug", "name": "调试", "parent_id": s.kernel, "color": "#AA3300", "icon": "bug"}).want(t, 201, "")
	debug := r.id()
	if r.body["parent_id"] != float64(s.kernel) || r.body["color"] != "#aa3300" || r.body["icon"] != "bug" {
		t.Fatalf("sub-forum: %v", r.body)
	}
	forum(map[string]any{"slug": "x", "name": "x", "icon": "../etc/passwd"}).want(t, 422, "invalid_icon")
	forum(map[string]any{"slug": "x", "name": "x", "icon": "brand:Ubuntu"}).want(t, 422, "invalid_icon")
	forum(map[string]any{"slug": "x", "name": "x", "icon": "brand:ubuntu"}).want(t, 201, "")
	forum(map[string]any{"slug": "x", "name": "x", "color": "red"}).want(t, 422, "")
	// One level deep.
	forum(map[string]any{"slug": "deeper", "name": "更深", "parent_id": debug}).want(t, 422, "invalid_parent")
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/forums/%d", s.kernel), map[string]any{"parent_id": s.desktop}).want(t, 422, "invalid_parent")
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/forums/%d", s.desktop), map[string]any{"parent_id": s.desktop}).want(t, 422, "invalid_parent")
	forum(map[string]any{"slug": "y", "name": "y", "parent_id": 999}).want(t, 422, "invalid_parent")

	// The parent lists its sub-forums' posts; the sub-forum only its own.
	top := s.post(t, s.user, s.kernel, "内核")
	sub := s.post(t, s.user, debug, "调试")
	if ids := pages(t, s.anon, fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)); !sameIDs(ids, []int64{sub, top}) {
		t.Fatalf("parent: %v", ids)
	}
	if ids := pages(t, s.anon, fmt.Sprintf("/api/v1/forums/%d/posts", debug)); !sameIDs(ids, []int64{sub}) {
		t.Fatalf("sub-forum: %v", ids)
	}

	// Marking the parent read covers its sub-forums.
	s.admin.do("POST", "/api/v1/me/read-all", map[string]any{"forum_id": s.kernel}).want(t, 200, "")
	if ids := pages(t, s.admin, fmt.Sprintf("/api/v1/forums/%d/posts?unread=true", debug)); len(ids) != 0 {
		t.Fatalf("unread after marking the parent: %v", ids)
	}

	// Watching the parent hears of the sub-forum's new posts.
	s.mod.do("PUT", fmt.Sprintf("/api/v1/forums/%d/watch", s.kernel), map[string]any{"level": "watching"}).want(t, 204, "")
	s.post(t, s.user, debug, "又一篇")
	n := s.mod.do("GET", "/api/v1/me/notifications", nil).want(t, 200, "").items()
	if len(n) != 1 || n[0].(map[string]any)["kind"] != "new_post" {
		t.Fatalf("notifications: %v", n)
	}

	// A parent with sub-forums is not deleted; moving the child out frees it.
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/forums/%d", s.desktop), nil).want(t, 204, "")
	empty := forum(map[string]any{"slug": "empty", "name": "空"}).want(t, 201, "").id()
	child := forum(map[string]any{"slug": "child", "name": "子", "parent_id": empty}).want(t, 201, "").id()
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/forums/%d", empty), nil).want(t, 409, "forum_not_empty")
	r = s.admin.do("PATCH", fmt.Sprintf("/api/v1/forums/%d", child), map[string]any{"parent_id": 0, "color": ""}).want(t, 200, "")
	if r.body["parent_id"] != nil {
		t.Fatalf("moved out: %v", r.body)
	}
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/forums/%d", empty), nil).want(t, 204, "")
}

func TestForumGroups(t *testing.T) {
	s, _ := newSite(t)
	s.mod.do("POST", "/api/v1/forum-groups", map[string]any{"name": "技术"}).want(t, 403, "")
	tech := s.admin.do("POST", "/api/v1/forum-groups", map[string]any{"name": "技术", "position": 2}).want(t, 201, "").id()
	life := s.admin.do("POST", "/api/v1/forum-groups", map[string]any{"name": "生活", "position": 1}).want(t, 201, "").id()
	s.admin.do("POST", "/api/v1/forum-groups", map[string]any{"name": " 技术 "}).want(t, 409, "name_taken")

	forumPath := fmt.Sprintf("/api/v1/forums/%d", s.kernel)
	s.admin.do("PATCH", forumPath, map[string]any{"group_id": 999}).want(t, 422, "invalid_group")
	if r := s.admin.do("PATCH", forumPath, map[string]any{"group_id": tech}).want(t, 200, ""); r.body["group_id"] != float64(tech) {
		t.Errorf("group_id = %v", r.body["group_id"])
	}
	made := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "photo", "name": "摄影", "group_id": life}).want(t, 201, "")
	if made.body["group_id"] != float64(life) {
		t.Errorf("new forum's group_id = %v", made.body["group_id"])
	}
	s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "nowhere", "name": "无处", "group_id": 999}).want(t, 422, "invalid_group")

	// Listed in their order, with the forums, and in the site's description.
	list := s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	var names []string
	for _, g := range list.body["groups"].([]any) {
		names = append(names, g.(map[string]any)["name"].(string))
	}
	if fmt.Sprint(names) != "[生活 技术]" {
		t.Errorf("groups = %v", names)
	}
	if site := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, ""); len(site.body["forum_groups"].([]any)) != 2 {
		t.Errorf("site forum_groups = %v", site.body["forum_groups"])
	}

	s.admin.do("PATCH", fmt.Sprintf("/api/v1/forum-groups/%d", tech), map[string]any{"name": "技术交流", "position": 0}).want(t, 200, "")
	// 0 takes a forum out; deleting a group leaves its forums in none.
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/forums/%d", made.id()), map[string]any{"group_id": 0}).want(t, 200, "")
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/forum-groups/%d", tech), nil).want(t, 204, "")
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/forum-groups/%d", tech), nil).want(t, 404, "")
	for _, item := range s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items() {
		if g := item.(map[string]any)["group_id"]; g != nil {
			t.Errorf("forum %v still in group %v", item.(map[string]any)["slug"], g)
		}
	}
}

// The forum admin page puts forums and groups in order in one request.
func TestArrangeForums(t *testing.T) {
	s, _ := newSite(t)
	tech := s.admin.do("POST", "/api/v1/forum-groups", map[string]any{"name": "技术"}).want(t, 201, "").id()
	life := s.admin.do("POST", "/api/v1/forum-groups", map[string]any{"name": "生活"}).want(t, 201, "").id()
	sub := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "drivers", "name": "驱动", "parent_id": s.kernel}).want(t, 201, "").id()
	order := map[string]any{
		"groups": []int64{life, tech},
		"forums": []map[string]any{{"id": s.desktop}, {"id": s.kernel, "group_id": tech}, {"id": sub}},
	}
	s.mod.do("PUT", "/api/v1/forums/order", order).want(t, 403, "")
	s.admin.do("PUT", "/api/v1/forums/order", order).want(t, 204, "")

	list := s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	var groups, forums []string
	for _, g := range list.body["groups"].([]any) {
		groups = append(groups, g.(map[string]any)["name"].(string))
	}
	for _, f := range list.items() {
		m := f.(map[string]any)
		forums = append(forums, fmt.Sprintf("%s:%v", m["slug"], m["group_id"]))
	}
	if fmt.Sprint(groups) != "[生活 技术]" {
		t.Errorf("groups = %v", groups)
	}
	if want := fmt.Sprintf("[desktop:<nil> kernel:%d drivers:<nil>]", tech); fmt.Sprint(forums) != want {
		t.Errorf("forums = %v, want %s", forums, want)
	}

	s.admin.do("PUT", "/api/v1/forums/order", map[string]any{"forums": []map[string]any{{"id": s.desktop, "group_id": 999}}}).want(t, 422, "invalid_group")
	s.admin.do("PUT", "/api/v1/forums/order", map[string]any{"forums": []map[string]any{{"id": 999}}}).want(t, 404, "")
}
