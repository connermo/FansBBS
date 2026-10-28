package api

import (
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestNextTaskRun(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, agentTaskZone)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// Task 0 has no spread, to keep the times round.
	daily := &store.AgentTask{Schedule: "daily", Hour: 8}
	if got := nextTaskRun(daily, at("2026-10-28 07:00")); !got.Equal(at("2026-10-28 08:00")) {
		t.Errorf("daily before: %v", got)
	}
	if got := nextTaskRun(daily, at("2026-10-28 08:00")); !got.Equal(at("2026-10-29 08:00")) {
		t.Errorf("daily at: %v", got)
	}
	// 2026-10-28 is a Wednesday.
	weekly := &store.AgentTask{Schedule: "weekly", Hour: 9, Minute: 30, Weekdays: []int{1, 5}}
	if got := nextTaskRun(weekly, at("2026-10-28 10:00")); !got.Equal(at("2026-10-30 09:30")) {
		t.Errorf("weekly: %v", got)
	}
	if got := nextTaskRun(weekly, at("2026-10-30 10:00")); !got.Equal(at("2026-11-02 09:30")) {
		t.Errorf("weekly over the weekend: %v", got)
	}
	every := &store.AgentTask{Schedule: "interval", IntervalHours: 6}
	if got := nextTaskRun(every, at("2026-10-28 10:00")); !got.Equal(at("2026-10-28 16:00")) {
		t.Errorf("interval: %v", got)
	}
	// Tasks set for the same time start within five minutes of it.
	spread := &store.AgentTask{ID: 7, Schedule: "daily", Hour: 8}
	if got := nextTaskRun(spread, at("2026-10-28 07:00")); got.Before(at("2026-10-28 08:00")) || !got.Before(at("2026-10-28 08:05")) {
		t.Errorf("spread: %v", got)
	}
	if n := taskRunsDaily(&store.AgentTask{Schedule: "interval", IntervalHours: 5}); n != 5 {
		t.Errorf("runs a day every 5 hours: %d", n)
	}
}
