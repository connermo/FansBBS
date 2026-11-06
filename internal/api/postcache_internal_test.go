package api

import (
	"strings"
	"testing"
	"time"
)

func TestPostBodyCacheVersionsAndBounds(t *testing.T) {
	var c postBodyCache
	old := time.Now()
	next := old.Add(time.Second)
	c.put(1, old, "old body")
	c.put(1, next, "new body")
	if _, ok := c.get(1, old); ok {
		t.Fatal("returned stale body version")
	}
	if body, ok := c.get(1, next); !ok || body != "new body" {
		t.Fatal("did not replace the body")
	}
	body := strings.Repeat("x", 80<<10)
	for id := int64(2); id < 450; id++ {
		c.put(id, next, body)
	}
	if c.bytes > postBodyCacheBytes || c.lru.Len() > postBodyCacheEntries {
		t.Fatal("cache exceeded its bounds")
	}
	if _, ok := c.get(1, next); ok {
		t.Fatal("oldest body was not evicted")
	}
	if _, ok := c.get(449, next); !ok {
		t.Fatal("newest body was evicted")
	}
}
