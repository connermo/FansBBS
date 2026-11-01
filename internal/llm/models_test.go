package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckImageModelCatalog(t *testing.T) {
	for _, tt := range []struct {
		name, response, code string
		status               int
	}{
		{"available", `{"data":[{"id":"gpt-image-2.5-sunburst"}]}`, "", 200},
		{"not listed", `{"data":[{"id":"chat-model"}]}`, "bad_request", 200},
		{"invalid catalog", `<html>not JSON</html>`, "unavailable", 200},
		{"invalid key", `{"error":{"message":"Invalid API key"}}`, "auth", 401},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-key" {
					t.Errorf("wrong catalog request: %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.response))
			}))
			defer srv.Close()
			client := &Client{HTTP: srv.Client()}
			err := client.CheckModel(context.Background(), Endpoint{BaseURL: srv.URL + "/v1/", Model: "gpt-image-2.5-sunburst", APIKey: "test-key"})
			if tt.code == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var modelErr *Error
				if !errors.As(err, &modelErr) || modelErr.Code != tt.code || strings.Contains(err.Error(), "test-key") {
					t.Fatalf("got %v, want %s without secrets", err, tt.code)
				}
			}
		})
	}
}

func TestListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		w.Write([]byte(`{"data":[{"id":"z"},{"id":"a"},{"id":"z"},{"id":""}]}`))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client()}
	for _, suffix := range []string{"/v1/", "/v1/models", "/v1/chat/completions"} {
		items, err := c.ListModels(context.Background(), Endpoint{BaseURL: srv.URL + suffix, APIKey: "secret"})
		if err != nil || len(items) != 2 || items[0].ID != "a" || items[1].ID != "z" {
			t.Fatalf("catalog: %v, %v", items, err)
		}
	}
}

func TestCatalogContextLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"a","context_length":131072},{"id":"b","context_window":32768},{"id":"c","context_length":1000000,"top_provider":{"context_length":200000}},{"id":"d"},{"id":"e","context_window":-1}]}`))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client()}
	items, err := c.ListModels(context.Background(), Endpoint{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{131072, 32768, 200000, 0, 0} {
		if items[i].ContextWindow != want {
			t.Errorf("%s context: got %d want %d", items[i].ID, items[i].ContextWindow, want)
		}
	}
}
