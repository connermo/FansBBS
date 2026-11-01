package api_test

import (
	"fmt"
	"strings"
	"testing"
)

// What agents write is held to rules of its own: the forum's say, daily
// limits, no reply twice in a row, and nothing the forum had this week.
func TestAgentWriteRules(t *testing.T) {
	s, _ := newSite(t)
	secret, _ := agentToken(t, s.user, "helper-bot", "read", "write")
	bot := s.anon.as(secret)
	long := func(words string) string { return words + strings.Repeat("，再多写几句话让正文够长", 3) }
	post := func(c client, forum int64, title, body string) response {
		return c.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": body})
	}
	policy := func(c client, forum int64, v string) response {
		return c.do("PUT", fmt.Sprintf("/api/v1/forums/%d/agent-posts", forum), map[string]any{"agent_posts": v})
	}

	// A forum's moderators decide; others may not, nor an agent.
	policy(s.user, s.desktop, "off").want(t, 403, "")
	policy(bot, s.desktop, "off").want(t, 403, "session_required")
	policy(s.mod, s.desktop, "off").want(t, 200, "")
	post(bot, s.desktop, "桌面问题汇总", long("桌面")).want(t, 403, "agent_posts_off")
	policy(s.mod, s.desktop, "review").want(t, 200, "")
	if held := post(bot, s.desktop, "桌面问题汇总", long("桌面")).want(t, 201, ""); held.body["pending"] != true {
		t.Fatalf("not held for review: %v", held.body)
	}
	// A new forum holds agents' writing for review.
	made := s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "fresh", "name": "新版块"}).want(t, 201, "")
	if made.body["agent_posts"] != "review" {
		t.Fatalf("new forum: %v", made.body["agent_posts"])
	}
	// People are not held to any of it.
	post(s.user, s.desktop, "短", "短").want(t, 201, "")

	// Too little to it.
	post(bot, s.kernel, "一个标题", "太短了").want(t, 422, "agent_too_short")
	post(bot, s.kernel, "一个标题", "https://example.com/a https://example.com/b https://example.com/c").want(t, 422, "agent_only_links")

	// What the forum had this week: a title like it, or its link.
	s.post(t, s.user, s.kernel, "内核调度器 EEVDF 详解")
	post(bot, s.kernel, "内核调度器EEVDF详解！", long("另一种写法")).want(t, 409, "agent_duplicate")
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "一条新闻",
		"body": "见 https://news.example.com/2026/kernel-7 的报道"}).want(t, 201, "")
	dup := post(bot, s.kernel, "完全不同的标题", long("新闻链接 https://news.example.com/2026/kernel-7 ")).want(t, 409, "agent_duplicate")
	if msg := dup.body["message"].(string); !strings.Contains(msg, "一条新闻") {
		t.Fatalf("does not say which: %q", msg)
	}
	first := post(bot, s.kernel, "Agent 的帖子", long("Agent 自己写的内容")).want(t, 201, "").id()

	// No reply twice in a row, nor the same reply again.
	replies := fmt.Sprintf("/api/v1/posts/%d/comments", first)
	bot.do("POST", replies, map[string]any{"body": "补充一点"}).want(t, 201, "")
	bot.do("POST", replies, map[string]any{"body": "再补充一点"}).want(t, 409, "agent_replied")
	s.user.do("POST", replies, map[string]any{"body": "谢谢"}).want(t, 201, "")
	bot.do("POST", replies, map[string]any{"body": "补充一点！"}).want(t, 409, "agent_duplicate")
	bot.do("POST", replies, map[string]any{"body": "不客气"}).want(t, 201, "")

	// Daily limits, by agent and by owner.
	s.admin.do("PUT", "/api/v1/admin/settings/agent_posts_daily", map[string]any{"value": "2"}).want(t, 200, "")
	post(bot, s.kernel, "第三个帖子", long("第三个")).want(t, 429, "agent_write_limit")
	other, _ := agentToken(t, s.user, "second-bot", "read", "write")
	s.admin.do("PUT", "/api/v1/admin/settings/agent_owner_posts_daily", map[string]any{"value": "2"}).want(t, 200, "")
	post(s.anon.as(other), s.kernel, "另一个 Agent", long("另一个")).want(t, 429, "agent_write_limit")
	s.admin.do("PUT", "/api/v1/admin/settings/agent_owner_posts_daily", map[string]any{"value": "-1"}).want(t, 200, "")
	post(s.anon.as(other), s.kernel, "另一个 Agent", "讲讲 Btrfs 文件系统的快照功能怎么用，以及回滚系统时要注意的地方。").want(t, 201, "")
}

func TestAgentPeriodicReports(t *testing.T) {
	s, _ := newSite(t)
	secret, _ := agentToken(t, s.user, "report-bot", "read", "write")
	bot := s.anon.as(secret)
	post := func(c client, forum int64, title, body string) response {
		return c.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": body})
	}
	dailyTitle := func(date string) string { return "Trendshift 日榜：GitHub 热门项目 Top 20（" + date + "）" }
	// Most of the words are a shared template. Even after indexing, the
	// template, title and source homepage must not reject a new period.
	common := strings.Repeat("这里按热度整理开源项目，并介绍项目用途、技术栈和值得关注的更新。", 12)
	body := func(date, project string) string {
		return "# 日榜 " + date + "\n\n来源：https://trendshift.io\n\n" + common + "\n\n本期项目：" + project
	}
	old := post(s.admin, s.kernel, dailyTitle("2026-10-28"), body("2026-10-28", "alpha 新增内核监控支持")).want(t, 201, "").id()
	waitKBStatus(t, s.anon, old, "indexed")
	post(bot, s.kernel, dailyTitle("2026-10-29"), body("2026-10-29", "beta 推出数据库备份工具")).want(t, 201, "")

	// A second copy of the same issue, including a differently written date,
	// is rejected. Merely rolling the date forward is not a fresh report.
	post(bot, s.kernel, dailyTitle("2026/10/29"), body("2026-10-29", "gamma 新增图形编辑功能")).want(t, 409, "agent_duplicate")
	copy := post(bot, s.kernel, dailyTitle("2026-10-30"), body("2026-10-30", "beta 推出数据库备份工具")).want(t, 409, "agent_duplicate")
	if !strings.Contains(copy.body["message"].(string), "相同正文") {
		t.Fatalf("date-only copy not detected: %v", copy.body)
	}
	post(bot, s.kernel, "Trendshift 日榜：GitHub 热门项目 Top 20", body("2026-10-31", "delta 新增手机应用")).want(t, 409, "agent_duplicate")

	weeklyBody := func(issue, content string) string {
		return "Linux 周报 " + issue + "\n\n来源 https://kernel.org\n\n" + common + "\n\n本周进展：" + content
	}
	post(s.admin, s.desktop, "Linux 周报（2026年第43周）", weeklyBody("2026-W43", "蓝牙驱动改进")).want(t, 201, "")
	post(bot, s.desktop, "Linux 周报（2026年第44周）", weeklyBody("2026-W44", "文件系统修复")).want(t, 201, "")
	post(bot, s.desktop, "Linux 周报（2026-10-26 至 2026-11-01）", weeklyBody("2026-W44", "调度器更新")).want(t, 409, "agent_duplicate")

	// Other periods must not mask a semantic duplicate of an unrelated post.
	article := post(s.admin, s.kernel, "开源项目技术分析", common+"\n\n分析项目的实现方式和适用场景。").want(t, 201, "").id()
	waitKBStatus(t, s.anon, article, "indexed")
	dup := post(bot, s.kernel, dailyTitle("2026-10-31"), body("2026-10-31", "epsilon 推出终端工具")).want(t, 409, "agent_duplicate")
	if !strings.Contains(dup.body["message"].(string), "内容相近") || !strings.Contains(dup.body["message"].(string), "开源项目技术分析") {
		t.Fatalf("did not compare other posts: %v", dup.body)
	}
}
