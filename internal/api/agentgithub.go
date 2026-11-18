package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func (s *Server) collectTaskGitHub(ctx context.Context, t *agentTurn, cfg *githubupdates.Config, save bool) (*githubupdates.Report, error) {
	if !slicesContains(t.agent.Settings.Tools, "web") || !s.settingBool(ctx, settingAgentWeb) {
		return nil, fmt.Errorf("GitHub 批量采集需要开启 Agent 和站点的联网权限")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	// The person whose task it is pays the same web quota as for interactive tools.
	ctx = context.WithValue(ctx, principalKey{}, &principal{Session: store.Session{User: t.user}})
	httpClient := *s.links.client
	origin, _ := url.Parse(s.links.githubAPI)
	baseRedirect := httpClient.CheckRedirect
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !strings.EqualFold(req.URL.Host, origin.Host) || req.URL.Scheme != origin.Scheme {
			return fmt.Errorf("GitHub 重定向不在原 API 地址范围内")
		}
		if baseRedirect != nil {
			if err := baseRedirect(req, via); err != nil {
				return err
			}
		}
		return s.countWeb(ctx)
	}
	client := githubupdates.Client{HTTP: &httpClient, BaseURL: s.links.githubAPI, Token: s.links.githubToken, BeforeRequest: s.countWeb}
	start := time.Now()
	report, err := client.Collect(ctx, *cfg, start)
	if err != nil {
		return nil, err
	}
	if save && t.task != nil {
		previous, err := s.store.AgentTaskGitHubSnapshots(ctx, t.task.ID, start)
		if err != nil {
			return nil, fmt.Errorf("读取 GitHub 历史快照失败")
		}
		weekly, err := s.store.AgentTaskGitHubSnapshots(ctx, t.task.ID, start.Add(-7*24*time.Hour))
		if err != nil {
			return nil, fmt.Errorf("读取 GitHub Star 基线失败")
		}
		for i := range report.Items {
			item := &report.Items[i]
			key := strings.ToLower(item.Requested)
			if snap, ok := previous[key]; ok {
				item.Previous = &snap
			}
			if snap, ok := weekly[key]; ok && item.Stars != nil && strings.EqualFold(snap.FullName, item.FullName) {
				item.WeekBaseline = &snap
				growth := *item.Stars - snap.Stars
				item.WeeklyStarGrowth = &growth
			}
			if err := s.store.SaveAgentTaskGitHubSnapshot(ctx, t.task.ID, item.Requested, start, *item); err != nil {
				item.Errors = append(item.Errors, "本次历史快照保存失败，后续增量对比可能不完整")
			}
		}
	}
	args, _ := json.Marshal(cfg)
	var failures int
	for _, item := range report.Items {
		if len(item.Errors) > 0 {
			failures++
		}
	}
	var result []byte
	if failures > 0 {
		result, _ = json.Marshal(map[string]any{"error": fmt.Sprintf("%d 个仓库采集失败或不完整", failures)})
	} else {
		result, _ = json.Marshal(report)
	}
	s.logTool(ctx, t, "collect_github_updates", string(args), string(result), time.Since(start).Milliseconds())
	return report, nil
}
