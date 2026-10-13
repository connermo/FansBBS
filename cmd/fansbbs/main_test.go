package main

import "testing"

func TestEnvString(t *testing.T) {
	t.Setenv("FANSBBS_TEST_SETTING", "")
	if got := envString("FANSBBS_TEST_SETTING", "fallback"); got != "fallback" {
		t.Fatalf("unset: %q", got)
	}
	t.Setenv("FANSBBS_TEST_SETTING", "value")
	if got := envString("FANSBBS_TEST_SETTING", "fallback"); got != "value" {
		t.Fatalf("set: %q", got)
	}
}

func TestEnvInt(t *testing.T) {
	for value, want := range map[string]int{
		"":     7, // unset
		"12":   12,
		"0":    7, // a limit of nothing is a mistake
		"-3":   7,
		"many": 7,
		"1.5":  7,
	} {
		t.Setenv("FANSBBS_TEST_SETTING", value)
		if got := envInt("FANSBBS_TEST_SETTING", 7); got != want {
			t.Errorf("envInt(%q) = %d, want %d", value, got, want)
		}
	}
}
