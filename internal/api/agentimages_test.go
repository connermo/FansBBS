package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func imageChat(t *testing.T, s agentSite, handler http.HandlerFunc) (int64, int64) {
	t.Helper()
	provider := httptest.NewServer(handler)
	t.Cleanup(provider.Close)
	model := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{"name": "生图", "kind": "image", "base_url": provider.URL + "/v1", "model": "gpt-image-2.5-sunburst", "roles": []string{}, "api_key": testModelKey}).want(t, 201, "").id()
	agent := s.agent(t, s.user, map[string]any{"name": "画图助手"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", agent), nil).want(t, 201, "").id()
	return chat, model
}

func waitImage(t *testing.T, c client, id int64, status string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		out := c.do("GET", fmt.Sprintf("/api/v1/agent-images/%d", id), nil).want(t, 200, "").body
		job := out["job"].(map[string]any)
		if job["status"] != "pending" {
			if job["status"] != status {
				t.Fatalf("job=%v, want %s", job, status)
			}
			return out
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("image generation did not settle")
	return nil
}

func TestAgentImagePersistenceAndIdempotency(t *testing.T) {
	s := newAgentSite(t)
	png := testPNG(t, 12)
	var requests atomic.Int64
	chat, model := imageChat(t, s, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != "POST" || r.URL.Path != "/v1/images/generations" || r.Header.Get("Authorization") != "Bearer "+testModelKey {
			t.Errorf("unexpected provider request: %s %s", r.Method, r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(png)}}})
	})
	path := fmt.Sprintf("/api/v1/agent-chats/%d/images", chat)
	body := map[string]any{"model_id": model, "prompt": "水墨风格的山峰", "request_key": "one-picture"}
	s.anon.do("POST", path, body).want(t, 401, "")
	s.mod.do("POST", path, body).want(t, 404, "")
	first := s.user.do("POST", path, body).want(t, 201, "").body
	id := int64(first["job"].(map[string]any)["id"].(float64))
	s.mod.do("GET", fmt.Sprintf("/api/v1/agent-images/%d", id), nil).want(t, 404, "")
	// Replay while pending or complete must reuse both messages and the paid request.
	again := s.user.do("POST", path, body).want(t, 201, "").body
	if again["job"].(map[string]any)["id"] != float64(id) {
		t.Fatal("replay created another job")
	}
	finished := waitImage(t, s.user, id, "done")
	job := finished["job"].(map[string]any)
	mediaPath := job["image_path"].(string)
	resp, raw := s.anon.send("GET", mediaPath, nil)
	if resp.StatusCode != 200 || !bytes.Equal(raw, png) {
		t.Fatalf("generated media not stored: %d", resp.StatusCode)
	}
	messages := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 200, "")
	if len(messages.items()) != 2 || messages.body["running"] != false {
		t.Fatalf("bad persisted conversation: %v", messages.body)
	}
	for _, entry := range messages.items() {
		if entry.(map[string]any)["image_generated"] != true {
			t.Fatal("image messages lost their type")
		}
	}
	if !strings.Contains(fmt.Sprint(finished["messages"]), mediaPath) {
		t.Fatal("image missing from conversation")
	}
	s.user.do("POST", path, body).want(t, 201, "")
	if requests.Load() != 1 {
		t.Fatalf("billed %d requests instead of one", requests.Load())
	}
	body["prompt"] = "另一张图"
	s.user.do("POST", path, body).want(t, 409, "idempotency_key_reused")
	s.admin.do("PUT", "/api/v1/admin/settings/agent_images_daily", map[string]any{"value": "1"}).want(t, 200, "")
	body["request_key"] = "over-quota"
	s.user.do("POST", path, body).want(t, 429, "image_quota")
	if requests.Load() != 1 {
		t.Fatal("quota rejection reached the provider")
	}
	// Rewriting earlier conversation history must not reset the paid-attempt ledger.
	if err := s.st.DeleteAgentMessagesFrom(context.Background(), chat, int64(job["user_message_id"].(float64))); err != nil {
		t.Fatal(err)
	}
	s.user.do("POST", path, body).want(t, 429, "image_quota")
	body["prompt"], body["request_key"] = "水墨风格的山峰", "one-picture"
	replayed := s.user.do("POST", path, body).want(t, 201, "").body
	if replayed["job"].(map[string]any)["id"] != float64(id) || requests.Load() != 1 {
		t.Fatal("removed messages allowed a second paid request")
	}
}

func TestAgentImageStopAndFailure(t *testing.T) {
	s := newAgentSite(t)
	started, canceled := make(chan struct{}, 1), make(chan struct{}, 1)
	var fail atomic.Bool
	chat, model := imageChat(t, s, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if fail.Load() {
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString([]byte("not an image"))}}})
			return
		}
		started <- struct{}{}
		select {
		case <-r.Context().Done():
			canceled <- struct{}{}
		case <-time.After(8 * time.Second):
		}
	})
	path := fmt.Sprintf("/api/v1/agent-chats/%d/images", chat)
	body := map[string]any{"model_id": model, "prompt": "画一张图", "request_key": "stop-image"}
	created := s.user.do("POST", path, body).want(t, 201, "").body
	id := int64(created["job"].(map[string]any)["id"].(float64))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("provider not called")
	}
	body["request_key"] = "busy"
	s.user.do("POST", path, body).want(t, 409, "agent_busy")
	s.user.do("POST", fmt.Sprintf("/api/v1/agent-chats/%d/stop", chat), nil).want(t, 204, "")
	stopped := waitImage(t, s.user, id, "stopped")
	if stopped["messages"].([]any)[1].(map[string]any)["error"] != nil {
		t.Fatal("stopped generation shown as an error")
	}
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("provider request was not canceled")
	}
	fail.Store(true)
	body["request_key"] = "invalid-image"
	created = s.user.do("POST", path, body).want(t, 201, "").body
	id = int64(created["job"].(map[string]any)["id"].(float64))
	waitImage(t, s.user, id, "error")
	running, err := s.st.AgentChatRunning(context.Background(), chat)
	if err != nil || running {
		t.Fatalf("failed job still locks chat: %v %v", running, err)
	}
}
