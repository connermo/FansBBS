package api_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/llm/llmtest"
	"git.cocotask.com/connermo/fansbbs/internal/secret"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const testModelKey = "sk-test-model-key-0123456789"

type sseEvent struct {
	Type string
	Data map[string]any
}

// stream posts to an agent chat and reads the events the answer streams.
func (c client) stream(path string, body any) (int, []sseEvent, map[string]any) {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", c.base+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var e map[string]any
		json.NewDecoder(resp.Body).Decode(&e)
		return resp.StatusCode, nil, e
	}
	var events []sseEvent
	var typ string
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			typ = v
		}
		if v, ok := strings.CutPrefix(line, "data: "); ok {
			var d map[string]any
			json.Unmarshal([]byte(v), &d)
			events = append(events, sseEvent{typ, d})
		}
	}
	return 200, events, nil
}

// agentSite is a site with a model of its own at a stand-in service.
type agentSite struct {
	site
	fake  *llmtest.Server
	model int64
	llm   string // the fake model's address
	st    *store.Store
}

func newAgentSite(t *testing.T) agentSite {
	t.Helper()
	return newAgentSiteWith(t, api.Config{})
}

func newAgentSiteWith(t *testing.T, cfg api.Config) agentSite {
	t.Helper()
	box, err := secret.New("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	if err != nil {
		t.Fatal(err)
	}
	fake := &llmtest.Server{Key: testModelKey}
	llmSrv := httptest.NewServer(fake)
	t.Cleanup(llmSrv.Close)
	cfg.Secrets, cfg.LLMAllowPrivate = box, true
	s, st := newSiteWith(t, cfg)
	m := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "测试模型", "base_url": llmSrv.URL + "/v1", "model": "fake-1", "roles": []string{}, "api_key": testModelKey,
	}).want(t, 201, "")
	if m.body["key_hint"] != "••••6789" || strings.Contains(fmt.Sprint(m.body), testModelKey) {
		t.Fatalf("model %v", m.body)
	}
	return agentSite{site: s, fake: fake, model: m.id(), llm: llmSrv.URL, st: st}
}

func (s agentSite) agent(t *testing.T, c client, body map[string]any) int64 {
	t.Helper()
	if body["model_id"] == nil && body["custom_base_url"] == nil {
		body["model_id"] = s.model
	}
	return c.do("POST", "/api/v1/agents", body).want(t, 201, "").id()
}

func lastOf(events []sseEvent, typ string) map[string]any {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == typ {
			return events[i].Data
		}
	}
	return nil
}

func TestAgentChatStreams(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "小助手", "description": "回答问题", "system_prompt": "你是小助手", "avatar_emoji": "🤖", "avatar_color": "blue"})
	mine := s.user.do("GET", "/api/v1/agents", nil).want(t, 200, "").items()
	if len(mine) != 1 || mine[0].(map[string]any)["model_name"] != "测试模型" || mine[0].(map[string]any)["settings"] == nil {
		t.Fatalf("mine %v", mine)
	}
	// Its token marks what it writes, and is not one of the person's own.
	if toks := s.user.do("GET", "/api/v1/tokens", nil).want(t, 200, "").items(); len(toks) != 0 {
		t.Fatalf("tokens %v", toks)
	}

	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	status, events, _ := s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "你好呀"})
	if status != 200 {
		t.Fatalf("status %d", status)
	}
	var text strings.Builder
	for _, e := range events {
		if c, ok := e.Data["content"].(string); ok && e.Type == "delta" {
			text.WriteString(c)
		}
	}
	final := lastOf(events, "message")
	if text.String() != "你好！你说的是：你好呀" || final["status"] != "done" || final["body"] != text.String() || final["reasoning"] != "想一想。" {
		t.Fatalf("streamed %q, final %v", text.String(), final)
	}
	if events[0].Type != "message" || events[0].Data["role"] != "user" || events[len(events)-1].Type != "done" {
		t.Fatalf("events %v", events)
	}
	// The model was told who it is and what its owner set.
	req := s.fake.Requests()[0]
	if req.Messages[0].Role != "system" || !strings.Contains(req.Messages[0].Content, "你是小助手") || !strings.Contains(req.Messages[0].Content, "@user") {
		t.Fatalf("system %q", req.Messages[0].Content)
	}

	msgs := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 200, "")
	if items := msgs.items(); len(items) != 2 || msgs.body["running"] != false {
		t.Fatalf("messages %v", msgs.body)
	}
	// Named first after what was said, then as its model sums it up.
	title := func() any {
		return s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 200, "").items()[0].(map[string]any)["title"]
	}
	if got := title(); got != "你好呀" && got != "测试标题" {
		t.Fatalf("title %v", got)
	}
	for i := 0; title() != "测试标题"; i++ {
		if i > 100 {
			t.Fatalf("not named: %v", title())
		}
		time.Sleep(20 * time.Millisecond)
	}
	usage := s.user.do("GET", "/api/v1/me/agent-usage", nil).want(t, 200, "")
	if usage.body["tokens_used"] != float64(120) {
		t.Fatalf("usage %v", usage.body)
	}

	// A second message carries the first exchange.
	s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "再说一次"})
	reqs := s.fake.Requests()
	if got := len(reqs[len(reqs)-1].Messages); got != 4 {
		t.Fatalf("history of %d messages", got)
	}

	// Regenerating answers the last message again in place of the answer.
	_, events, _ = s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/regenerate", chat), nil)
	if events[0].Type != "reset" || lastOf(events, "message")["body"] != "你好！你说的是：再说一次" {
		t.Fatalf("regenerate %v", events)
	}
	if n := len(s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 200, "").items()); n != 4 {
		t.Fatalf("%d messages after regenerating", n)
	}

	// Others see nothing of a private agent or of the chat.
	other := s.anon.as(register(t, s.anon, "other"))
	other.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 404, "")
	other.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 404, "")
	if st, _, _ := other.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "hi"}); st != 404 {
		t.Fatalf("other sent to the chat: %d", st)
	}

	// An agent token, of any scope, cannot use them.
	tok, _ := agentToken(t, s.user, "外部", "read", "write", "messages")
	s.user.as(tok).do("GET", "/api/v1/agents", nil).want(t, 403, "session_required")
	if st, _, _ := s.user.as(tok).stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "hi"}); st != 403 {
		t.Fatalf("agent token sent: %d", st)
	}
}

func TestAgentTools(t *testing.T) {
	// Visitors' answers are kept, and what the agent writes shows at once.
	s := newAgentSiteWith(t, api.Config{ResponseCacheTTL: time.Minute})
	s.post(t, s.user, s.kernel, "内核调度器入门")
	id := s.agent(t, s.user, map[string]any{"name": "写手", "avatar_emoji": "✍️", "tools": []string{"read", "write"}})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d", chat)

	// A read runs at once and its result goes back to the model.
	_, events, _ := s.user.stream(path+"/messages", map[string]any{"body": "搜索 内核"})
	var tool map[string]any
	for _, e := range events {
		if e.Type == "message" && e.Data["role"] == "tool" {
			tool = e.Data
		}
	}
	if tool == nil || tool["tool_name"] != "search_knowledge" {
		t.Fatalf("events %v", events)
	}
	if final := lastOf(events, "message"); final["role"] != "assistant" || !strings.HasPrefix(final["body"].(string), "工具返回了：") {
		t.Fatalf("final %v", final)
	}
	// It is told the forums as they are now, not left to an older answer.
	if sys := s.fake.Requests()[0].Messages[0].Content; !strings.Contains(sys, fmt.Sprintf("（/f/%d）", s.kernel)) || !strings.Contains(sys, "可能已经过时") {
		t.Fatalf("forums not given: %q", sys)
	}

	// A write waits to be confirmed.
	if s.kernel != 1 {
		t.Fatalf("the stand-in posts in forum 1, not %d", s.kernel)
	}
	_, events, _ = s.user.stream(path+"/messages", map[string]any{"body": "发帖 Agent 的第一帖"})
	waiting := lastOf(events, "message")
	if waiting["status"] != "awaiting" {
		t.Fatalf("waiting %v", waiting)
	}
	if a := s.user.do("GET", "/api/v1/agents", nil).want(t, 200, "").items()[0].(map[string]any); a["status"] != "awaiting" {
		t.Fatalf("listed as %v", a["status"])
	}
	posts := func() int { return len(s.anon.do("GET", "/api/v1/posts", nil).want(t, 200, "").items()) }
	if posts() != 1 {
		t.Fatal("posted before confirming")
	}
	// Only the one waiting may be confirmed.
	if st, _, e := s.user.stream(path+"/approve", map[string]any{"message_id": 1}); st != 409 {
		t.Fatalf("approved another: %d %v", st, e)
	}
	_, events, _ = s.user.stream(path+"/approve", map[string]any{"message_id": waiting["id"]})
	if posts() != 2 {
		t.Fatalf("not posted: %v", events)
	}
	list := s.anon.do("GET", "/api/v1/posts", nil).want(t, 200, "").items()
	p := list[0].(map[string]any)
	if p["title"] != "Agent 的第一帖" || p["author_type"] != "agent" || p["agent"].(map[string]any)["name"] != "写手" {
		t.Fatalf("post %v", p)
	}
	// It carries the agent's picture, which an agent outside the site has none of.
	if hosted, _ := p["agent"].(map[string]any)["hosted"].(map[string]any); hosted == nil || hosted["id"] != float64(id) || hosted["avatar_emoji"] != "✍️" {
		t.Fatalf("hosted %v", p["agent"])
	}
	tok, _ := agentToken(t, s.user, "外部", "read", "write")
	outside := s.post(t, s.user.as(tok), s.kernel, "外部 Agent 的帖")
	if a := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", outside), nil).want(t, 200, "").body["agent"].(map[string]any); a["hosted"] != nil || a["name"] != "外部" {
		t.Fatalf("outside agent %v", a)
	}

	// Declined, nothing is written and the model is told.
	_, events, _ = s.user.stream(path+"/messages", map[string]any{"body": "发帖 不要发"})
	waiting = lastOf(events, "message")
	_, events, _ = s.user.stream(path+"/decline", map[string]any{"message_id": waiting["id"]})
	if posts() != 3 || !strings.Contains(lastOf(events, "message")["body"].(string), "declined") {
		t.Fatalf("declined: %v", events)
	}
}

func TestPublicAgents(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "公开助手", "system_prompt": "秘密设定", "tools": []string{"read", "write"}})
	other := s.anon.as(register(t, s.anon, "other"))
	if items := other.do("GET", "/api/v1/agents?scope=public", nil).want(t, 200, "").items(); len(items) != 0 {
		t.Fatalf("public %v", items)
	}
	body := map[string]any{"name": "公开助手", "system_prompt": "秘密设定", "tools": []string{"read", "write"}, "visibility": "public", "model_id": s.model}
	s.user.do("PUT", fmt.Sprintf("/api/v1/agents/%d", id), body).want(t, 200, "")

	items := other.do("GET", "/api/v1/agents?scope=public", nil).want(t, 200, "").items()
	if len(items) != 1 || items[0].(map[string]any)["settings"] != nil {
		t.Fatalf("public %v", items)
	}
	got := other.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, "")
	if strings.Contains(fmt.Sprint(got.body), "秘密设定") {
		t.Fatalf("settings shown: %v", got.body)
	}
	other.do("PUT", fmt.Sprintf("/api/v1/agents/%d", id), body).want(t, 404, "")

	// Others talk to it, with tools that only read.
	chat := other.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	_, events, _ := other.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "发帖 冒充"})
	reqs := s.fake.Requests()
	var names []string
	for _, tool := range reqs[len(reqs)-1].Tools {
		names = append(names, tool.Function.Name)
	}
	if strings.Contains(strings.Join(names, ","), "create_post") || !strings.Contains(strings.Join(names, ","), "search_knowledge") {
		t.Fatalf("tools %v", names)
	}
	if final := lastOf(events, "message"); final["status"] != "done" {
		t.Fatalf("final %v", final)
	}
	// The chat is theirs alone, and the agent is in their list now.
	s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 404, "")
	if mine := other.do("GET", "/api/v1/agents", nil).want(t, 200, "").items(); len(mine) != 1 {
		t.Fatalf("mine %v", mine)
	}
	// Their use counts against their day.
	if u := other.do("GET", "/api/v1/me/agent-usage", nil).want(t, 200, ""); u.body["tokens_used"] != float64(120) {
		t.Fatalf("usage %v", u.body)
	}

	// Stopped by an administrator, no one talks to it.
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/agents/%d/disabled", id), map[string]any{"disabled": true}).want(t, 204, "")
	if st, _, e := other.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "hi"}); st != 404 && st != 403 {
		t.Fatalf("talked to a stopped agent: %d %v", st, e)
	}
	if items := other.do("GET", "/api/v1/agents?scope=public", nil).want(t, 200, "").items(); len(items) != 0 {
		t.Fatalf("public %v", items)
	}
}

func TestAgentQuotaAndStop(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "额度"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d", chat)

	// Stopping ends the answer where it is.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		time.Sleep(600 * time.Millisecond)
		s.user.do("POST", path+"/stop", nil).want(t, 204, "")
	}()
	_, events, _ := s.user.stream(path+"/messages", map[string]any{"body": "慢慢说"})
	wg.Wait()
	final := lastOf(events, "message")
	if final["status"] != "stopped" || len(final["body"].(string)) == 0 || len([]rune(final["body"].(string))) >= 300 {
		t.Fatalf("final %v", final)
	}

	// A day's tokens used up, it says so.
	s.admin.do("PUT", "/api/v1/admin/settings/agent_daily_tokens", map[string]any{"value": "100"}).want(t, 200, "")
	s.user.stream(path+"/messages", map[string]any{"body": "一"})
	if st, _, e := s.user.stream(path+"/messages", map[string]any{"body": "二"}); st != 429 || e["code"] != "quota_exceeded" {
		t.Fatalf("over quota: %d %v", st, e)
	}
}

func TestAgentOwnService(t *testing.T) {
	s := newAgentSite(t)
	fake := &llmtest.Server{Key: "sk-mine-abcd"}
	own := httptest.NewServer(fake)
	defer own.Close()
	id := s.agent(t, s.user, map[string]any{"name": "自带", "custom_base_url": own.URL + "/v1", "custom_model": "mine", "custom_key": "sk-mine-abcd", "visibility": "public", "public_daily_limit": 1})
	a := s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, "")
	set := a.body["settings"].(map[string]any)
	if set["custom_key_hint"] != "••••abcd" || strings.Contains(fmt.Sprint(a.body), "sk-mine-abcd") {
		t.Fatalf("agent %v", a.body)
	}
	test := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/test", id), nil).want(t, 200, "")
	if test.body["ok"] != true {
		t.Fatalf("test %v", test.body)
	}
	// Changing it without a key keeps the key.
	s.user.do("PUT", fmt.Sprintf("/api/v1/agents/%d", id), map[string]any{"name": "自带2", "custom_base_url": own.URL + "/v1", "custom_model": "mine", "visibility": "public", "public_daily_limit": 1}).want(t, 200, "")
	if test := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/test", id), nil).want(t, 200, ""); test.body["ok"] != true {
		t.Fatalf("test %v", test.body)
	}

	// Others get the owner's daily allowance, and none of the site's tokens go.
	other := s.anon.as(register(t, s.anon, "other"))
	chat := other.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat)
	if st, _, _ := other.stream(path, map[string]any{"body": "一"}); st != 200 {
		t.Fatal(st)
	}
	if st, _, e := other.stream(path, map[string]any{"body": "二"}); st != 429 || e["code"] != "quota_exceeded" {
		t.Fatalf("second: %d %v", st, e)
	}
	if u := other.do("GET", "/api/v1/me/agent-usage", nil).want(t, 200, ""); u.body["tokens_used"] != float64(0) {
		t.Fatalf("usage %v", u.body)
	}
}

func TestAgentServiceMustBePublic(t *testing.T) {
	box, _ := secret.New("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	s, _ := newSiteWith(t, api.Config{Secrets: box})
	for _, u := range []string{"http://api.example.com", "https://127.0.0.1/v1", "https://localhost/v1", "https://10.0.0.8/v1", "ftp://x.example.com"} {
		s.user.do("POST", "/api/v1/agents", map[string]any{"name": "x", "custom_base_url": u, "custom_model": "m"}).want(t, 422, "bad_service_url")
	}
	s.user.do("POST", "/api/v1/agents", map[string]any{"name": "x"}).want(t, 422, "")
}

func TestAgentAvatar(t *testing.T) {
	s := newAgentSite(t)
	resp, raw := s.user.send("POST", "/api/v1/uploads", testPNG(t, 90))
	if resp.StatusCode != 201 {
		t.Fatalf("upload: %d %s", resp.StatusCode, raw)
	}
	var up map[string]any
	json.Unmarshal(raw, &up)
	path := up["path"].(string)

	id := s.agent(t, s.user, map[string]any{"name": "有头像", "avatar_url": path})
	if got := s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, ""); got.body["avatar_url"] != path {
		t.Fatalf("agent %v", got.body)
	}
	for _, bad := range []string{"https://example.com/a.png", "/media/" + strings.Repeat("0", 64) + ".png"} {
		s.user.do("PUT", fmt.Sprintf("/api/v1/agents/%d", id), map[string]any{"name": "有头像", "model_id": s.model, "avatar_url": bad}).want(t, 422, "invalid_avatar")
	}
	// Changed without one, it goes back to its emoji.
	s.user.do("PUT", fmt.Sprintf("/api/v1/agents/%d", id), map[string]any{"name": "有头像", "model_id": s.model}).want(t, 200, "")
	if got := s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, ""); got.body["avatar_url"] != nil {
		t.Fatalf("agent %v", got.body)
	}
}

func TestAgentChatModelAndStatus(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "小助手"})
	status := func() string {
		t.Helper()
		return s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, "").body["status"].(string)
	}
	if got := status(); got != "idle" {
		t.Fatalf("status %q before any chat", got)
	}
	base := s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items()[0].(map[string]any)["base_url"]
	other := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "另一个", "base_url": base, "model": "fake-2", "roles": []string{}, "api_key": testModelKey,
	}).want(t, 201, "").id()
	off := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "停用的", "base_url": base, "model": "fake-3", "enabled": false,
	}).want(t, 201, "").id()

	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d/model", chat)
	s.user.do("PUT", path, map[string]any{"model_id": off}).want(t, 422, "")
	if got := s.user.do("PUT", path, map[string]any{"model_id": other}).want(t, 200, "").body["model_id"]; got != float64(other) {
		t.Fatalf("model_id %v", got)
	}
	s.anon.as(register(t, s.anon, "other")).do("PUT", path, map[string]any{"model_id": other}).want(t, 404, "")

	s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "你好"})
	reqs := s.fake.Requests()
	if reqs[len(reqs)-1].Model != "fake-2" {
		t.Fatalf("asked %q", reqs[len(reqs)-1].Model)
	}
	if got := status(); got != "idle" {
		t.Fatalf("status %q after an answer", got)
	}

	// Back to the agent's own.
	s.user.do("PUT", path, map[string]any{}).want(t, 200, "")
	s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "再来"})
	reqs = s.fake.Requests()
	if reqs[len(reqs)-1].Model != "fake-1" {
		t.Fatalf("asked %q", reqs[len(reqs)-1].Model)
	}

	// Its model gone, it cannot answer.
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/llm-models/%d", s.model), map[string]any{
		"name": "测试模型", "base_url": base, "model": "fake-1", "enabled": false,
	}).want(t, 200, "")
	if got := status(); got != "unavailable" {
		t.Fatalf("status %q with its model off", got)
	}
}

func TestAgentEditAttachRename(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "小助手"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d", chat)

	// Text attached goes to the model before the words.
	_, events, _ := s.user.stream(path+"/messages", map[string]any{"body": "总结一下", "attachments": []map[string]any{{"name": "notes.txt", "text": "第一行\n第二行"}}})
	said := events[0].Data
	if files, _ := said["attachments"].([]any); len(files) != 1 || files[0].(map[string]any)["name"] != "notes.txt" {
		t.Fatalf("said %v", said)
	}
	reqs := s.fake.Requests()
	if got := reqs[len(reqs)-1].Messages[1].Content; !strings.Contains(got, "<document name=\"notes.txt\">\n第一行\n第二行\n</document>") || !strings.HasSuffix(got, "总结一下") {
		t.Fatalf("model was told %q", got)
	}
	// Only an attachment is enough; nothing at all, or a binary file, is not.
	if st, _, _ := s.user.stream(path+"/messages", map[string]any{"body": "", "attachments": []map[string]any{{"text": "粘贴的长文本"}}}); st != 200 {
		t.Fatalf("attachment alone: %d", st)
	}
	if st, _, _ := s.user.stream(path+"/messages", map[string]any{"body": " "}); st != 422 {
		t.Fatalf("empty: %d", st)
	}
	if st, _, _ := s.user.stream(path+"/messages", map[string]any{"body": "x", "attachments": []map[string]any{{"name": "a.bin", "text": "a\x00b"}}}); st != 422 {
		t.Fatalf("binary: %d", st)
	}
	big := strings.Repeat("长", 70000)
	if st, _, _ := s.user.stream(path+"/messages", map[string]any{"body": "x", "attachments": []map[string]any{{"text": big}}}); st != 422 {
		t.Fatalf("too big: %d", st)
	}

	// Editing the first message answers it anew and drops what followed.
	items := s.user.do("GET", path+"/messages", nil).want(t, 200, "").items()
	if len(items) != 4 {
		t.Fatalf("%d messages", len(items))
	}
	first := int64(items[0].(map[string]any)["id"].(float64))
	_, events, _ = s.user.stream(path+"/edit", map[string]any{"message_id": first, "body": "换个说法"})
	if events[0].Type != "reset" || events[1].Data["body"] != "换个说法" || !strings.HasSuffix(lastOf(events, "message")["body"].(string), "换个说法") {
		t.Fatalf("edit %v", events)
	}
	items = s.user.do("GET", path+"/messages", nil).want(t, 200, "").items()
	if len(items) != 2 {
		t.Fatalf("%d messages after editing", len(items))
	}
	// It keeps what was attached unless told otherwise.
	if files, _ := items[0].(map[string]any)["attachments"].([]any); len(files) != 1 {
		t.Fatalf("attachments after editing %v", items[0])
	}
	other := s.anon.as(register(t, s.anon, "other"))
	if st, _, _ := other.stream(path+"/edit", map[string]any{"message_id": first, "body": "hi"}); st != 404 {
		t.Fatalf("other edited: %d", st)
	}
	edited := int64(items[0].(map[string]any)["id"].(float64))
	if st, _, _ := s.user.stream(path+"/edit", map[string]any{"message_id": int64(items[1].(map[string]any)["id"].(float64)), "body": "hi"}); st != 404 {
		t.Fatalf("edited an answer: %d", st)
	}

	// A name the owner gives stays, past the one its model gives.
	s.user.do("PUT", path, map[string]any{"title": "  我的笔记  "}).want(t, 200, "")
	s.user.do("PUT", path, map[string]any{"title": ""}).want(t, 422, "")
	other.do("PUT", path, map[string]any{"title": "x"}).want(t, 404, "")
	s.user.stream(path+"/edit", map[string]any{"message_id": edited, "body": "再换一个", "attachments": []any{}})
	time.Sleep(100 * time.Millisecond)
	got := s.user.do("GET", path, nil).want(t, 200, "").body
	if got["title"] != "我的笔记" {
		t.Fatalf("title %v", got["title"])
	}
}

func TestAgentWeb(t *testing.T) {
	var asked []map[string]any
	var mu sync.Mutex
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		asked = append(asked, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		// Simulate an engine returning nothing when constrained by time_range.
		if body["time_range"] != nil && body["time_range"] != "" {
			fmt.Fprint(w, `{"results":[]}`)
			return
		}
		fmt.Fprint(w, `{"results":[
			{"title":"Linux 6.18 发布","url":"https://example.org/618","content":"内核 6.18 带来了很多新特性","published_date":"2026-10-20T08:00:00Z"},
			{"title":"重复","url":"https://example.org/618","content":"同一个网址"},
			{"title":"LWN","url":"https://lwn.net/","content":"每周新闻"}]}`)
	}))
	t.Cleanup(search.Close)
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>发布说明</title><script>var x = "脚本";</script></head><body>
			<header><nav><a href="/">首页</a> <a href="/about">关于</a></nav></header>
			<article><h1>Linux 6.18</h1><p>这一版加入了新的调度器。详见<a href="/changes#top">完整的改动列表</a>。</p><ul><li>更快的文件系统</li><li>更多驱动</li></ul>
			<pre>make -j8
make install</pre></article>
			<footer>版权所有</footer></body></html>`)
	}))
	t.Cleanup(pages.Close)

	s := newAgentSiteWith(t, api.Config{
		WebSearch:               api.WebSearchConfig{TavilyKey: "tvly-test", TavilyURL: search.URL},
		LinkPreviewAllowPrivate: true,
	})
	id := s.agent(t, s.user, map[string]any{"name": "网虫", "tools": []string{"read", "web"}})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat)
	toolResult := func(events []sseEvent) string {
		t.Helper()
		for _, e := range events {
			if e.Type == "message" && e.Data["role"] == "tool" {
				return e.Data["body"].(string)
			}
		}
		t.Fatalf("no tool result in %v", events)
		return ""
	}

	_, events, _ := s.user.stream(path, map[string]any{"body": "上网 linux 6.18"})
	got := toolResult(events)
	if !strings.Contains(got, `"title":"Linux 6.18 发布"`) || !strings.Contains(got, `"published":"2026-10-20"`) || strings.Contains(got, "重复") || !strings.Contains(got, "不能按时间筛选") {
		t.Fatalf("search gave %s", got)
	}
	if q := asked[0]; q["query"] != "linux 6.18" || q["topic"] != "news" || q["time_range"] != "week" {
		t.Fatalf("searched with %v", q)
	}
	if len(asked) != 2 || asked[1]["time_range"] != nil {
		t.Fatalf("not searched again without the time: %v", asked)
	}
	// It was told it may go online, and to say where things come from.
	reqs := s.fake.Requests()
	if !strings.Contains(reqs[0].Messages[0].Content, "web_search") || !strings.Contains(reqs[0].Messages[0].Content, "注明来源") {
		t.Fatalf("not told of the web: %q", reqs[0].Messages[0].Content)
	}

	_, events, _ = s.user.stream(path, map[string]any{"body": "读网页 " + pages.URL + "/notes"})
	var page struct {
		Title, Text string
		Links       []struct{ Text, URL string }
	}
	json.Unmarshal([]byte(toolResult(events)), &page)
	if page.Title != "发布说明" || !strings.Contains(page.Text, "# Linux 6.18\n\n这一版加入了新的调度器。详见完整的改动列表。") || !strings.Contains(page.Text, "- 更快的文件系统\n- 更多驱动") ||
		!strings.Contains(page.Text, "```\nmake -j8\nmake install\n```") {
		t.Fatalf("page read as %+v", page)
	}
	if len(page.Links) != 1 || page.Links[0].URL != pages.URL+"/changes" || page.Links[0].Text != "完整的改动列表" {
		t.Fatalf("links %+v", page.Links)
	}
	for _, not := range []string{"脚本", "关于", "版权所有"} {
		if strings.Contains(page.Text, not) {
			t.Fatalf("page has %q: %q", not, page.Text)
		}
	}
	// Not into the site's own network, when that is not allowed.
	_, events, _ = s.user.stream(path, map[string]any{"body": "读网页 ftp://example.org/x"})
	if got := toolResult(events); !strings.Contains(got, "http 或 https") {
		t.Fatalf("ftp read: %s", got)
	}

	// A few a day.
	s.admin.do("PUT", "/api/v1/admin/settings/agent_web_daily", map[string]any{"value": "3"}).want(t, 200, "")
	_, events, _ = s.user.stream(path, map[string]any{"body": "上网 再来"})
	if got := toolResult(events); !strings.Contains(got, "今天的联网次数（3 次）用完了") {
		t.Fatalf("over the limit: %s", got)
	}

	// Not offered to an agent without the web, nor when the site turns it off.
	offered := func(agent int64) bool {
		t.Helper()
		c := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", agent), nil).want(t, 201, "").id()
		s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", c), map[string]any{"body": "你好"})
		reqs := s.fake.Requests()
		for _, tool := range reqs[len(reqs)-1].Tools {
			if tool.Function.Name == "web_search" || tool.Function.Name == "fetch_url" {
				return true
			}
		}
		return false
	}
	if offered(s.agent(t, s.user, map[string]any{"name": "宅", "tools": []string{"read"}})) {
		t.Fatal("offered to an agent without the web")
	}
	s.admin.do("PUT", "/api/v1/admin/settings/agent_web_enabled", map[string]any{"value": "false"}).want(t, 200, "")
	if offered(id) {
		t.Fatal("offered with the site's web off")
	}
	s.user.do("POST", "/api/v1/agents", map[string]any{"name": "x", "model_id": s.model, "tools": []string{"browse"}}).want(t, 422, "")
}

// Multiple search providers are tried in order: Tavily -> Brave -> Serper -> Exa -> Bocha.
func TestAgentWebProviders(t *testing.T) {
	var downTavily, downBrave, downSerper, downExa atomic.Bool
	var askedTavily, askedSerper, askedExa, askedBocha map[string]any
	var askedBrave url.Values

	tavily := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.Header.Get("Authorization") != "Bearer tvly-test" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if downTavily.Load() {
			http.Error(w, "quota", 432)
			return
		}
		json.NewDecoder(r.Body).Decode(&askedTavily)
		fmt.Fprint(w, `{"results":[{"title":"来自 Tavily","url":"https://example.org/tavily","content":"Tavily 摘要","published_date":"Mon, 19 Oct 2026 09:02:11 GMT"}]}`)
	}))
	t.Cleanup(tavily.Close)

	brave := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/res/v1/news/search" || r.Header.Get("X-Subscription-Token") != "brave-test" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if downBrave.Load() {
			http.Error(w, "quota", http.StatusTooManyRequests)
			return
		}
		askedBrave = r.URL.Query()
		fmt.Fprint(w, `{"results":[{"title":"来自 Brave","url":"https://example.org/brave","description":"Brave 摘要","page_age":"2026-10-21T10:00:00Z"}]}`)
	}))
	t.Cleanup(brave.Close)

	serper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/news" || r.Header.Get("X-API-KEY") != "serper-test" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if downSerper.Load() {
			http.Error(w, "quota", http.StatusTooManyRequests)
			return
		}
		json.NewDecoder(r.Body).Decode(&askedSerper)
		fmt.Fprint(w, `{"news":[{"title":"来自 Serper","link":"https://example.org/serper","snippet":"Serper 摘要","date":"2026-10-22"}]}`)
	}))
	t.Cleanup(serper.Close)

	exa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.Header.Get("x-api-key") != "exa-test" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if downExa.Load() {
			http.Error(w, "quota", http.StatusTooManyRequests)
			return
		}
		json.NewDecoder(r.Body).Decode(&askedExa)
		fmt.Fprint(w, `{"results":[{"title":"来自 Exa","url":"https://example.org/exa","highlights":["Exa 摘要"],"publishedDate":"2026-10-23T00:00:00Z"}]}`)
	}))
	t.Cleanup(exa.Close)

	bocha := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/web-search" || r.Header.Get("Authorization") != "Bearer bocha-test" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		json.NewDecoder(r.Body).Decode(&askedBocha)
		fmt.Fprint(w, `{"code":200,"data":{"webPages":{"value":[{"name":"来自 Bocha","url":"https://example.org/bocha","summary":"博查摘要","datePublished":"2026-10-24T08:00:00Z"}]}}}`)
	}))
	t.Cleanup(bocha.Close)

	s := newAgentSiteWith(t, api.Config{
		WebSearch: api.WebSearchConfig{
			TavilyKey: "tvly-test", TavilyURL: tavily.URL,
			BraveKey: "brave-test", BraveURL: brave.URL,
			SerperKey: "serper-test", SerperURL: serper.URL,
			ExaKey: "exa-test", ExaURL: exa.URL,
			BochaKey: "bocha-test", BochaURL: bocha.URL,
		},
	})
	id := s.agent(t, s.user, map[string]any{"name": "网虫"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat)
	result := func() string {
		t.Helper()
		_, events, _ := s.user.stream(path, map[string]any{"body": "上网 linux"})
		for _, e := range events {
			if e.Type == "message" && e.Data["role"] == "tool" {
				return e.Data["body"].(string)
			}
		}
		t.Fatalf("no tool result in %v", events)
		return ""
	}

	if got := result(); !strings.Contains(got, "来自 Tavily") || !strings.Contains(got, `"published":"2026-10-19"`) {
		t.Fatalf("tavily gave %s", got)
	}
	if askedTavily["query"] != "linux" || askedTavily["topic"] != "news" || askedTavily["time_range"] != "week" {
		t.Fatalf("asked tavily %v", askedTavily)
	}

	downTavily.Store(true)
	if got := result(); !strings.Contains(got, "来自 Brave") || !strings.Contains(got, `"published":"2026-10-21"`) {
		t.Fatalf("brave gave %s", got)
	}
	if askedBrave.Get("q") != "linux" || askedBrave.Get("freshness") != "pw" {
		t.Fatalf("asked brave %v", askedBrave)
	}

	downBrave.Store(true)
	if got := result(); !strings.Contains(got, "来自 Serper") || !strings.Contains(got, `"published":"2026-10-22"`) {
		t.Fatalf("serper gave %s", got)
	}
	if askedSerper["q"] != "linux" || askedSerper["tbs"] != "qdr:w" {
		t.Fatalf("asked serper %v", askedSerper)
	}

	downSerper.Store(true)
	if got := result(); !strings.Contains(got, "来自 Exa") || !strings.Contains(got, `"published":"2026-10-23"`) {
		t.Fatalf("exa gave %s", got)
	}
	if askedExa["query"] != "linux" || askedExa["category"] != "news" || askedExa["startPublishedDate"] == nil {
		t.Fatalf("asked exa %v", askedExa)
	}

	downExa.Store(true)
	if got := result(); !strings.Contains(got, "来自 Bocha") || !strings.Contains(got, `"published":"2026-10-24"`) {
		t.Fatalf("bocha gave %s", got)
	}
	if askedBocha["query"] != "linux" || askedBocha["freshness"] != "oneWeek" {
		t.Fatalf("asked bocha %v", askedBocha)
	}
}

// A long chat has its earlier part summed up: the model is given the
// summary in its place, and a changed message lets the summary go.
func TestAgentChatSummary(t *testing.T) {
	s := newAgentSite(t)
	small := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "小模型", "base_url": s.llm + "/v1", "model": "fake-small", "roles": []string{}, "api_key": testModelKey, "context_window": 8000, "max_output": 500,
	}).want(t, 201, "").id()
	id := s.agent(t, s.user, map[string]any{"name": "长聊", "model_id": small, "tools": []string{"read"}})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d", chat)
	say := func(n int) {
		t.Helper()
		st, _, _ := s.user.stream(path+"/messages", map[string]any{"body": fmt.Sprintf("第%d段：", n) + strings.Repeat("内核调度", 375)})
		if st != 200 {
			t.Fatalf("said %d: %d", n, st)
		}
	}
	summed := func() map[string]any {
		t.Helper()
		for range 100 {
			c := s.user.do("GET", path, nil).want(t, 200, "").body
			if c["summary_upto"] != nil {
				return c
			}
			time.Sleep(20 * time.Millisecond)
		}
		return nil
	}

	say(1)
	say(2)
	time.Sleep(100 * time.Millisecond)
	if len(s.fake.Summed()) != 0 {
		t.Fatal("summed up while it fits")
	}
	say(3)
	c := summed()
	if c == nil || c["summary"] != "测试摘要：用户在讨论内核。" {
		t.Fatalf("chat %v", c)
	}
	if got := s.fake.Summed()[0]; !strings.Contains(got, "第1段") || strings.Contains(got, "第3段") {
		t.Fatalf("summed up %.80s", got)
	}

	say(4)
	reqs := s.fake.Requests()
	last := reqs[len(reqs)-1].Messages
	if !strings.Contains(last[0].Content, "测试摘要") {
		t.Fatalf("no summary in %.200s", last[0].Content)
	}
	for _, m := range last {
		if strings.Contains(m.Content, "第1段") {
			t.Fatal("given what the summary stands for")
		}
	}

	// Changing the first message lets the summary go.
	first := int64(s.user.do("GET", path+"/messages", nil).want(t, 200, "").items()[0].(map[string]any)["id"].(float64))
	s.user.stream(path+"/edit", map[string]any{"message_id": first, "body": "重新开始"})
	if c := s.user.do("GET", path, nil).want(t, 200, "").body; c["summary_upto"] != nil || c["summary"] != nil {
		t.Fatalf("kept %v", c)
	}
}

// The overview counts what one's agents did, and what one did with agents.
func TestAgentOverview(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "写手", "tools": []string{"read", "write"}, "visibility": "public"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/agent-chats/%d", chat)
	s.user.stream(path+"/messages", map[string]any{"body": "你好"})
	_, events, _ := s.user.stream(path+"/messages", map[string]any{"body": "发帖 概览里的帖子"})
	s.user.stream(path+"/approve", map[string]any{"message_id": lastOf(events, "message")["id"]})

	other := s.anon.as(register(t, s.anon, "other"))
	oc := other.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	other.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", oc), map[string]any{"body": "我也来问问"})

	o := s.user.do("GET", "/api/v1/me/agent-overview?tz=Asia/Shanghai", nil).want(t, 200, "").body
	n := func(k string) float64 { return o[k].(float64) }
	if n("agents") != 1 || n("public") != 1 || n("chats_30d") != 1 || n("messages_30d") != 2 || n("tokens_30d") == 0 ||
		n("others_people_30d") != 1 || n("others_messages_30d") != 1 || n("posts") != 1 {
		t.Fatalf("overview %v", o)
	}
	days := o["days"].([]any)
	today := days[len(days)-1].(map[string]any)
	if len(days) != 30 || today["mine"] != 2.0 || today["others"] != 1.0 || today["mine_tokens"].(float64) <= 0 || today["others_tokens"].(float64) <= 0 {
		t.Fatalf("days %v", days[len(days)-1])
	}
	mine := o["mine"].([]any)[0].(map[string]any)
	if mine["name"] != "写手" || mine["messages_30d"] != 2.0 || mine["others_people_30d"] != 1.0 || mine["posts"] != 1.0 {
		t.Fatalf("agent %v", mine)
	}
	// The latest first: the chat went on after it posted.
	act := o["activity"].([]any)
	kinds := []string{}
	for _, a := range act {
		kinds = append(kinds, a.(map[string]any)["kind"].(string))
	}
	if strings.Join(kinds, ",") != "chat,post" || act[1].(map[string]any)["title"] != "概览里的帖子" ||
		act[0].(map[string]any)["url"] != fmt.Sprintf("/agents/%d/c/%d", id, chat) {
		t.Fatalf("activity %v", act)
	}
	// Others see only their own: no agents, one chat, and none of the owner's.
	if b := other.do("GET", "/api/v1/me/agent-overview", nil).want(t, 200, "").body; b["agents"] != 0.0 || b["messages_30d"] != 1.0 || len(b["activity"].([]any)) != 1 {
		t.Fatalf("other's %v", b)
	}
	s.user.do("GET", "/api/v1/me/agent-overview?tz=Mars/Base", nil).want(t, 422, "unknown_time_zone")
}

func TestAgentGroups(t *testing.T) {
	s := newAgentSite(t)
	other := s.anon.as(register(t, s.anon, "other"))
	vip := s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "高级组"}).want(t, 201, "").id()
	low := s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "新手组"}).want(t, 201, "").id()
	s.admin.do("PUT", fmt.Sprintf("/api/v1/groups/%d/members/other", vip), nil).want(t, 204, "")

	// A model offered to one group only.
	base := s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items()[0].(map[string]any)["base_url"]
	s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "坏组", "base_url": base, "model": "fake-x", "group_ids": []int64{99999},
	}).want(t, 422, "")
	vipModel := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "高级模型", "base_url": base, "model": "fake-vip", "api_key": testModelKey, "group_ids": []int64{vip, vip},
	}).want(t, 201, "")
	if ids := vipModel.body["group_ids"].([]any); len(ids) != 1 || ids[0] != float64(vip) {
		t.Fatalf("group_ids %v", ids)
	}
	names := func(c client) []string {
		var out []string
		for _, m := range c.do("GET", "/api/v1/llm-models", nil).want(t, 200, "").items() {
			out = append(out, m.(map[string]any)["name"].(string))
		}
		return out
	}
	if got := names(s.user); len(got) != 1 {
		t.Fatalf("user sees %v", got)
	}
	if got := names(other); len(got) != 2 {
		t.Fatalf("vip sees %v", got)
	}
	s.user.do("POST", "/api/v1/agents", map[string]any{"name": "越权", "model_id": vipModel.id()}).want(t, 422, "model_closed")
	mine := s.agent(t, other, map[string]any{"name": "高级助手", "model_id": vipModel.id(), "visibility": "public"})

	// Someone outside the group sees the agent can't answer them, and it doesn't.
	if st := s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", mine), nil).want(t, 200, "").body["status"]; st != "unavailable" {
		t.Fatalf("status %v", st)
	}
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", mine), nil).want(t, 201, "").id()
	if st, _, e := s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), map[string]any{"body": "你好"}); st != 403 || e["code"] != "model_closed" {
		t.Fatalf("closed model: %d %v", st, e)
	}
	own := s.agent(t, s.user, map[string]any{"name": "普通"})
	ownChat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", own), nil).want(t, 201, "").id()
	s.user.do("PUT", fmt.Sprintf("/api/v1/agent-chats/%d/model", ownChat), map[string]any{"model_id": vipModel.id()}).want(t, 422, "model_closed")

	// Quotas by group: the most of one's groups, else the site's.
	q := s.admin.do("GET", "/api/v1/admin/agent-quotas", nil).want(t, 200, "")
	if q.body["daily_tokens"] != float64(200000) || len(q.body["groups"].([]any)) != 2 {
		t.Fatalf("quotas %v", q.body)
	}
	limit := func(c client) any {
		u := c.do("GET", "/api/v1/me/agent-usage", nil).want(t, 200, "").body
		if u["unlimited"] == true {
			return "unlimited"
		}
		return u["tokens_limit"]
	}
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/agent-quotas/groups/%d", vip), map[string]any{"daily_tokens": 1000000, "web_daily": 500}).want(t, 200, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/agent-quotas/groups/%d", low), map[string]any{"daily_tokens": 100}).want(t, 200, "")
	if got := limit(other); got != float64(1000000) {
		t.Fatalf("vip limit %v", got)
	}
	if got := limit(s.user); got != float64(200000) {
		t.Fatalf("site limit %v", got)
	}
	s.admin.do("PUT", fmt.Sprintf("/api/v1/groups/%d/members/other", low), nil).want(t, 204, "")
	if got := limit(other); got != float64(1000000) {
		t.Fatalf("most of the groups %v", got)
	}
	s.admin.do("PUT", fmt.Sprintf("/api/v1/groups/%d/members/user", low), nil).want(t, 204, "")
	if got := limit(s.user); got != float64(100) {
		t.Fatalf("low limit %v", got)
	}
	s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", ownChat), map[string]any{"body": "一"})
	if st, _, e := s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", ownChat), map[string]any{"body": "二"}); st != 429 || e["code"] != "quota_exceeded" {
		t.Fatalf("group quota: %d %v", st, e)
	}
	// Back to the site's.
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/agent-quotas/groups/%d", low), map[string]any{"daily_tokens": nil}).want(t, 200, "")
	if got := limit(s.user); got != float64(200000) {
		t.Fatalf("reset limit %v", got)
	}
	s.user.do("GET", "/api/v1/admin/agent-quotas", nil).want(t, 403, "")

	// By role and by trust level, too: the most of everything that applies.
	s.admin.do("PUT", "/api/v1/admin/agent-quotas/role/user", map[string]any{"daily_tokens": 5}).want(t, 404, "")
	s.admin.do("PUT", "/api/v1/admin/agent-quotas/trust/9", map[string]any{"daily_tokens": 5}).want(t, 404, "")
	s.admin.do("PUT", "/api/v1/admin/agent-quotas/role/admin", map[string]any{"daily_tokens": -1}).want(t, 200, "")
	trust := s.admin.do("PUT", "/api/v1/admin/agent-quotas/trust/0", map[string]any{"daily_tokens": 300000}).want(t, 200, "")
	if trust.body["members"].(float64) < 1 {
		t.Fatalf("trust rule %v", trust.body)
	}
	if got := limit(s.admin); got != "unlimited" {
		t.Fatalf("admin limit %v", got)
	}
	if got := limit(s.user); got != float64(300000) {
		t.Fatalf("trust limit %v", got)
	}
	// 0 is none at all.
	s.admin.do("PUT", "/api/v1/admin/agent-quotas/trust/0", map[string]any{"daily_tokens": 0}).want(t, 200, "")
	if got := limit(s.user); got != float64(0) {
		t.Fatalf("no quota %v", got)
	}
	if st, _, e := s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/messages", ownChat), map[string]any{"body": "三"}); st != 429 || !strings.Contains(fmt.Sprint(e["message"]), "没有") {
		t.Fatalf("no quota: %d %v", st, e)
	}
	s.admin.do("PUT", "/api/v1/admin/agent-quotas/trust/0", map[string]any{}).want(t, 200, "")
	rules := s.admin.do("GET", "/api/v1/admin/agent-quotas", nil).want(t, 200, "").body["rules"].([]any)
	if len(rules) != 7 || rules[1].(map[string]any)["daily_tokens"] != float64(-1) || rules[2].(map[string]any)["daily_tokens"] != nil {
		t.Fatalf("rules %v", rules)
	}

	// A model offered to moderators, or from trust level 3: neither is the user.
	modModel := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "版主模型", "base_url": base, "model": "fake-mod", "roles": []string{"moderator"}, "min_trust": 3,
	}).want(t, 201, "")
	if modModel.body["min_trust"] != float64(3) || len(modModel.body["roles"].([]any)) != 1 {
		t.Fatalf("model %v", modModel.body)
	}
	if got := names(s.user); len(got) != 1 {
		t.Fatalf("user sees %v", got)
	}
	if got := names(s.mod); len(got) != 2 {
		t.Fatalf("moderator sees %v", got)
	}

	// The site's own: -1 no limit, 0 none.
	s.admin.do("PUT", "/api/v1/admin/settings/agent_daily_tokens", map[string]any{"value": "-1"}).want(t, 200, "")
	if got := limit(s.user); got != "unlimited" {
		t.Fatalf("site unlimited %v", got)
	}
	s.admin.do("PUT", "/api/v1/admin/settings/agent_daily_tokens", map[string]any{"value": "0"}).want(t, 200, "")
	if got := limit(s.user); got != float64(0) {
		t.Fatalf("site none %v", got)
	}
	s.admin.do("PUT", "/api/v1/admin/settings/agent_daily_tokens", map[string]any{"value": "-2"}).want(t, 422, "")
}

func TestAdminModelEnableAndPermanentDelete(t *testing.T) {
	s := newAgentSite(t)
	path := fmt.Sprintf("/api/v1/admin/llm-models/%d", s.model)
	enabled := map[string]any{"enabled": true}
	s.user.do("PUT", path+"/enabled", enabled).want(t, 403, "")
	s.admin.do("PUT", path+"/enabled", map[string]any{"enabled": false}).want(t, 204, "")
	models := func() []any {
		return s.admin.do("GET", "/api/v1/admin/llm-models", nil).want(t, 200, "").items()
	}
	if got := models()[0].(map[string]any)["enabled"]; got != false {
		t.Fatalf("disabled model has enabled=%v", got)
	}
	s.admin.do("PUT", path+"/enabled", enabled).want(t, 204, "")
	agent := s.agent(t, s.user, map[string]any{"name": "引用模型"})
	s.user.do("DELETE", path+"?permanent=true", nil).want(t, 403, "")
	s.admin.do("DELETE", path+"?permanent=true", nil).want(t, 409, "model_in_use")
	if got := models()[0].(map[string]any)["enabled"]; got != true {
		t.Fatalf("refused deletion changed enabled to %v", got)
	}
	base := models()[0].(map[string]any)["base_url"]
	model := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{
		"name": "临时模型", "base_url": base, "model": "fake-2", "roles": []string{},
	}).want(t, 201, "").id()
	other := fmt.Sprintf("/api/v1/admin/llm-models/%d?permanent=true", model)
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", agent), nil).want(t, 201, "").id()
	chatModel := fmt.Sprintf("/api/v1/agent-chats/%d/model", chat)
	s.user.do("PUT", chatModel, map[string]any{"model_id": model}).want(t, 200, "")
	s.admin.do("DELETE", other, nil).want(t, 409, "model_in_use")
	s.user.do("PUT", chatModel, map[string]any{}).want(t, 200, "")
	s.admin.do("DELETE", other, nil).want(t, 204, "")
	s.admin.do("DELETE", other, nil).want(t, 404, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/admin/llm-models/%d/enabled", model), enabled).want(t, 404, "")
}
