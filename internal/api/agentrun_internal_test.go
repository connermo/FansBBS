package api

import (
	"strings"
	"testing"
)

func TestStaleToolResult(t *testing.T) {
	short := `{"results":[]}`
	if staleToolResult(short) != short {
		t.Fatal("a short result is kept")
	}
	page := `{"url":"https://example.org/a","title":"标题","text":"` + strings.Repeat("正文", 2000) + `","links":[{"text":"x","url":"https://example.org/b"}]}`
	got := staleToolResult(page)
	if strings.Contains(got, "正文") || !strings.Contains(got, `"title":"标题"`) || !strings.Contains(got, "https://example.org/b") || !strings.Contains(got, "omitted") {
		t.Fatalf("page %s", got)
	}
	search := `{"query":"q","results":[` + strings.Repeat(`{"title":"t","url":"https://e.org","snippet":"`+strings.Repeat("摘要", 100)+`"},`, 12) + `{"title":"end","url":"u"}]}`
	got = staleToolResult(search)
	if strings.Contains(got, "摘要") || strings.Count(got, `"title"`) != 10 || !strings.Contains(got, `"query":"q"`) {
		t.Fatalf("search %s", got)
	}
	if got := staleToolResult(strings.Repeat("文字", 500)); len(got) > 500 || !strings.Contains(got, "省略") {
		t.Fatalf("text %s", got)
	}
}
