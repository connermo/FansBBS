package api_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"os"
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

	// Recent similar titles are blocked; sharing a source link is allowed.
	s.post(t, s.user, s.kernel, "内核调度器 EEVDF 详解")
	post(bot, s.kernel, "内核调度器EEVDF详解！", long("另一种写法")).want(t, 409, "agent_duplicate")
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "一条新闻",
		"body": "见 https://news.example.com/2026/kernel-7 的报道"}).want(t, 201, "")
	post(bot, s.kernel, "完全不同的标题", long("新闻链接 https://news.example.com/2026/kernel-7 ")).want(t, 201, "")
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

func TestAgentDuplicatePolicySettings(t *testing.T) {
	s, _ := newSite(t)
	secret, _ := agentToken(t, s.user, "configurable-guard", "read", "write")
	bot := s.anon.as(secret)
	settings := "/api/v1/admin/settings/"
	set := func(key, value string) {
		t.Helper()
		s.admin.do("PUT", settings+key, map[string]any{"value": value}).want(t, 200, "")
	}
	for _, key := range []string{"agent_posts_daily", "agent_owner_posts_daily", "agent_forum_posts_daily"} {
		set(key, "-1")
	}
	defaults := map[string]string{"agent_duplicate_enabled": "true", "agent_duplicate_days": "7", "agent_duplicate_title_percent": "70", "agent_duplicate_body_percent": "92"}
	for _, item := range s.admin.do("GET", "/api/v1/admin/settings", nil).want(t, 200, "").items() {
		row := item.(map[string]any)
		if want, ok := defaults[row["key"].(string)]; ok && row["value"] != want {
			t.Fatalf("default: %v", row)
		}
	}
	s.user.do("PUT", settings+"agent_duplicate_enabled", map[string]any{"value": "false"}).want(t, 403, "")
	for key, value := range map[string]string{"agent_duplicate_days": "0", "agent_duplicate_title_percent": "0", "agent_duplicate_body_percent": "101"} {
		s.admin.do("PUT", settings+key, map[string]any{"value": value}).want(t, 422, "invalid_setting")
	}
	post := func(c client, forum int64, title, body string) response {
		t.Helper()
		return c.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": body})
	}
	set("agent_duplicate_title_percent", "100")
	set("agent_duplicate_body_percent", "100")
	body := "分析容器网络连接失败时的排查步骤，检查路由规则、地址分配和防火墙配置，并记录复现过程。"
	post(s.admin, s.kernel, "容器网络故障记录", body+"\n[参考资料](https://example.com/source)").want(t, 201, "")
	post(bot, s.kernel, "技术文档翻译计划", "组织参与者翻译技术文档，制定术语规范与校对流程，分阶段发布并收集读者的使用反馈。\n[项目来源](https://example.com/source)").want(t, 201, "")
	copied := post(bot, s.kernel, "独立分析笔记", body+"\n[参考资料](https://mirror.example.com/changed)").want(t, 409, "agent_duplicate")
	if !strings.Contains(copied.body["message"].(string), "相同正文") {
		t.Fatal(copied.body)
	}
	post(s.admin, s.desktop, "社区共建计划第一版", "讨论数据库冷备份的执行方式，说明恢复校验、数据一致性和备份文件的保留策略。").want(t, 201, "")
	post(bot, s.desktop, "社区共建计划第二版", "重新整理移动端导航层级与视觉样式，邀请用户体验页面操作并反馈触控区域的问题。").want(t, 201, "")
	set("agent_duplicate_title_percent", "40")
	similar := post(bot, s.desktop, "社区共建计划第三版", "研究服务器证书的自动续期机制，检查到期提醒和安全连接的配置，并整理维护说明。").want(t, 409, "agent_duplicate")
	if !strings.Contains(similar.body["message"].(string), "标题相近") {
		t.Fatal(similar.body)
	}
	set("agent_duplicate_title_percent", "100")
	post(s.admin, s.desktop, "内容建设检查", "社区运营规划包含内容整理、成员引导、活动组织与贡献评审，需要运营者持续跟进并公开进度。").want(t, 201, "")
	post(bot, s.desktop, "参与者协作实践", "社区运营规划包含内容整理、成员引导、活动组织与贡献评审，需要参与者协助完善并定期总结经验。").want(t, 201, "")
	set("agent_duplicate_body_percent", "50")
	similar = post(bot, s.desktop, "志愿协作建议", "社区运营规划包含内容整理、成员引导、活动组织与贡献评审，需要志愿者共同参与并及时反馈困难。").want(t, 409, "agent_duplicate")
	if !strings.Contains(similar.body["message"].(string), "正文相近") {
		t.Fatal(similar.body)
	}
	set("agent_duplicate_body_percent", "100")
	first := post(s.admin, s.kernel, "历史网络排查甲", "整理旧版网络驱动的诊断案例，记录中断异常和设备复位时的状态，供维护人员查询。").want(t, 201, "").id()
	second := post(s.admin, s.kernel, "历史磁盘排查乙", "总结存储设备的性能测试方法，分析访问延迟、读写带宽和文件系统缓存的配置。").want(t, 201, "").id()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err = conn.Exec(ctx, "UPDATE posts SET created_at=now()-interval '2 days' WHERE id=ANY($1)", []int64{first, second}); err != nil {
		t.Fatal(err)
	}
	set("agent_duplicate_days", "1")
	post(bot, s.kernel, "历史网络排查甲", "为新加入的成员安排社区介绍，说明投稿流程、交流礼仪以及可以参与的协作事项。").want(t, 201, "")
	set("agent_duplicate_days", "7")
	post(bot, s.kernel, "历史磁盘排查乙", "根据用户反馈修订新手指南，补充账户设置、通知订阅和问题提交的操作说明。").want(t, 409, "agent_duplicate")
	set("agent_duplicate_enabled", "false")
	post(bot, s.kernel, "容器网络故障记录", body+"\n[参考资料](https://example.com/source)").want(t, 201, "")
	post(bot, s.kernel, "短内容", "太短了").want(t, 422, "agent_too_short")
	for key, want := range defaults {
		row := s.admin.do("PUT", settings+key, map[string]any{"value": nil}).want(t, 200, "").body
		if row["value"] != want || row["changed"] != false {
			t.Fatalf("reset %s: %v", key, row)
		}
	}
}
