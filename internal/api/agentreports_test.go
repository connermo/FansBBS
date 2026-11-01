package api

import "testing"

func TestPostReportPeriod(t *testing.T) {
	for _, tt := range []struct {
		title, series, period string
	}{
		{"Trendshift 日榜：GitHub 热门项目 Top 20（2026-10-29）", "trendshiftgithub热门项目top20", "day:2026-10-29"},
		{"Trendshift 日榜：GitHub 热门项目 Top 20（2026/10/29）", "trendshiftgithub热门项目top20", "day:2026-10-29"},
		{"AI 日报（2026年10月29日）", "ai", "day:2026-10-29"},
		{"Linux 周报（2026-10-26 至 2026-11-01）", "linux", "week:2026-W44"},
		{"Linux 周报（2026年第44周）", "linux", "week:2026-W44"},
		{"Linux Weekly 2026-W44", "linux", "week:2026-W44"},
		{"Linux 周报 第 43 期", "linux", "week:issue:43"},
		{"Linux 日报 第12期", "linux", "day:issue:12"},
		{"Linux 发布计划 2026-10-29", "", ""},
		{"Linux 日报", "", ""},
		{"Linux 日报 2026-02-30", "", ""},
		{"Linux 周报 2025-W53", "", ""},
		{"Linux 日报 2026-10-28 至 2026-10-29", "", ""},
	} {
		t.Run(tt.title, func(t *testing.T) {
			got := postReportPeriod(tt.title)
			if got.series != tt.series || got.period != tt.period {
				t.Fatalf("%q = %+v, want series %q, period %q", tt.title, got, tt.series, tt.period)
			}
		})
	}
}

func TestReportPeriodContent(t *testing.T) {
	old := "# Linux 日报 2026年10月28日\n\n项目 alpha 更新，新增 25 个功能。"
	dateOnly := "# Linux 日报 2026-10-29\n\n项目 alpha 更新，新增 25 个功能。"
	newContent := "# Linux 日报 2026-10-29\n\n项目 beta 更新，新增 30 个功能。"
	if bareWords(withoutReportPeriods(old)) != bareWords(withoutReportPeriods(dateOnly)) {
		t.Fatal("changing only the date must not count as new content")
	}
	if bareWords(withoutReportPeriods(old)) == bareWords(withoutReportPeriods(newContent)) {
		t.Fatal("new projects and metrics must remain distinct")
	}
	if postReportPeriod("Linux 日报 2026-10-29").sameSeries(postReportPeriod("AI 日报 2026-10-28")) {
		t.Fatal("unrelated series must still be compared normally")
	}
	if !postReportPeriod("Trendshift 日榜：GitHub 热门项目 Top 25（2026-10-29）").sameSeries(postReportPeriod("Trendshift 日榜：GitHub 热门项目 Top 20（2026-10-28）")) {
		t.Fatal("changing a ranking's length must not break its report series")
	}
}
