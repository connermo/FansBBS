package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestImageModelRegistry(t *testing.T) {
	s := newAgentSite(t)
	var requests atomic.Int64
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+testModelKey {
			t.Errorf("image check must only read catalog: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"gpt-image-2.5-sunburst"}]}`))
	}))
	defer catalog.Close()
	body := map[string]any{
		"name": "生图模型", "base_url": catalog.URL + "/v1", "model": "gpt-image-2.5-sunburst", "roles": []string{},
		"kind": "image", "api_key": testModelKey, "supports_tools": true,
		"context_window": 65536, "max_output": 4096,
	}
	made := s.admin.do("POST", "/api/v1/admin/llm-models", body).want(t, 201, "")
	id := made.id()
	if made.body["kind"] != "image" || made.body["supports_tools"] != false || made.body["context_window"] != float64(0) || made.body["max_output"] != float64(0) {
		t.Fatalf("wrong image capabilities: %v", made.body)
	}
	for _, entry := range s.user.do("GET", "/api/v1/llm-models", nil).want(t, 200, "").items() {
		if entry.(map[string]any)["id"] == float64(id) {
			t.Fatal("image model exposed as a chat choice")
		}
	}
	images := s.user.do("GET", "/api/v1/llm-models?kind=image", nil).want(t, 200, "").items()
	if len(images) != 1 || images[0].(map[string]any)["id"] != float64(id) {
		t.Fatalf("image picker is missing its model: %v", images)
	}
	listed := s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items()
	if len(listed) != 2 {
		t.Fatalf("admin should see both types: %v", listed)
	}
	s.user.do("POST", "/api/v1/agents", map[string]any{"name": "错误选择", "model_id": id}).want(t, 422, "model_not_chat")
	agent := s.agent(t, s.user, map[string]any{"name": "聊天助手"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", agent), nil).want(t, 201, "").id()
	s.user.do("PUT", fmt.Sprintf("/api/v1/agent-chats/%d/model", chat), map[string]any{"model_id": id}).want(t, 422, "model_not_chat")
	if requests.Load() != 0 {
		t.Fatal("chat selection must not call the image provider")
	}
	tested := s.admin.do("POST", fmt.Sprintf("/api/v1/admin/llm-models/%d/test", id), nil).want(t, 200, "")
	if tested.body["ok"] != true || requests.Load() != 1 {
		t.Fatalf("catalog check failed: %v", tested.body)
	}

	// Older clients omitting kind must preserve the existing image type/key.
	delete(body, "kind")
	delete(body, "api_key")
	updated := s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/llm-models/%d", id), body).want(t, 200, "")
	if updated.body["kind"] != "image" || updated.body["key_hint"] != "••••6789" {
		t.Fatalf("type or saved key lost: %v", updated.body)
	}
	body["kind"] = "image"
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/llm-models/%d", s.model), body).want(t, 409, "model_in_use")
	body["kind"] = "unknown"
	s.admin.do("POST", "/api/v1/admin/llm-models", body).want(t, 422, "")
}
