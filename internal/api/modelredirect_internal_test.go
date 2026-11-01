package api

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestModelClientsNeverForwardCredentialsOnRedirect(t *testing.T) {
	var reached atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Store(true) }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	site, own := newLLMClients(true)
	for _, client := range []*http.Client{site.HTTP, own.HTTP} {
		req, _ := http.NewRequest(http.MethodPost, source.URL, nil)
		req.Header.Set("Authorization", "Bearer secret-test")
		req.Header.Set("x-goog-api-key", "secret-test")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 307 || reached.Load() {
			t.Fatal("model redirect reached another endpoint with provider credentials")
		}
	}
}
