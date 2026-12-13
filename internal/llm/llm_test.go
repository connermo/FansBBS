package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
	"git.cocotask.com/connermo/fansbbs/internal/llm/llmtest"
)

func TestStreamText(t *testing.T) {
	fake := &llmtest.Server{Key: "k"}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := &llm.Client{HTTP: srv.Client()}
	var pieces []string
	res, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: srv.URL + "/v1", Model: "m", APIKey: "k"},
		llm.Request{Messages: []llm.Message{{Role: "user", Content: "你好呀"}}},
		func(d llm.Delta) error {
			if d.Content != "" {
				pieces = append(pieces, d.Content)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "你好！你说的是：你好呀" || strings.Join(pieces, "") != res.Content || len(pieces) < 2 {
		t.Fatalf("content %q in %d pieces", res.Content, len(pieces))
	}
	if res.Reasoning != "想一想。" || res.FinishReason != "stop" || res.Usage.PromptTokens != 100 {
		t.Fatalf("result %+v", res)
	}
}

func TestStreamToolCall(t *testing.T) {
	srv := httptest.NewServer(&llmtest.Server{})
	defer srv.Close()
	c := &llm.Client{HTTP: srv.Client()}
	tools := []llm.Tool{{Name: "search_knowledge", Parameters: json.RawMessage(`{"type":"object"}`)}}
	res, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: srv.URL + "/v1", Model: "m"},
		llm.Request{Messages: []llm.Message{{Role: "user", Content: "搜索 systemd 开机"}}, Tools: tools}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Function.Name != "search_knowledge" || res.FinishReason != "tool_calls" {
		t.Fatalf("calls %+v", res)
	}
	var args struct{ Query string }
	if err := json.Unmarshal([]byte(res.ToolCalls[0].Function.Arguments), &args); err != nil || args.Query != "systemd 开机" {
		t.Fatalf("arguments %q: %v", res.ToolCalls[0].Function.Arguments, err)
	}
}

// In-memory HTTP keeps retry timers inside synctest's virtual clock.
type retryTransport http.HandlerFunc

func (h retryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h(w, req)
	return w.Result(), nil
}

func TestStreamErrors(t *testing.T) {
	srv := httptest.NewServer(&llmtest.Server{Key: "right"})
	defer srv.Close()
	c := &llm.Client{HTTP: srv.Client()}
	_, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: srv.URL + "/v1", Model: "m", APIKey: "wrong"},
		llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}}, nil)
	var e *llm.Error
	if !errors.As(err, &e) || e.Code != "auth" || e.Words() == "" {
		t.Fatalf("err %v", err)
	}

	synctest.Test(t, func(t *testing.T) {
		client := llm.Client{HTTP: &http.Client{Transport: retryTransport(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error":{"message":"slow down"}}`))
		})}}
		start := time.Now()
		_, err := client.Stream(context.Background(), llm.Endpoint{BaseURL: "https://model.test", Model: "m"}, llm.Request{}, nil)
		if !errors.As(err, &e) || e.Code != "rate_limited" {
			t.Fatalf("err %v", err)
		}
		if elapsed := time.Since(start); elapsed != 31*time.Second {
			t.Fatalf("total retry delay = %v", elapsed)
		}
	})

	long := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"This model's maximum context length is 65536 tokens"}}`))
	}))
	defer long.Close()
	_, err = c.Stream(context.Background(), llm.Endpoint{BaseURL: long.URL, Model: "m"}, llm.Request{}, nil)
	if !errors.As(err, &e) || e.Code != "context_length" {
		t.Fatalf("err %v", err)
	}
}

// TestRealModel talks to a real service when TEST_LLM_URL, TEST_LLM_MODEL
// and TEST_LLM_KEY say which.
func TestRealModel(t *testing.T) {
	url := os.Getenv("TEST_LLM_URL")
	if url == "" {
		t.Skip("TEST_LLM_URL not set")
	}
	c := &llm.Client{HTTP: http.DefaultClient}
	res, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: url, Model: os.Getenv("TEST_LLM_MODEL"), APIKey: os.Getenv("TEST_LLM_KEY")},
		llm.Request{Messages: []llm.Message{{Role: "user", Content: "只回答一个字：好"}}, MaxTokens: 400}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("answer %q, reasoning %d bytes, usage %+v", res.Content, len(res.Reasoning), res.Usage)
	if res.Content == "" {
		t.Fatal("no answer")
	}
}

func TestModelSamplingDefaults(t *testing.T) {
	for _, override := range []bool{false, true} {
		t.Run(map[bool]string{false: "model defaults", true: "agent override"}[override], func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				want := 0.0
				if override {
					want = 0.7
				}
				if body["temperature"] != want || body["top_p"] != 0.9 {
					t.Errorf("wrong sampling parameters: %v", body)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			}))
			defer srv.Close()
			temp, topP, own := 0.0, 0.9, 0.7
			req := llm.Request{}
			if override {
				req.Temperature = &own
			}
			c := &llm.Client{HTTP: srv.Client()}
			_, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: srv.URL, Model: "m", Temperature: &temp, TopP: &topP}, req, nil)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOpenRouterProviderRouting(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider *llm.ProviderRouting
		want     string
	}{
		{name: "automatic"},
		{name: "pinned", provider: &llm.ProviderRouting{Order: []string{"inference-net/us"}}, want: `{"order":["inference-net/us"],"allow_fallbacks":false}`},
		{name: "fallback", provider: &llm.ProviderRouting{Order: []string{"inference-net/us"}, AllowFallbacks: true}, want: `{"order":["inference-net/us"],"allow_fallbacks":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const model = "deepseek/deepseek-v4.1-flash-1017"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if string(body["provider"]) != tc.want || string(body["model"]) != `"`+model+`"` {
					t.Errorf("unexpected model or provider: %s, %s", body["model"], body["provider"])
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			}))
			defer srv.Close()
			c := &llm.Client{HTTP: srv.Client()}
			if _, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: srv.URL, Model: model, Provider: tc.provider}, llm.Request{}, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStreamRecovery(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		attempts  int
		wantError bool
	}{
		{"temporary gateway failure", 502, "gateway unavailable", 2, false},
		{"rate limit", 429, "busy", 2, false},
		{"empty truncated stream", 200, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n", 2, false},
		{"partial answer", 200, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n", 1, true},
		{"partial tool arguments", 200, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"{\"}}]}}]}\n\n", 1, true},
		{"invalid key", 401, "invalid key", 1, true},
		{"retry limit", 503, "busy", 6, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				attempts := 0
				transport := retryTransport(func(w http.ResponseWriter, r *http.Request) {
					attempts++
					if attempts == 1 || tc.name == "retry limit" {
						w.WriteHeader(tc.status)
						w.Write([]byte(tc.body))
						return
					}
					w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"recovered\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
				})
				c := &llm.Client{HTTP: &http.Client{Transport: transport}}
				res, err := c.Stream(context.Background(), llm.Endpoint{BaseURL: "https://model.test"}, llm.Request{}, nil)
				if (err != nil) != tc.wantError || attempts != tc.attempts {
					t.Fatalf("attempts %d, result %+v, error %v", attempts, res, err)
				}
				if !tc.wantError && res.Content != "recovered" {
					t.Fatalf("result %+v", res)
				}
			})
		})
	}
}

func TestStreamCancelDuringRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(503)
		cancel()
	}))
	defer srv.Close()
	c := &llm.Client{HTTP: srv.Client()}
	_, err := c.Stream(ctx, llm.Endpoint{BaseURL: srv.URL}, llm.Request{}, nil)
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
}
