package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchProvidersGeneralAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		wantPath string
		body     string
		fn       func(context.Context, *http.Client, string, string, string, string, string) (*webSearchOut, error)
	}{
		{
			name:     "tavily",
			wantPath: "/search",
			body:     `{"results":[{"title":"Kernel","url":"https://kernel.org","content":"Linux kernel","published_date":"2026-11-30"},{"title":"Dup","url":"https://kernel.org","content":"dup"}]}`,
			fn:       tavilySearch,
		},
		{
			name:     "brave",
			wantPath: "/res/v1/web/search",
			body:     `{"web":{"results":[{"title":"Kernel","url":"https://kernel.org","description":"Linux kernel","page_age":"2026-11-30T08:00:00Z"}]}}`,
			fn:       braveSearch,
		},
		{
			name:     "serper",
			wantPath: "/search",
			body:     `{"organic":[{"title":"Kernel","link":"https://kernel.org","snippet":"Linux kernel","date":"2026-11-30"}]}`,
			fn:       serperSearch,
		},
		{
			name:     "exa",
			wantPath: "/search",
			body:     `{"results":[{"title":"Kernel","url":"https://kernel.org","text":"Linux kernel","publishedDate":"2026-11-30T00:00:00Z"}]}`,
			fn:       exaSearch,
		},
		{
			name:     "bocha",
			wantPath: "/v1/web-search",
			body:     `{"code":200,"data":{"webPages":{"value":[{"name":"Kernel","url":"https://kernel.org","snippet":"Linux kernel","datePublished":"2026-11-30T00:00:00Z"}]}}}`,
			fn:       bochaSearch,
		},
	} {
		t.Run(tc.name+"/ok", func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.wantPath {
					t.Errorf("path = %q, want %q", r.URL.Path, tc.wantPath)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			out, err := tc.fn(context.Background(), srv.Client(), srv.URL, "test-key", "Linux", "general", "day")
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Results) != 1 || out.Results[0].Title != "Kernel" || out.Results[0].URL != "https://kernel.org" || out.Results[0].Published != "2026-11-30" {
				t.Fatalf("unexpected output: %+v", out)
			}
		})
		t.Run(tc.name+"/http_error", func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "rate limited", http.StatusTooManyRequests)
			}))
			defer srv.Close()
			_, err := tc.fn(context.Background(), srv.Client(), srv.URL, "test-key", "Linux", "general", "")
			if err == nil || !strings.Contains(err.Error(), "搜索服务出错了") {
				t.Fatalf("expected search error, got %v", err)
			}
		})
	}
}
