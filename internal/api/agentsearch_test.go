package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchOnceEngineFailures(t *testing.T) {
	for _, tc := range []struct {
		name, body          string
		wantError, wantHint bool
		results             int
	}{
		{"blocked", `{"results":[],"unresponsive_engines":[["brave","Too many requests"],["duckduckgo","CAPTCHA"]]}`, true, false, 0},
		{"partial", `{"results":[{"title":"Kernel","url":"https://kernel.org"}],"unresponsive_engines":[["brave","Too many requests"]]}`, false, true, 1},
		{"empty", `{"results":[],"unresponsive_engines":[]}`, false, false, 0},
		{"invalid links with failed engines", `{"results":[{"title":"No link"}],"unresponsive_engines":[["bing","timeout"]]}`, true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			out, err := searchOnce(context.Background(), srv.Client(), srv.URL, "Linux", "general", "")
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), "搜索") {
					t.Fatalf("expected search error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Results) != tc.results || (out.Hint != "") != tc.wantHint {
				t.Fatalf("unexpected search output: %+v", out)
			}
		})
	}
}
