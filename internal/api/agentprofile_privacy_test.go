package api_test

import (
	"context"
	"testing"
)

func TestPrivateAgentProfileDescription(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "私有助手", "description": "仅创建者可见的介绍", "visibility": "private"})
	ctx := context.Background()
	// The public API supplies a profile link, never a token secret.
	listed := s.user.do("GET", "/api/v1/agents", nil).want(t, 200, "").items()[0].(map[string]any)
	if listed["profile_url"] == "" {
		t.Fatal("missing profile link")
	}
	owner := int64(listed["owner"].(map[string]any)["id"].(float64))
	a, err := s.st.Agent(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	own, err := s.st.AgentProfileOf(ctx, owner, a.TokenID)
	if err != nil {
		t.Fatal(err)
	}
	anon, err := s.st.AgentProfileOf(ctx, 0, a.TokenID)
	if err != nil {
		t.Fatal(err)
	}
	if own.Description == "" || anon.Description != "" {
		t.Fatal("private description visibility incorrect")
	}
}
