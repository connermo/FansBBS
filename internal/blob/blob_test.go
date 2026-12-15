package blob

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSignedLinksBehindTLSProxy(t *testing.T) {
	cfg := Config{Region: "us-east-1", AccessKey: "test-key", SecretKey: "test-secret", Insecure: true}
	signer, err := newClient("storage.example:8333", cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{signer: signer, bucket: "fansbbs", config: cfg}
	const upstreamOrigin = "http://forum.example:8443"
	const browserOrigin = "https://forum.example:8443"
	browser, err := url.Parse(browserOrigin)
	if err != nil {
		t.Fatal(err)
	}

	for _, sameOrigin := range []bool{true, false} {
		s.sameOrigin = sameOrigin
		for _, method := range []string{"PUT", "GET"} {
			var link string
			if method == "PUT" {
				link, err = s.PutURL(context.Background(), upstreamOrigin, "test.part", time.Hour)
			} else {
				link, err = s.GetURL(context.Background(), upstreamOrigin, "test.part", "application/octet-stream", "", time.Hour)
			}
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := url.Parse(link)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Path != "/fansbbs/test.part" || parsed.Query().Get("X-Amz-Signature") == "" {
				t.Fatalf("%s: missing signed storage path", method)
			}
			if sameOrigin {
				if !strings.HasPrefix(link, "/fansbbs/") || browser.ResolveReference(parsed).Scheme != "https" {
					t.Fatalf("%s: same-origin URL must inherit the browser's HTTPS scheme", method)
				}
			} else if parsed.Scheme != "http" || parsed.Host != "storage.example:8333" {
				t.Fatalf("%s: explicit storage endpoint was not preserved", method)
			}
		}
	}
}
