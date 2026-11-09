package api_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestTodoTagsPersistAndSearch(t *testing.T) {
	s, _ := newSite(t)
	s.admin.do("POST", "/api/v1/todo-labels", map[string]any{"name": "协作", "description": "团队协作"}).want(t, 201, "")
	path := fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel)
	task := s.admin.do("POST", path, map[string]any{"title": "标记任务", "assignee": "user", "tags": []string{"协作"}}).want(t, 201, "").body["todo"].(map[string]any)
	if fmt.Sprint(task["tags"]) != "[协作]" {
		t.Fatal(task)
	}
	if len(s.user.do("GET", "/api/v1/me/todos?q=%23协作", nil).want(t, 200, "").items()) != 1 {
		t.Fatal("tag search failed")
	}
	detail := fmt.Sprintf("/api/v1/todos/%.0f", task["id"])
	edited := s.admin.do("PUT", detail, map[string]any{"title": "清除标签", "assignee": "user", "tags": []string{}, "version": 1}).want(t, 200, "").body["todo"].(map[string]any)
	if len(edited["tags"].([]any)) != 0 {
		t.Fatal("tags not removed")
	}
	if len(s.user.do("GET", "/api/v1/me/todos?q=%23协作", nil).want(t, 200, "").items()) != 0 {
		t.Fatal("removed tag still matches")
	}
}

func TestTodoCommonLabelsAndPriority(t *testing.T) {
	s, _ := newSite(t)
	catalogue := s.user.do("GET", "/api/v1/todo-labels", nil).want(t, 200, "")
	groups := map[float64]string{}
	for _, item := range catalogue.body["groups"].([]any) {
		g := item.(map[string]any)
		groups[g["id"].(float64)] = g["name"].(string)
	}
	labels := catalogue.items()
	for _, item := range labels {
		label := item.(map[string]any)
		name := label["name"].(string)
		expected := ""
		switch name {
		case "需要帮助", "适合新手":
			expected = "待办协作"
		case "重复":
			expected = "待办处理情况"
		}
		if expected != "" && groups[label["group_id"].(float64)] != expected {
			t.Fatal("incorrect label dimension", label)
		}
	}

	found := map[string]bool{}
	for _, item := range labels {
		label := item.(map[string]any)
		found[label["name"].(string)] = true
	}
	for _, name := range []string{"产品研发", "内容建设", "运营项目", "社区治理", "基础保障", "P0", "P1", "P2", "P3", "需要帮助", "适合新手"} {
		if !found[name] {
			t.Fatal("missing common label", name)
		}
	}
	for _, name := range []string{"Bug", "需求", "优化", "文档", "问题", "待补充", "无效", "暂不处理"} {
		if found[name] {
			t.Fatal("obsolete development seed", name)
		}
	}
	path := fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel)
	s.admin.do("POST", path, map[string]any{"title": "研发任务", "assignee": "user", "tags": []string{"产品研发", "P0"}}).want(t, 201, "")
	s.admin.do("POST", path, map[string]any{"title": "冲突优先级", "assignee": "user", "tags": []string{"产品研发", "P0", "P1"}}).want(t, 422, "tag_group_conflict")
}

func TestTodoLabelsIndependentFromPostTags(t *testing.T) {
	s, _ := newSite(t)
	for _, item := range s.user.do("GET", "/api/v1/tags", nil).want(t, 200, "").items() {
		if item.(map[string]any)["name"] == "P1" {
			t.Fatal("todo seed leaked into post catalogue")
		}
	}
	postGroup := s.admin.do("POST", "/api/v1/tag-groups", map[string]any{"name": "分类"}).want(t, 201, "").id()
	todoGroup := s.admin.do("POST", "/api/v1/todo-label-groups", map[string]any{"name": "分类", "one_per_post": true}).want(t, 201, "").id()
	postTag := s.admin.do("POST", "/api/v1/tags", map[string]any{"name": "协作", "group_id": postGroup}).want(t, 201, "").id()
	todoTag := s.admin.do("POST", "/api/v1/todo-labels", map[string]any{"name": "协作", "group_id": todoGroup}).want(t, 201, "").id()
	s.user.do("POST", "/api/v1/todo-labels", map[string]any{"name": "禁止"}).want(t, 403, "")
	s.admin.do("POST", "/api/v1/todo-labels", map[string]any{"name": "协作"}).want(t, 409, "name_taken")
	s.admin.do("POST", "/api/v1/tags", map[string]any{"name": "帖子专用"}).want(t, 201, "")
	path := fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel)
	s.admin.do("POST", path, map[string]any{"title": "不可混用", "assignee": "user", "tags": []string{"帖子专用"}}).want(t, 422, "unknown_tag")
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "不可混用", "body": "正文", "tags": []string{"P1"}}).want(t, 422, "unknown_tag")
	post := s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "帖子", "body": "正文", "tags": []string{"协作"}}).want(t, 201, "").id()
	task := s.admin.do("POST", path, map[string]any{"title": "任务", "assignee": "user", "tags": []string{"协作"}}).want(t, 201, "").body["todo"].(map[string]any)
	taskPath := fmt.Sprintf("/api/v1/todos/%.0f", task["id"])
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/todo-labels/%d", todoTag), map[string]any{"name": "待办协作"}).want(t, 200, "")
	if got := s.user.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "").body["tags"]; fmt.Sprint(got) != "[协作]" {
		t.Fatal("todo rename changed post", got)
	}
	if got := s.user.do("GET", taskPath, nil).want(t, 200, "").body["todo"].(map[string]any)["tags"]; fmt.Sprint(got) != "[待办协作]" {
		t.Fatal(got)
	}
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/tags/%d", postTag), nil).want(t, 204, "")
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/tag-groups/%d", postGroup), nil).want(t, 204, "")
	if got := s.user.do("GET", taskPath, nil).want(t, 200, "").body["todo"].(map[string]any)["tags"]; fmt.Sprint(got) != "[待办协作]" {
		t.Fatal("post deletion changed task", got)
	}
	// Counts follow todo visibility, and deleting a todo label removes its associations.
	for _, item := range s.user.do("GET", "/api/v1/todo-labels", nil).want(t, 200, "").items() {
		label := item.(map[string]any)
		if label["name"] == "待办协作" && label["todo_count"] != float64(1) {
			t.Fatal(label)
		}
	}
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/todo-label-groups/%d", todoGroup), nil).want(t, 204, "")
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/todo-labels/%d", todoTag), nil).want(t, 204, "")
	if got := s.user.do("GET", taskPath, nil).want(t, 200, "").body["todo"].(map[string]any)["tags"]; len(got.([]any)) != 0 {
		t.Fatal(got)
	}
}

func TestPostTopicLabelsSeparateFromTaskTypes(t *testing.T) {
	s, _ := newSite(t)
	catalogue := s.user.do("GET", "/api/v1/tags", nil).want(t, 200, "")
	for _, item := range catalogue.items() {
		name := item.(map[string]any)["name"].(string)
		for _, removed := range []string{"分享", "提问", "讨论", "教程", "公告", "产品研发", "内容建设", "运营项目", "社区治理", "基础保障", "P1"} {
			if name == removed {
				t.Fatal("unexpected post label", name)
			}
		}
	}
	var topicGroup int64
	for _, item := range catalogue.body["groups"].([]any) {
		g := item.(map[string]any)
		if g["name"] == "帖子类型" {
			t.Fatal("content type group retained")
		}
		if g["name"] == "话题" {
			topicGroup = int64(g["id"].(float64))
		}
	}
	if topicGroup == 0 {
		t.Fatal("topic group missing")
	}
	for _, name := range []string{"AI", "开源"} {
		s.admin.do("POST", "/api/v1/tags", map[string]any{"name": name, "group_id": topicGroup}).want(t, 201, "")
	}
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "开源 AI", "body": "正文", "tags": []string{"AI", "开源"}}).want(t, 201, "")
	s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "不能使用帖子话题", "assignee": "user", "tags": []string{"AI"}}).want(t, 422, "unknown_tag")
}

func TestTodoOpinionLabelsMigrateToHandlingRecords(t *testing.T) {
	s, _ := newSite(t)
	for _, name := range []string{"待补充", "无效", "暂不处理"} {
		s.admin.do("POST", "/api/v1/todo-labels", map[string]any{"name": name}).want(t, 201, "")
	}
	task := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "保留历史意见", "assignee": "user", "tags": []string{"内容建设", "待补充", "无效", "暂不处理"}}).want(t, 201, "").body["todo"].(map[string]any)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	raw, err := os.ReadFile("../store/migrations/0065_todo_opinions_not_labels.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, string(raw)); err != nil {
		t.Fatal(err)
	}
	result := s.user.do("GET", fmt.Sprintf("/api/v1/todos/%.0f", task["id"]), nil).want(t, 200, "").body
	got := result["todo"].(map[string]any)
	if fmt.Sprint(got["tags"]) != "[内容建设]" || got["status"] != task["status"] {
		t.Fatal(got)
	}
	records := result["activities"].([]any)
	record := records[len(records)-1].(map[string]any)
	if record["action"] != "opinion_migrated" {
		t.Fatal(record)
	}
	for _, name := range []string{"待补充", "无效", "暂不处理", "原标记者未记录"} {
		if !strings.Contains(record["body"].(string), name) {
			t.Fatal("lost historical opinion", record)
		}
	}
	// Re-running the data migration must not duplicate historical opinions.
	if _, err = conn.Exec(ctx, string(raw)); err != nil {
		t.Fatal(err)
	}
	if count := len(s.user.do("GET", fmt.Sprintf("/api/v1/todos/%.0f", task["id"]), nil).want(t, 200, "").body["activities"].([]any)); count != len(records) {
		t.Fatal("duplicated opinions", count)
	}
}
