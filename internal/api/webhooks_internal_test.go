package api

import (
	"net/netip"
	"testing"
)

func TestPublicAddress(t *testing.T) {
	for addr, want := range map[string]bool{
		"93.184.216.34":        true,
		"2606:4700::1111":      true,
		"127.0.0.1":            false,
		"::1":                  false,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.1":          false,
		"169.254.169.254":      false, // cloud metadata
		"100.64.0.1":           false,
		"0.0.0.0":              false,
		"::":                   false,
		"fe80::1":              false,
		"fd00::1":              false,
		"224.0.0.1":            false,
		"::ffff:127.0.0.1":     false, // IPv4 in IPv6 clothing
		"::ffff:93.184.216.34": true,
		"64:ff9b::7f00:1":      false,
	} {
		if got := publicAddress(netip.MustParseAddr(addr)); got != want {
			t.Errorf("publicAddress(%s) = %v, want %v", addr, got, want)
		}
	}

	strict := &webhookSender{}
	if err := strict.checkDial("tcp", "127.0.0.1:80", nil); err == nil {
		t.Error("a connection to loopback was allowed")
	}
	if err := strict.checkDial("tcp", "[::1]:80", nil); err == nil {
		t.Error("a connection to IPv6 loopback was allowed")
	}
	if err := strict.checkDial("tcp", "93.184.216.34:443", nil); err != nil {
		t.Errorf("a connection to a public address was refused: %v", err)
	}
	for _, url := range []string{"http://localhost/x", "http://127.0.0.1:9/x", "http://[::1]/x", "http://10.0.0.5/x",
		"ftp://example.com/x", "http://user:pw@example.com/x", "/relative", "http:///nohost"} {
		if err := strict.checkURL(url); err == nil {
			t.Errorf("checkURL(%s) passed", url)
		}
	}
	if err := strict.checkURL("https://example.com/hooks?x=1"); err != nil {
		t.Errorf("a public URL was refused: %v", err)
	}
}
