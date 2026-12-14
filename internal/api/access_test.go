package api_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

// A forum closed to all but a group stays out of sight of everyone else in
// all six places content reaches: lists, opening a post, search, the event
// stream, webhooks and exports.
func TestPrivateForum(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{WebhookAllowPrivate: true})
	member := s.anon.as(register(t, s.anon, "member"))
	outsider := s.user

	// Groups are kept by administrators.
	s.user.do("POST", "/api/v1/groups", map[string]any{"name": "核心组"}).want(t, 403, "forbidden")
	group := s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "核心组", "description": "内核维护者"}).want(t, 201, "").id()
	s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "核心组"}).want(t, 409, "name_taken")
	groupPath := fmt.Sprintf("/api/v1/groups/%d", group)
	s.admin.do("PUT", groupPath+"/members/nobody", nil).want(t, 422, "unknown_user")
	s.admin.do("PUT", groupPath+"/members/member", nil).want(t, 204, "")
	s.admin.do("PUT", groupPath+"/members/member", nil).want(t, 204, "")
	if n := s.admin.do("GET", groupPath, nil).want(t, 200, "").body["member_count"]; n != float64(1) {
		t.Fatalf("member_count = %v", n)
	}
	member.do("GET", groupPath+"/members", nil).want(t, 200, "")
	outsider.do("GET", groupPath+"/members", nil).want(t, 403, "forbidden")
	if mine := member.do("GET", "/api/v1/groups?mine=true", nil).want(t, 200, "").items(); len(mine) != 1 {
		t.Fatalf("member's groups = %v", mine)
	}

	// Outsiders' webhooks and streams are in place before anything happens.
	hook := newReceiver(t)
	outsider.do("POST", "/api/v1/webhooks", map[string]any{"url": hook.URL}).want(t, 201, "")
	memberHook := newReceiver(t)
	member.do("POST", "/api/v1/webhooks", map[string]any{"url": memberHook.URL}).want(t, 201, "")

	// The kernel forum is made private to the group, with a sub-forum that
	// itself says nothing about access.
	sub := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "drivers", "name": "驱动", "parent_id": s.kernel}).want(t, 201, "").id()
	access := fmt.Sprintf("/api/v1/forums/%d/access", s.kernel)
	g := fmt.Sprintf("group:%d", group)
	s.mod.do("PUT", access, perms(nil, nil, nil, nil)).want(t, 403, "forbidden")
	s.admin.do("PUT", access, perms([]string{"group:999"}, nil, nil, nil)).want(t, 422, "unknown_group")
	got := s.admin.do("PUT", access, perms([]string{g}, []string{g}, []string{g}, []string{g})).want(t, 200, "")
	if p := got.body["permissions"].(map[string]any); fmt.Sprint(p["view"]) != "["+g+"]" || fmt.Sprint(p["post"]) != "["+g+"]" {
		t.Fatalf("forum after setting access = %v", got.body)
	}

	streamOut := openStreamAs(t, outsider, "", "")
	streamAnon := openStreamAs(t, s.anon, "", "")
	streamIn := openStreamAs(t, member, "", "")

	secret := member.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "内部讨论", "body": "调度器补丁的评审意见"}).want(t, 201, "").id()
	inSub := member.do("POST", "/api/v1/posts", map[string]any{"forum_id": sub, "title": "驱动内部", "body": "子版块里的调度器讨论"}).want(t, 201, "").id()
	member.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", secret), map[string]any{"body": "同意 @user"}).want(t, 201, "")
	public := s.post(t, s.admin, s.desktop, "公开的调度器帖子")

	// 1. Lists, forums, counts and activity.
	for _, c := range []client{s.anon, outsider} {
		if ids := pages(t, c, "/api/v1/posts"); !sameIDs(ids, []int64{public}) {
			t.Errorf("all posts seen from outside = %v", ids)
		}
		for _, f := range c.do("GET", "/api/v1/forums", nil).want(t, 200, "").items() {
			if id := int64(f.(map[string]any)["id"].(float64)); id == s.kernel || id == sub {
				t.Errorf("private forum %d listed from outside", id)
			}
		}
		if site := c.do("GET", "/api/v1/site", nil).want(t, 200, ""); len(site.body["forums"].([]any)) != 1 {
			t.Errorf("site lists %d forums from outside", len(site.body["forums"].([]any)))
		}
		c.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 404, "not_found")
		c.do("GET", fmt.Sprintf("/api/v1/forums/%d/posts", sub), nil).want(t, 404, "not_found")
		if items := c.do("GET", "/api/v1/comments", nil).want(t, 200, "").items(); len(items) != 0 {
			t.Errorf("latest replies seen from outside = %v", items)
		}
		if items := c.do("GET", "/api/v1/users/member/activity", nil).want(t, 200, "").items(); len(items) != 0 {
			t.Errorf("member's activity seen from outside = %v", items)
		}
	}
	if ids := pages(t, member, "/api/v1/posts"); len(ids) != 3 {
		t.Errorf("member sees %v, want all three posts", ids)
	}
	if ids := pages(t, s.mod, fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)); len(ids) != 2 {
		t.Errorf("moderator sees %v in the private forum, want both posts", ids)
	}
	forum := member.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 200, "")
	if v := forum.body["viewer"].(map[string]any); v["view"] != true || v["post"] != true || v["moderator"] != false {
		t.Errorf("member's viewer = %v", v)
	}
	// The mention reached nobody outside: the notification is not shown.
	if items := outsider.do("GET", "/api/v1/me/notifications", nil).want(t, 200, "").items(); len(items) != 0 {
		t.Errorf("outsider's notifications = %v", items)
	}

	// 2. Opening the post, its replies, or acting on it.
	post := fmt.Sprintf("/api/v1/posts/%d", secret)
	for _, c := range []client{s.anon, outsider} {
		c.do("GET", post, nil).want(t, 404, "not_found")
		c.do("GET", post+"/comments", nil).want(t, 404, "not_found")
	}
	outsider.do("POST", post+"/comments", map[string]any{"body": "x"}).want(t, 404, "not_found")
	outsider.do("PUT", post+"/like", nil).want(t, 404, "not_found")
	outsider.do("PUT", post+"/bookmark", nil).want(t, 404, "not_found")
	outsider.do("POST", "/api/v1/reports", map[string]any{"post_id": secret, "reason": "x"}).want(t, 404, "not_found")
	outsider.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "x", "body": "y"}).want(t, 404, "not_found")
	member.do("GET", post, nil).want(t, 200, "")
	member.do("GET", fmt.Sprintf("/api/v1/posts/%d", inSub), nil).want(t, 200, "")

	// 3. Search.
	waitKBStatus(t, member, secret, "indexed")
	waitKBStatus(t, member, inSub, "indexed")
	waitKBStatus(t, s.anon, public, "indexed")
	for _, c := range []client{s.anon, outsider} {
		if ids := search(t, c, map[string]any{"query": "调度器"}).postIDs(); !sameIDs(ids, []int64{public}) {
			t.Errorf("search from outside found %v", ids)
		}
	}
	if ids := search(t, member, map[string]any{"query": "调度器"}).postIDs(); len(ids) != 3 {
		t.Errorf("member's search found %v, want all three", ids)
	}

	// 4. The event stream.
	for _, st := range []*stream{streamOut, streamAnon} {
		if e := st.next(t); e.PostID != public {
			t.Errorf("outside stream got %+v, want only the public post", e)
		}
		st.quiet(t)
	}
	for range 4 {
		streamIn.next(t)
	}

	// 5. Webhooks.
	if _, _, body := hook.next(t); body["post_id"] != float64(public) {
		t.Errorf("outsider's webhook got %v", body)
	}
	hook.quiet(t, time.Second)
	for range 4 {
		memberHook.next(t)
	}
	outsider.do("POST", "/api/v1/webhooks", map[string]any{"url": hook.URL, "forum_id": s.kernel}).want(t, 404, "not_found")

	// 6. Exports.
	outsider.do("GET", fmt.Sprintf("/api/v1/forums/%d/export", s.kernel), nil).want(t, 404, "not_found")
	resp, raw := member.send("GET", fmt.Sprintf("/api/v1/forums/%d/export", s.kernel), nil)
	if resp.StatusCode != 200 {
		t.Fatalf("member's export: %d", resp.StatusCode)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("member's export: %v, %d files", err, len(zr.File))
	}
	f, _ := zr.File[0].Open()
	if content, _ := io.ReadAll(f); !bytes.Contains(content, []byte("调度器补丁")) {
		t.Errorf("exported file = %s", content)
	}

	// Read-only for everyone, replying for the group.
	s.admin.do("PUT", access, perms([]string{"everyone"}, []string{g}, nil, nil)).want(t, 200, "")
	s.anon.do("GET", post, nil).want(t, 200, "")
	outsider.do("POST", post+"/comments", map[string]any{"body": "x"}).want(t, 403, "forum_restricted")
	member.do("POST", post+"/comments", map[string]any{"body": "可以回复"}).want(t, 201, "")
	member.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "x", "body": "y"}).want(t, 403, "forum_restricted")
	s.mod.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "版主发帖", "body": "y"}).want(t, 201, "")

	// Leaving the group, or the group going, takes access away.
	s.admin.do("PUT", access, perms([]string{g}, []string{g}, []string{g}, nil)).want(t, 200, "")
	s.admin.do("DELETE", groupPath+"/members/member", nil).want(t, 204, "")
	member.do("GET", post, nil).want(t, 404, "not_found")
	s.admin.do("PUT", groupPath+"/members/member", nil).want(t, 204, "")
	member.do("GET", post, nil).want(t, 200, "")
	s.admin.do("DELETE", groupPath, nil).want(t, 204, "")
	member.do("GET", post, nil).want(t, 404, "not_found")
	if f := s.admin.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 200, ""); len(f.body["permissions"].(map[string]any)["view"].([]any)) != 0 {
		t.Errorf("a deleted group still has access: %v", f.body["permissions"])
	}
}

// perms is the body that sets who may do each action in a forum.
func perms(view, reply, post, upload []string) map[string]any {
	list := func(l []string) []string {
		if l == nil {
			return []string{}
		}
		return l
	}
	return map[string]any{"permissions": map[string]any{"view": list(view), "reply": list(reply), "post": list(post), "upload": list(upload)}}
}

// Each action is given on its own, to signed-in users, to trust levels and
// to groups; files of one's own need attaching to be allowed.
func TestForumPermissionsByAction(t *testing.T) {
	s, _ := newSite(t)
	carol := s.anon.as(register(t, s.anon, "carol"))
	carolID := int64(carol.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	access := fmt.Sprintf("/api/v1/forums/%d/access", s.kernel)

	// A new forum is open to all, and those signed in do everything.
	made := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "fresh", "name": "新版块"}).want(t, 201, "")
	if p := fmt.Sprint(made.body["permissions"]); p != "map[post:[users] reply:[users] upload:[users] view:[everyone]]" {
		t.Errorf("a new forum's permissions = %s", p)
	}
	s.admin.do("PUT", access, perms([]string{"everyone", "nobody"}, nil, nil, nil)).want(t, 422, "")
	s.admin.do("PUT", access, perms([]string{"trust:5"}, nil, nil, nil)).want(t, 422, "")

	// Posting from trust level 2, replying for everyone signed in, files for
	// nobody.
	got := s.admin.do("PUT", access, perms([]string{"everyone"}, []string{"users"}, []string{"trust:2"}, nil)).want(t, 200, "")
	if p := fmt.Sprint(got.body["permissions"]); p != "map[post:[trust:2] reply:[users] upload:[] view:[everyone]]" {
		t.Errorf("permissions = %s", p)
	}
	viewer := func(c client) string {
		return fmt.Sprint(c.do("GET", fmt.Sprintf("/api/v1/forums/%d", s.kernel), nil).want(t, 200, "").body["viewer"])
	}
	if v := viewer(carol); v != "map[moderator:false post:false reply:true upload:false view:true]" {
		t.Errorf("carol at trust level 1: %s", v)
	}
	if v := viewer(s.anon); v != "map[moderator:false post:false reply:false upload:false view:true]" {
		t.Errorf("someone not signed in: %s", v)
	}
	carol.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "x", "body": "y"}).want(t, 403, "forum_restricted")
	post := s.post(t, s.admin, s.kernel, "门槛版块")
	comments := fmt.Sprintf("/api/v1/posts/%d/comments", post)
	carol.do("POST", comments, map[string]any{"body": "可以回复"}).want(t, 201, "")

	s.admin.do("PATCH", fmt.Sprintf("/api/v1/users/%d", carolID), map[string]any{"trust_level": 2}).want(t, 200, "")
	carol.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "二级可以发帖", "body": "y"}).want(t, 201, "")
	for_ := s.admin.do("GET", access+"/carol", nil).want(t, 200, "")
	if v := fmt.Sprint(for_.body["viewer"]); v != "map[moderator:false post:true reply:true upload:false view:true]" || for_.body["trust_level"] != float64(2) {
		t.Errorf("carol's access as an administrator sees it: %v", for_.body)
	}
	s.mod.do("GET", access+"/carol", nil).want(t, 403, "forbidden")
	s.admin.do("GET", access+"/nobody", nil).want(t, 404, "not_found")
	s.admin.do("GET", "/api/v1/forums/999/access/carol", nil).want(t, 404, "not_found")

	// Her own file is refused here, in a post, a reply and an edit; someone
	// else's is only a link, and the desktop forum takes hers.
	_, file := uploadFile(t, carol, "笔记.txt", []byte("carol 的笔记"))
	_, other := uploadFile(t, s.admin, "管理员.txt", []byte("管理员的文件"))
	mine, theirs := file["markdown"].(string), other["markdown"].(string)
	_, audio := uploadFile(t, carol, "note.wav", []byte("RIFF\x04\x00\x00\x00WAVE"))
	carol.do("POST", comments, map[string]any{"body": audio["markdown"].(string)}).want(t, 403, "forum_no_uploads")
	carol.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "带附件", "body": mine}).want(t, 403, "forum_no_uploads")
	carol.do("POST", comments, map[string]any{"body": "附件 " + mine}).want(t, 403, "forum_no_uploads")
	reply := carol.do("POST", comments, map[string]any{"body": "转发 " + theirs}).want(t, 201, "").id()
	carol.do("PATCH", fmt.Sprintf("/api/v1/comments/%d", reply), map[string]any{"body": mine}).want(t, 403, "forum_no_uploads")
	carol.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.desktop, "title": "桌面附件", "body": mine}).want(t, 201, "")
	s.mod.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "版主带附件", "body": theirs}).want(t, 201, "")

	// Replying alone, without viewing, gives nothing.
	s.admin.do("PUT", access, perms(nil, []string{"users"}, []string{"users"}, nil)).want(t, 200, "")
	carol.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 404, "not_found")
	carol.do("POST", comments, map[string]any{"body": "x"}).want(t, 404, "not_found")
}
