package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestModelDiscovery(t *testing.T) {
	s := newAgentSite(t)
	var calls atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer discovery-secret" {
			t.Errorf("wrong catalog request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"chat-b"},{"id":"chat-a"},{"id":"chat-a"}]}`))
	}))
	defer provider.Close()
	body := map[string]any{"base_url": provider.URL + "/v1", "api_key": "discovery-secret"}
	s.user.do("POST", "/api/v1/admin/llm-models/discover", body).want(t, 403, "")
	if calls.Load() != 0 {
		t.Fatal("non-admin reached provider")
	}
	before := len(s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items())
	items := s.admin.do("POST", "/api/v1/admin/llm-models/discover", body).want(t, 200, "").items()
	if len(items) != 2 || items[0].(map[string]any)["id"] != "chat-a" {
		t.Fatalf("unexpected catalog: %v", items)
	}
	after := len(s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items())
	if before != after {
		t.Fatal("discovery saved models before selection")
	}
	body["base_url"] = "file:///etc/passwd"
	s.admin.do("POST", "/api/v1/admin/llm-models/discover", body).want(t, 422, "bad_service_url")
}

func TestModelSamplingSettings(t *testing.T) {
	s := newAgentSite(t)
	body := map[string]any{"name": "sampling", "base_url": "https://example.com/v1", "model": "m", "temperature": 0.0, "top_p": 0.9}
	made := s.admin.do("POST", "/api/v1/admin/llm-models", body).want(t, 201, "")
	if made.body["temperature"] != 0.0 || made.body["top_p"] != 0.9 {
		t.Fatalf("settings lost: %v", made.body)
	}
	path := fmt.Sprintf("/api/v1/admin/llm-models/%d", made.id())
	got := s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items()
	found := false
	for _, item := range got {
		m := item.(map[string]any)
		if m["name"] == "sampling" {
			found = m["temperature"] == 0.0 && m["top_p"] == 0.9
		}
	}
	if !found {
		t.Fatal("saved sampling settings missing")
	}
	body["temperature"], body["top_p"] = nil, nil
	updated := s.admin.do("PUT", path, body).want(t, 200, "")
	if updated.body["temperature"] != nil || updated.body["top_p"] != nil {
		t.Fatal("cannot reset provider defaults")
	}
	body["top_p"] = 1.1
	s.admin.do("POST", "/api/v1/admin/llm-models", body).want(t, 422, "")
	body["top_p"], body["temperature"] = 0.5, 3
	s.admin.do("POST", "/api/v1/admin/llm-models", body).want(t, 422, "")
}

func TestOpenRouterModelRoutingSettings(t *testing.T) {
	s := newAgentSite(t)
	body := map[string]any{
		"name": "OpenRouter", "base_url": "https://openrouter.ai/api/v1", "model": "deepseek/deepseek-v4.1-flash-1017",
		"openrouter_endpoint": " inference-net/us ",
	}
	made := s.admin.do("POST", "/api/v1/admin/llm-models", body).want(t, 201, "")
	if made.body["openrouter_endpoint"] != "inference-net/us" || made.body["openrouter_allow_fallbacks"] != false {
		t.Fatalf("unexpected default routing: %v", made.body)
	}
	path := fmt.Sprintf("/api/v1/admin/llm-models/%d", made.id())
	visibleToUser := func() bool {
		for _, item := range s.user.do("GET", "/api/v1/llm-models", nil).want(t, 200, "").items() {
			if item.(map[string]any)["id"] == float64(made.id()) {
				return true
			}
		}
		return false
	}
	if roles, ok := made.body["roles"].([]any); !ok || len(roles) != 1 || roles[0] != "admin" || visibleToUser() {
		t.Fatalf("new model is not restricted to administrators: %v", made.body)
	}
	delete(body, "openrouter_endpoint")
	body["openrouter_allow_fallbacks"] = true
	updated := s.admin.do("PUT", path, body).want(t, 200, "")
	if updated.body["openrouter_endpoint"] != "inference-net/us" || updated.body["openrouter_allow_fallbacks"] != true || visibleToUser() {
		t.Fatalf("updating routing did not preserve the endpoint and access: %v", updated.body)
	}
	body["roles"] = []string{}
	s.admin.do("PUT", path, body).want(t, 200, "")
	if !visibleToUser() {
		t.Fatal("explicitly opening the model did not make it visible")
	}
	body["base_url"] = "https://example.com/v1"
	body["openrouter_endpoint"] = "inference-net/us"
	s.admin.do("PUT", path, body).want(t, 422, "bad_openrouter_endpoint")
	body["base_url"] = "https://openrouter.ai/api/v1"
	body["openrouter_endpoint"] = "inference-net//us"
	s.admin.do("PUT", path, body).want(t, 422, "bad_openrouter_endpoint")
	body["openrouter_endpoint"] = ""
	cleared := s.admin.do("PUT", path, body).want(t, 200, "")
	if cleared.body["openrouter_endpoint"] != "" || cleared.body["openrouter_allow_fallbacks"] != false {
		t.Fatalf("routing was not cleared: %v", cleared.body)
	}
}
