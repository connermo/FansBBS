package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// The first provider request is held so commands can be sent deterministically
// while a run is active. The remaining requests use the usual model stand-in.
func instructionChat(t *testing.T, s agentSite) (string, <-chan struct{}, func()) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	var first atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if first.CompareAndSwap(false, true) {
			close(entered)
			select {
			case <-r.Context().Done():
				return
			case <-release:
			}
		}
		s.fake.ServeHTTP(w, r)
	}))
	t.Cleanup(func() { unblock(); provider.Close() })
	id := s.agent(t, s.user, map[string]any{"name": "可补充助手", "custom_base_url": provider.URL + "/v1", "custom_model": "fake-1", "custom_key": testModelKey})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	return fmt.Sprintf("/api/v1/agent-chats/%d", chat), entered, unblock
}
func awaitInstructionTest(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for agent")
	}
}

func TestAgentSupplementInstructions(t *testing.T) {
	for _, tool := range []bool{false, true} {
		t.Run(fmt.Sprint("tool=", tool), func(t *testing.T) {
			s := newAgentSite(t)
			path, entered, release := instructionChat(t, s)
			done := make(chan struct{})
			var events []sseEvent
			go func() {
				defer close(done)
				words := "原来的任务"
				if tool {
					words = "调用 list_forums {}"
				}
				_, events, _ = s.user.stream(path+"/messages", map[string]any{"body": words})
			}()
			awaitInstructionTest(t, entered)
			q := s.user.do("POST", path+"/instructions", map[string]any{"body": "增加手机端支持", "attachments": []map[string]any{{"name": "范围.md", "text": "保留原目标"}}}).want(t, 201, "")
			qpath := fmt.Sprintf("%s/instructions/%d", path, q.id())
			s.user.do("PUT", qpath, map[string]any{"body": "只处理手机端"}).want(t, 200, "")
			withdrawn := s.user.do("POST", path+"/instructions", map[string]any{"body": "不应执行"}).want(t, 201, "")
			s.user.do("DELETE", fmt.Sprintf("%s/instructions/%d", path, withdrawn.id()), nil).want(t, 204, "")
			s.mod.do("GET", path+"/instructions", nil).want(t, 404, "")
			release()
			awaitInstructionTest(t, done)
			if final := lastOf(events, "message"); !strings.Contains(fmt.Sprint(final["body"]), "只处理手机端") {
				t.Fatalf("final: %v", final)
			}
			items := s.user.do("GET", path+"/instructions", nil).want(t, 200, "").items()
			if len(items) != 1 || items[0].(map[string]any)["status"] != "received" {
				t.Fatalf("instructions: %v", items)
			}
			s.user.do("PUT", qpath, map[string]any{"body": "太晚了"}).want(t, 409, "instruction_received")
			s.user.do("DELETE", qpath, nil).want(t, 409, "instruction_received")
			s.user.do("POST", path+"/instructions", map[string]any{"body": "已结束"}).want(t, 409, "instruction_unavailable")
			reqs := s.fake.Requests()
			last := reqs[len(reqs)-1]
			found := false
			for i, m := range last.Messages {
				if strings.Contains(m.Content, "只处理手机端") && m.Role == "user" {
					found = true
					if !strings.Contains(m.Content, "保留原目标") {
						t.Fatal("attachment lost")
					}
				}
				if m.Role == "assistant" && len(m.ToolCalls) > 0 {
					if i+1 >= len(last.Messages) || last.Messages[i+1].Role != "tool" {
						t.Fatal("instruction split tool results")
					}
				}
			}
			if !found {
				t.Fatal("instruction missing from model history")
			}
		})
	}
}
func TestAgentInterruptInstructions(t *testing.T) {
	s := newAgentSite(t)
	path, entered, release := instructionChat(t, s)
	defer release()
	done := make(chan struct{})
	var events []sseEvent
	go func() {
		defer close(done)
		_, events, _ = s.user.stream(path+"/messages", map[string]any{"body": "保持等待"})
	}()
	awaitInstructionTest(t, entered)
	s.user.do("POST", path+"/instructions", map[string]any{"body": "改成新的方向", "interrupt": true}).want(t, 201, "")
	awaitInstructionTest(t, done)
	if final := lastOf(events, "message"); !strings.Contains(fmt.Sprint(final["body"]), "改成新的方向") {
		t.Fatalf("final: %v", final)
	}
	stopped := false
	for _, e := range events {
		if e.Type == "message" && e.Data["status"] == "stopped" {
			stopped = true
		}
	}
	if !stopped {
		t.Fatal("original request was not stopped")
	}
}
func TestAgentInstructionFinishRace(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "竞争"})
	chat := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", id), nil).want(t, 201, "").id()
	ctx := context.Background()
	for range 20 {
		claimed, err := s.st.ClaimAgentChat(ctx, chat)
		if err != nil || !claimed {
			t.Fatal(claimed, err)
		}
		start := make(chan struct{})
		done := make(chan struct{})
		var qerr error
		go func() {
			defer close(done)
			<-start
			_, qerr = s.st.QueueAgentInstruction(ctx, store.AgentInstruction{ChatID: chat, Body: "不能遗漏"})
		}()
		close(start)
		idle, err := s.st.ReleaseAgentChatIfNoInstructions(ctx, chat)
		if err != nil {
			t.Fatal(err)
		}
		<-done
		if qerr == nil && idle {
			t.Fatal("accepted instruction was stranded after release")
		}
		if qerr != nil && qerr != store.ErrInstructionUnavailable {
			t.Fatal(qerr)
		}
		if !idle {
			items, err := s.st.TakeAgentInstructions(ctx, chat)
			if err != nil || len(items) != 1 {
				t.Fatalf("instruction drain: %v %v", items, err)
			}
		}
		s.st.ReleaseAgentChat(ctx, chat)
	}
}

func TestAgentStopKeepsPendingInstructions(t *testing.T) {
	s := newAgentSite(t)
	path, entered, release := instructionChat(t, s)
	defer release()
	done := make(chan struct{})
	go func() { defer close(done); s.user.stream(path+"/messages", map[string]any{"body": "原任务"}) }()
	awaitInstructionTest(t, entered)
	q := s.user.do("POST", path+"/instructions", map[string]any{"body": "停止后仍保留"}).want(t, 201, "")
	s.mod.do("POST", path+"/instructions", map[string]any{"body": "越权指令"}).want(t, 404, "")
	s.mod.do("PUT", fmt.Sprintf("%s/instructions/%d", path, q.id()), map[string]any{"body": "越权修改"}).want(t, 404, "")
	s.mod.do("DELETE", fmt.Sprintf("%s/instructions/%d", path, q.id()), nil).want(t, 404, "")
	s.user.do("POST", path+"/stop", nil).want(t, 204, "")
	awaitInstructionTest(t, done)
	items := s.user.do("GET", path+"/instructions", nil).want(t, 200, "").items()
	if items[0].(map[string]any)["status"] != "pending" {
		t.Fatal("stop consumed pending instruction")
	}
	_, events, _ := s.user.stream(path+"/messages", map[string]any{"body": "继续"})
	if final := lastOf(events, "message"); !strings.Contains(fmt.Sprint(final["body"]), "停止后仍保留") {
		t.Fatalf("pending instruction not resumed: %v", final)
	}
}
