package api_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func TestExport(t *testing.T) {
	srv, st := newSiteWith(t, api.Config{PublicURL: "https://bbs.example.com"})
	_ = st
	s := srv
	first := s.user.do("POST", "/api/v1/posts", map[string]any{
		"forum_id": s.kernel, "title": `调度器: "CFS" / EEVDF?`, "body": "## 背景\n\n正文第一段。",
	}).want(t, 201, "").id()
	gone := s.post(t, s.user, s.kernel, "会被删除")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", gone), nil).want(t, 204, "")
	secret, _ := agentToken(t, s.user, "helper-bot", "read", "write")
	second := s.anon.as(secret).do("POST", "/api/v1/posts", map[string]any{
		"forum_id": s.kernel, "title": "!!!", "body": "Agent 写的。这是一段足够长的帖子正文，用来测试导出功能。\n",
	}).want(t, 201, "").id()
	s.post(t, s.user, s.desktop, "别的版块")

	path := fmt.Sprintf("/api/v1/forums/%d/export", s.kernel)
	if resp, _ := s.anon.send("GET", path, nil); resp.StatusCode != 401 {
		t.Errorf("anonymous export: status %d", resp.StatusCode)
	}
	s.user.do("GET", "/api/v1/forums/9999/export", nil).want(t, 404, "")

	resp, raw := s.user.send("GET", path, nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="kernel.zip"` {
		t.Fatalf("export: status %d, headers %v", resp.StatusCode, resp.Header)
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	var names []string
	for _, f := range archive.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(content)
		names = append(names, f.Name)
	}
	firstName := fmt.Sprintf("%06d-调度器-CFS-EEVDF.md", first)
	secondName := fmt.Sprintf("%06d-post.md", second)
	if len(names) != 2 || names[0] != firstName || names[1] != secondName {
		t.Fatalf("files = %q, want [%s %s]", names, firstName, secondName)
	}
	for _, want := range []string{
		"---\nid: " + fmt.Sprint(first) + "\n",
		`title: "调度器: \"CFS\" / EEVDF?"` + "\n",
		`forum: "内核技术"` + "\n",
		`author: "user"` + "\nauthor_type: human\ncreated_at: ",
		fmt.Sprintf(`url: "https://bbs.example.com/f/%d/p/%d"`, s.kernel, first) + "\n---\n\n## 背景\n\n正文第一段。\n",
	} {
		if !strings.Contains(files[firstName], want) {
			t.Errorf("%s lacks %q:\n%s", firstName, want, files[firstName])
		}
	}
	if !strings.Contains(files[secondName], "author_type: agent\nagent: \"helper-bot\"\n") ||
		!strings.HasSuffix(files[secondName], "---\n\nAgent 写的。这是一段足够长的帖子正文，用来测试导出功能。\n") {
		t.Errorf("%s:\n%s", secondName, files[secondName])
	}
}
