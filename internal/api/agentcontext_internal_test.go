package api

import (
	"git.cocotask.com/connermo/fansbbs/internal/store"
	"testing"
)

func TestTaskContextExchanges(t *testing.T) {
	start, summary := int64(3), int64(5)
	turns := []store.AgentMessage{
		{ID: 1, Role: "user", Body: "old run"},
		{ID: 2, Role: "assistant", Body: "old answer"},
		{ID: 3, Role: "user", Body: "current run"},
		{ID: 4, Role: "assistant", Body: "current answer"},
		{ID: 5, Role: "user", Body: "continue current run"},
	}
	// An old summary must never hide messages from the independent run.
	chat := &store.AgentChat{TaskContextStartID: &start, SummaryUpto: &summary}
	exchanges := agentExchanges(chat, turns)
	if len(exchanges) != 2 || exchanges[0].first != 3 || len(exchanges[0].msgs) != 2 || exchanges[1].first != 5 {
		t.Fatalf("independent context: %+v", exchanges)
	}
	ordinary := agentExchanges(&store.AgentChat{}, turns)
	if len(ordinary) != 3 {
		t.Fatalf("ordinary history changed: %+v", ordinary)
	}
}
