// Package llmtest is a stand-in for a chat model service, for tests and
// the walkthrough. It streams answers the way OpenAI-compatible services do,
// thinking first, and calls a tool when asked to in so many words:
//
//   - "搜索 <words>" calls search_knowledge with the words, if offered;
//   - "发帖 <title>" calls create_post in the first forum, if offered;
//   - "上网 <words>" calls web_search, and "读网页 <url>" fetch_url, if offered;
//   - "调用 <tool> <JSON arguments>" calls that tool, if offered;
//   - "慢慢说" streams slowly, for stopping;
//   - anything else is echoed back.
//
// After a tool's result it answers with what came back.
package llmtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
)

// Server answers chat completions at /v1/chat/completions.
type Server struct {
	// Key, when set, is the only API key accepted.
	Key string

	mu       sync.Mutex
	requests []Request
	summed   []string
}

// Request is what the server was asked.
type Request struct {
	Model    string        `json:"model"`
	Messages []llm.Message `json:"messages"`
	Tools    []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
	Stream bool `json:"stream"`
}

// Requests returns what was asked so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Summed is what chats were given to be summed up with, in order.
func (s *Server) Summed() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.summed...)
}

// TitleMark is in what a chat is named with, and SummaryMark in what its
// earlier part is summed up with; they must match the site's.
const (
	TitleMark   = "为一段对话起标题"
	SummaryMark = "把一段对话较早的部分整理成摘要"
)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/chat/completions") || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if s.Key != "" && r.Header.Get("Authorization") != "Bearer "+s.Key {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"Authentication Fails, Your api key is invalid","type":"authentication_error"}}`)
		return
	}
	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":{"message":"bad json"}}`, http.StatusBadRequest)
		return
	}
	// Naming a chat is answered at once, and not counted among the requests.
	if len(req.Messages) > 0 && strings.Contains(req.Messages[0].Content, TitleMark) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"「测试标题」"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
		return
	}
	// So is summing one up; what it was given is kept to be looked at.
	if len(req.Messages) > 1 && strings.Contains(req.Messages[0].Content, SummaryMark) {
		s.mu.Lock()
		s.summed = append(s.summed, req.Messages[1].Content)
		s.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"测试摘要：用户在讨论内核。"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
		return
	}
	// Memory extraction is a background request, like titling a chat.
	if len(req.Messages) > 1 && strings.HasPrefix(req.Messages[0].Content, "你整理跨对话记忆。") {
		content := `{"short":"","long":[]}`
		if strings.Contains(req.Messages[1].Content, "记忆测试偏好") {
			content = `{"short":"正在研究内核调度","long":[{"key":"回答风格","text":"用户偏好简洁的中文回答"}]}`
		}
		data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": content}, "finish_reason": "stop"}}})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
		return
	}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()

	offered := map[string]bool{}
	for _, t := range req.Tools {
		offered[t.Function.Name] = true
	}
	last := llm.Message{}
	if n := len(req.Messages); n > 0 {
		last = req.Messages[n-1]
	}

	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	send := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Fprintf(w, "data: %s\n\n", data)
		if flusher != nil {
			flusher.Flush()
		}
	}
	delta := func(d map[string]any, finish any) {
		send(map[string]any{"object": "chat.completion.chunk", "model": req.Model,
			"choices": []any{map[string]any{"index": 0, "delta": d, "finish_reason": finish}}})
	}
	finish := func(reason string) {
		delta(map[string]any{"content": ""}, reason)
		send(map[string]any{"choices": []any{}, "usage": map[string]int{"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120}})
		fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}
	words := func(text string, pause time.Duration) {
		for len(text) > 0 {
			n := 0
			for i := 0; i < 4 && n < len(text); i++ {
				_, size := utf8.DecodeRuneInString(text[n:])
				n += size
			}
			delta(map[string]any{"content": text[:n]}, nil)
			text = text[n:]
			if pause > 0 {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(pause):
				}
			}
		}
	}
	call := func(name string, args any) {
		data, _ := json.Marshal(args)
		delta(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_1", "type": "function", "function": map[string]any{"name": name, "arguments": ""}}}}, nil)
		half := len(data) / 2
		for half > 0 && !utf8.RuneStart(data[half]) {
			half-- // split between characters, as a service does
		}
		delta(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "function": map[string]any{"arguments": string(data[:half])}}}}, nil)
		delta(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "function": map[string]any{"arguments": string(data[half:])}}}}, nil)
		finish("tool_calls")
	}

	delta(map[string]any{"role": "assistant", "content": nil, "reasoning_content": "想一想。"}, nil)
	switch {
	case last.Role == "tool":
		result := last.Content
		if utf8.RuneCountInString(result) > 200 {
			result = string([]rune(result)[:200])
		}
		words("工具返回了："+result, 0)
		finish("stop")
	case last.Role == "user" && strings.HasPrefix(last.Content, "搜索") && offered["search_knowledge"]:
		call("search_knowledge", map[string]any{"query": strings.TrimSpace(strings.TrimPrefix(last.Content, "搜索"))})
	case last.Role == "user" && strings.HasPrefix(last.Content, "发帖") && offered["create_post"]:
		title := strings.TrimSpace(strings.TrimPrefix(last.Content, "发帖"))
		call("create_post", map[string]any{"forum_id": 1, "title": title, "body": "这是 Agent 代发的帖子：" + title + "。正文多写几句，好让它够长。"})
	case last.Role == "user" && strings.HasPrefix(last.Content, "上网") && offered["web_search"]:
		call("web_search", map[string]any{"query": strings.TrimSpace(strings.TrimPrefix(last.Content, "上网")), "topic": "news", "time_range": "week"})
	case last.Role == "user" && strings.HasPrefix(last.Content, "读网页") && offered["fetch_url"]:
		call("fetch_url", map[string]any{"url": strings.TrimSpace(strings.TrimPrefix(last.Content, "读网页"))})
	case last.Role == "user" && strings.HasPrefix(last.Content, "调用 ") && offered[strings.Fields(last.Content + " x")[1]]:
		rest := strings.TrimSpace(strings.TrimPrefix(last.Content, "调用 "))
		name, args, _ := strings.Cut(rest, " ")
		call(name, json.RawMessage(strings.TrimSpace(args)))
	case last.Role == "user" && strings.HasPrefix(last.Content, "慢慢说"):
		words(strings.Repeat("一二三四五六七八九十", 30), 50*time.Millisecond)
		finish("stop")
	default:
		words("你好！你说的是："+last.Content, 0)
		finish("stop")
	}
}
