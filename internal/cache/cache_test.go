package cache_test

import (
	"context"
	"os"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/cache"
)

// Both kinds of cache behave alike. Redis is tested when TEST_REDIS_URL
// names one that may be written to.
func TestCaches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	kinds := map[string]cache.Cache{"memory": cache.NewMemory(ctx)}
	if url := os.Getenv("TEST_REDIS_URL"); url != "" {
		c, err := cache.Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		kinds["redis"] = c
	}
	for name, c := range kinds {
		t.Run(name, func(t *testing.T) {
			key := "test:" + time.Now().Format(time.RFC3339Nano)
			// Counters run within their window and start again after it.
			for want := int64(1); want <= 3; want++ {
				n, left, err := c.Incr(ctx, key+":rate", 150*time.Millisecond)
				if err != nil || n != want || left <= 0 || left > 150*time.Millisecond {
					t.Fatalf("incr %d: %d %v %v", want, n, left, err)
				}
			}
			time.Sleep(200 * time.Millisecond)
			if n, _, _ := c.Incr(ctx, key+":rate", time.Second); n != 1 {
				t.Fatalf("after the window: %d", n)
			}

			if _, ok, _ := c.Get(ctx, key+":v"); ok {
				t.Fatal("a value that was never set")
			}
			c.Set(ctx, key+":v", []byte("值"), 150*time.Millisecond)
			if v, ok, err := c.Get(ctx, key+":v"); !ok || string(v) != "值" || err != nil {
				t.Fatalf("get: %q %v %v", v, ok, err)
			}
			time.Sleep(200 * time.Millisecond)
			if _, ok, _ := c.Get(ctx, key+":v"); ok {
				t.Fatal("an expired value")
			}

			if v, _ := c.Version(ctx, key+":ver"); v != 0 {
				t.Fatalf("new version %d", v)
			}
			c.Bump(ctx, key+":ver")
			c.Bump(ctx, key+":ver")
			if v, _ := c.Version(ctx, key+":ver"); v != 2 {
				t.Fatalf("version %d after two bumps", v)
			}
		})
	}
}
