// Package llm talks to chat models over the OpenAI-compatible chat
// completions API, which DeepSeek, Qwen, Kimi, OpenAI and Ollama all serve.
// Answers are streamed: the text arrives in pieces as the model writes it.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Endpoint is where a model is and how to reach it.
type Endpoint struct {
	Temperature *float64
	TopP        *float64
	BaseURL     string // such as https://api.deepseek.com or http://ollama:11434/v1
	Model       string
	APIKey      string
	Provider    *ProviderRouting
}

// ProviderRouting is the OpenRouter routing configuration for a chat request.
type ProviderRouting struct {
	Order          []string `json:"order"`
	AllowFallbacks bool     `json:"allow_fallbacks"`
}

type Message struct {
	Role    string `json:"role"` // system, user, assistant or tool
	Content string `json:"content"`
	// ReasoningContent is what a thinking model thought before it answered.
	// DeepSeek wants it back with the calls it made while a tool loop runs.
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Tool is a function the model may call.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // a JSON Schema object
}

type Request struct {
	Messages    []Message
	Tools       []Tool
	Temperature *float64
	MaxTokens   int
}

// Delta is a piece of an answer as it arrives.
type Delta struct {
	Content   string
	Reasoning string
	// ToolName is set when the model starts writing a call to a tool.
	ToolName string
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Result is a whole answer.
type Result struct {
	Content      string
	Reasoning    string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        Usage
}

// Error is a failure the model's service reported, or reaching it.
type Error struct {
	Status int // the HTTP status, 0 when there was none
	// Code is one of auth, balance, rate_limited, context_length,
	// bad_request, unavailable, timeout.
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("model service: %s (%d): %s", e.Code, e.Status, e.Message)
	}
	return fmt.Sprintf("model service: %s: %s", e.Code, e.Message)
}

// Words is what to tell a person about the failure.
func (e *Error) Words() string {
	switch e.Code {
	case "auth":
		return "模型服务拒绝了 API Key，请检查 Key 是否正确"
	case "balance":
		return "模型服务的账户余额不足"
	case "rate_limited":
		return "模型服务繁忙或请求太频繁，请稍后再试"
	case "context_length":
		return "对话太长，超出了模型能处理的长度，请开始新对话"
	case "bad_request":
		return "模型服务不接受这个请求：" + e.Message
	case "timeout":
		return "模型服务响应超时"
	}
	return "暂时无法连接模型服务"
}

// Client calls models through HTTP, which decides what may be reached.
type Client struct {
	HTTP *http.Client
}

type wireTool struct {
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

type wireFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type wireRequest struct {
	Provider      *ProviderRouting `json:"provider,omitempty"`
	Model         string           `json:"model"`
	Messages      []Message        `json:"messages"`
	Tools         []wireTool       `json:"tools,omitempty"`
	Temperature   *float64         `json:"temperature,omitempty"`
	TopP          *float64         `json:"top_p,omitempty"`
	MaxTokens     int              `json:"max_tokens,omitempty"`
	Stream        bool             `json:"stream"`
	StreamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

type wireChunk struct {
	Choices []struct {
		Delta struct {
			Content          *string `json:"content"`
			ReasoningContent *string `json:"reasoning_content"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage     `json:"usage"`
	Error *wireError `json:"error"`
}

type wireError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
}

// URL is where chat completions are asked for at base.
func URL(base string) string {
	base = strings.TrimRight(base, "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

// Stream asks the model for an answer, handing each piece to onDelta as it
// arrives. If onDelta returns an error the answer is abandoned with it.
func (c *Client) Stream(ctx context.Context, ep Endpoint, req Request, onDelta func(Delta) error) (*Result, error) {
	// Retry transient failures only before the service starts producing an answer.
	// Replaying a partially delivered response would duplicate text or tool calls.
	for attempt := 0; ; attempt++ {
		started := false
		res, err := c.streamOnce(ctx, ep, req, onDelta, &started)
		var serviceErr *Error
		if err == nil || started || attempt >= 5 || ctx.Err() != nil ||
			!errors.As(err, &serviceErr) ||
			(serviceErr.Code != "unavailable" && serviceErr.Code != "timeout" && serviceErr.Code != "rate_limited") {
			return res, err
		}
		timer := time.NewTimer(time.Second * time.Duration(1<<attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, transportError(ctx, ctx.Err())
		case <-timer.C:
		}
	}
}

func (c *Client) streamOnce(ctx context.Context, ep Endpoint, req Request, onDelta func(Delta) error, started *bool) (*Result, error) {
	body := wireRequest{Model: ep.Model, Messages: req.Messages, Temperature: req.Temperature, MaxTokens: req.MaxTokens, Stream: true}
	if body.Temperature == nil {
		body.Temperature = ep.Temperature
	}
	body.TopP = ep.TopP
	body.Provider = ep.Provider
	body.StreamOptions.IncludeUsage = true
	for _, t := range req.Tools {
		body.Tools = append(body.Tools, wireTool{Type: "function", Function: wireFunction{Name: t.Name, Description: t.Description, Parameters: t.Parameters}})
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, URL(ep.BaseURL), bytes.NewReader(data))
	if err != nil {
		return nil, &Error{Code: "bad_request", Message: err.Error()}
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Accept", "text/event-stream")
	if ep.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+ep.APIKey)
	}
	resp, err := c.HTTP.Do(hreq)
	if err != nil {
		return nil, transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return nil, statusError(resp.StatusCode, raw)
	}

	res := &Result{}
	complete := false
	var reasoning, content strings.Builder
	calls := map[int]*ToolCall{}
	var order []int
	r := bufio.NewReaderSize(resp.Body, 64<<10)
	for {
		line, err := r.ReadString('\n')
		if err != nil && line == "" {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, transportError(ctx, err)
		}
		line = strings.TrimRight(line, "\r\n")
		payload, ok := strings.CutPrefix(line, "data:")
		if !ok {
			// A service that did not stream answers with plain JSON.
			if strings.HasPrefix(line, "{") {
				return nil, statusError(http.StatusBadGateway, []byte(line))
			}
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			complete = true
			break
		}
		var chunk wireChunk
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			continue
		}
		if chunk.Error != nil {
			return nil, errorFrom(http.StatusBadGateway, chunk.Error)
		}
		if chunk.Usage != nil {
			res.Usage = *chunk.Usage
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != nil && *choice.Delta.Content != "" || choice.Delta.ReasoningContent != nil && *choice.Delta.ReasoningContent != "" || len(choice.Delta.ToolCalls) > 0 {
				*started = true
			}
			d := Delta{}
			if v := choice.Delta.ReasoningContent; v != nil && *v != "" {
				reasoning.WriteString(*v)
				d.Reasoning = *v
			}
			if v := choice.Delta.Content; v != nil && *v != "" {
				content.WriteString(*v)
				d.Content = *v
			}
			for _, tc := range choice.Delta.ToolCalls {
				call := calls[tc.Index]
				if call == nil {
					call = &ToolCall{Type: "function"}
					calls[tc.Index] = call
					order = append(order, tc.Index)
				}
				if tc.ID != "" {
					call.ID = tc.ID
				}
				// Most services send the name once; some send it again
				// with every piece.
				if tc.Function.Name != "" && tc.Function.Name != call.Function.Name {
					call.Function.Name += tc.Function.Name
					d.ToolName = call.Function.Name
				}
				call.Function.Arguments += tc.Function.Arguments
			}
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				res.FinishReason = *choice.FinishReason
				complete = true
			}
			if (d != Delta{}) && onDelta != nil {
				if err := onDelta(d); err != nil {
					return nil, err
				}
			}
		}
		if err != nil {
			break
		}
	}
	if !complete {
		return nil, transportError(ctx, io.ErrUnexpectedEOF)
	}
	res.Content, res.Reasoning = content.String(), reasoning.String()
	for i, idx := range order {
		call := *calls[idx]
		if call.ID == "" {
			call.ID = fmt.Sprintf("call_%d", i)
		}
		if strings.TrimSpace(call.Function.Arguments) == "" {
			call.Function.Arguments = "{}"
		}
		res.ToolCalls = append(res.ToolCalls, call)
	}
	return res, nil
}

func transportError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		if errors.Is(context.Cause(ctx), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &Error{Code: "timeout", Message: err.Error()}
		}
		return ctx.Err()
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) && ne.Timeout() {
		return &Error{Code: "timeout", Message: err.Error()}
	}
	return &Error{Code: "unavailable", Message: err.Error()}
}

func statusError(status int, raw []byte) error {
	var wrapped struct {
		Error *wireError `json:"error"`
	}
	if json.Unmarshal(raw, &wrapped) == nil && wrapped.Error != nil {
		return errorFrom(status, wrapped.Error)
	}
	msg := strings.TrimSpace(string(raw))
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return errorFrom(status, &wireError{Message: msg})
}

func errorFrom(status int, w *wireError) *Error {
	e := &Error{Status: status, Message: w.Message}
	lower := strings.ToLower(w.Message + " " + w.Type + " " + fmt.Sprint(w.Code))
	switch {
	case status == 401 || status == 403:
		e.Code = "auth"
	case status == 402 || strings.Contains(lower, "insufficient") && strings.Contains(lower, "balance"):
		e.Code = "balance"
	case status == 429:
		e.Code = "rate_limited"
	case strings.Contains(lower, "context") && (strings.Contains(lower, "length") || strings.Contains(lower, "window")) ||
		strings.Contains(lower, "too many tokens") || strings.Contains(lower, "maximum") && strings.Contains(lower, "token"):
		e.Code = "context_length"
	case status >= 400 && status < 500:
		e.Code = "bad_request"
	default:
		e.Code = "unavailable"
	}
	return e
}
