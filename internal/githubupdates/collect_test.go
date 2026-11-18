package githubupdates

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCollect(t *testing.T) {
	now := time.Date(2026, 11, 17, 2, 0, 0, 0, time.UTC)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("missing authorization")
		}
		if strings.HasSuffix(r.URL.Path, "/releases") {
			if r.URL.Query().Get("per_page") != "10" {
				t.Error("missing release bound")
			}
			if strings.Contains(r.URL.Path, "limited") {
				w.WriteHeader(429)
				return
			}
			json.NewEncoder(w).Encode([]map[string]any{
				{"tag_name": "v1.2.3", "html_url": "https://github.com/team/new/releases/v1.2.3", "published_at": now.Add(-time.Hour), "body": strings.Repeat("安全修复。", 15000)},
				{"tag_name": "v2.0.0-beta", "published_at": now.Add(-2 * time.Hour), "prerelease": true, "body": "breaking changes"},
				{"tag_name": "v1.2.2", "published_at": now.Add(-5 * 24 * time.Hour), "body": "old notes must not appear"},
				{"tag_name": "v9.0", "published_at": now.Add(time.Hour), "body": "future"},
				{"tag_name": "v8.0", "published_at": now, "draft": true, "body": "draft"},
			})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"full_name": "team/new", "private": false, "html_url": "https://github.com/team/new", "stargazers_count": 1234, "archived": true, "pushed_at": now})
	}))
	defer srv.Close()
	client := Client{HTTP: srv.Client(), BaseURL: srv.URL, Token: "secret"}
	report, err := client.Collect(context.Background(), Config{Repositories: []string{"team/old", "team/limited"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 4 || len(report.Items) != 2 {
		t.Fatalf("requests %d, report %+v", requests.Load(), report)
	}
	item := report.Items[0]
	if !item.Renamed || !item.Archived || item.Stars == nil || *item.Stars != 1234 || len(item.Releases) != 2 {
		t.Fatalf("repository %+v", item)
	}
	if item.Latest.Tag != "v1.2.3" || item.PreviousRelease.Tag != "v1.2.2" || !item.Releases[1].Prerelease {
		t.Fatalf("versions %+v", item)
	}
	if !item.Releases[0].NotesTruncated || !utf8.ValidString(item.Releases[0].Notes) || strings.Contains(item.Releases[0].Notes, "old notes") {
		t.Fatal("bad note truncation")
	}
	if len(report.Items[1].Errors) != 1 || report.Items[1].FullName == "" {
		t.Fatalf("partial failure %+v", report.Items[1])
	}
	if report.Items[0].WeeklyStarGrowth != nil {
		t.Fatal("invented baseline")
	}
}

func TestValidationAndQuota(t *testing.T) {
	for _, cfg := range []Config{{Repositories: []string{"../secrets"}}, {Repositories: []string{"https://github.com/a/b"}}, {Repositories: []string{"a/b"}, Days: 8}, {Repositories: make([]string, 21)}} {
		if _, err := cfg.Normalize(); err == nil {
			t.Fatalf("accepted %+v", cfg)
		}
	}
	cfg, err := (Config{Repositories: []string{" a/b ", "A/B"}}).Normalize()
	if err != nil || len(cfg.Repositories) != 1 || cfg.Days != 3 {
		t.Fatalf("config %+v, %v", cfg, err)
	}
	var attempted atomic.Int32
	client := Client{BeforeRequest: func(context.Context) error { attempted.Add(1); return context.Canceled }}
	report, err := client.Collect(context.Background(), Config{Repositories: []string{"a/b"}}, time.Now())
	if err != nil || len(report.Items[0].Errors) != 1 || attempted.Load() != 1 {
		t.Fatalf("quota result %+v, %v", report, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err = client.Collect(ctx, Config{Repositories: []string{"a/b"}}, time.Now())
	if err != nil || len(report.Items[0].Errors) == 0 {
		t.Fatalf("cancel result %+v, %v", report, err)
	}
}

func TestFullPageDoesNotImplyCompleteWindow(t *testing.T) {
	now := time.Now()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/releases") {
			w.Write([]byte(`{"private":false,"full_name":"a/b"}`))
			return
		}
		var releases []map[string]any
		for i := 0; i < 10; i++ {
			releases = append(releases, map[string]any{"tag_name": "v1.0.0", "published_at": now.Add(-time.Hour), "body": "security fix"})
		}
		json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()
	report, err := (&Client{HTTP: srv.Client(), BaseURL: srv.URL}).Collect(context.Background(), Config{Repositories: []string{"a/b"}}, now)
	if err != nil || !report.Items[0].ReleasesLimited || len(report.Items[0].Releases) != 10 {
		t.Fatalf("report %+v, %v", report, err)
	}
}

func TestPrivateRepositoryIsNeverReturned(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write([]byte(`{"full_name":"secret/private","private":true,"stargazers_count":123}`))
	}))
	defer srv.Close()
	result, err := (&Client{HTTP: srv.Client(), BaseURL: srv.URL, Token: "privileged"}).Collect(context.Background(), Config{Repositories: []string{"secret/private"}}, time.Now())
	if err != nil || requests.Load() != 1 || result.Items[0].Stars != nil || len(result.Items[0].Releases) != 0 || len(result.Items[0].Errors) != 1 {
		t.Fatalf("private repository leaked: %+v, %v", result, err)
	}
}
