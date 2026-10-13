package api

import (
	"context"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		name              string
		trust             bool
		remote, forwarded string
		want              string
	}{
		{"direct", false, "203.0.113.7:51000", "", "203.0.113.7"},
		{"header ignored unless trusted", false, "203.0.113.7:51000", "198.51.100.9", "203.0.113.7"},
		{"first hop behind a proxy", true, "10.0.0.2:4000", "198.51.100.9, 10.0.0.1", "198.51.100.9"},
		{"proxy sent no header", true, "10.0.0.2:4000", "", "10.0.0.2"},
		{"blank header", true, "10.0.0.2:4000", " , 10.0.0.1", "10.0.0.2"},
		{"IPv6", false, "[2001:db8::1]:443", "", "2001:db8::1"},
		{"no port", false, "203.0.113.7", "", "203.0.113.7"},
	}
	for _, c := range cases {
		s := &Server{cfg: Config{TrustProxy: c.trust}}
		if got := s.clientIP(c.remote, c.forwarded); got != c.want {
			t.Errorf("%s: clientIP = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRateLimiterWindows(t *testing.T) {
	l := newRateLimiter(context.Background())
	for i, want := range []int{2, 1, 0} {
		remaining, _, ok := l.allow("a", 3)
		if !ok || remaining != want {
			t.Fatalf("call %d: remaining %d ok %v, want %d true", i+1, remaining, ok, want)
		}
	}
	if _, reset, ok := l.allow("a", 3); ok || reset.IsZero() {
		t.Fatalf("fourth call allowed, or no reset time: %v %v", ok, reset)
	}
	// Keys are counted apart.
	if _, _, ok := l.allow("b", 3); !ok {
		t.Fatal("another key was refused")
	}
	// A window that has run out starts afresh.
	l.mu.Lock()
	l.windows["a"].reset = l.windows["a"].reset.Add(-2 * rateWindowLength)
	l.mu.Unlock()
	if remaining, _, ok := l.allow("a", 3); !ok || remaining != 2 {
		t.Fatalf("after the window: remaining %d ok %v", remaining, ok)
	}
}

func TestMCPTime(t *testing.T) {
	if got, err := mcpTime("after", ""); got != nil || err != nil {
		t.Fatalf("empty: %v %v", got, err)
	}
	got, err := mcpTime("after", "2026-01-02T03:04:05Z")
	if err != nil || got == nil || got.Year() != 2026 || got.Minute() != 4 {
		t.Fatalf("valid: %v %v", got, err)
	}
	if _, err := mcpTime("after", "yesterday"); err == nil {
		t.Fatal("an invalid time was accepted")
	}
}

func TestPrincipalScopes(t *testing.T) {
	if p := currentPrincipal(context.Background()); p != nil {
		t.Fatalf("a bare context has a principal: %v", p)
	}
	if _, err := requireAuth(context.Background()); err == nil {
		t.Fatal("requireAuth passed without a principal")
	}
}
