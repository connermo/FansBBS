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
