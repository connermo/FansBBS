// Package cache holds what instances of the server share beyond the
// database: rate-limit counters, a version that moves whenever content
// changes, and values that are costly to compute. With Redis it is shared
// by every instance; without, it lives in the one process.
package cache

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache interface {
	// Incr counts one more in the window that key names, starting the
	// window if there is none, and says how long the window has left.
	Incr(ctx context.Context, key string, window time.Duration) (count int64, left time.Duration, err error)
	// Get returns a value set before and not yet expired.
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	// Bump moves a counter on, and Version reads it; both start at 0.
	Bump(ctx context.Context, key string) error
	Version(ctx context.Context, key string) (int64, error)
}

// Open returns a cache in Redis at url, or one in memory when url is empty.
func Open(ctx context.Context, url string) (Cache, error) {
	if url == "" {
		return NewMemory(ctx), nil
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		client.Close()
		return nil, err
	}
	go func() {
		<-ctx.Done()
		client.Close()
	}()
	return &redisCache{client: client}, nil
}

// All keys carry this prefix, so that the server can share a Redis.
const prefix = "fansbbs:"

type redisCache struct {
	client *redis.Client
}

// incrScript counts and starts the window in one step, so that a counter
// can never be left without an expiry.
var incrScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}`)

func (c *redisCache) Incr(ctx context.Context, key string, window time.Duration) (int64, time.Duration, error) {
	res, err := incrScript.Run(ctx, c.client, []string{prefix + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return 0, 0, err
	}
	return res[0], time.Duration(max(res[1], 0)) * time.Millisecond, nil
}

func (c *redisCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	v, err := c.client.Get(ctx, prefix+key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	return v, err == nil, err
}

func (c *redisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return c.client.Set(ctx, prefix+key, value, ttl).Err()
}

func (c *redisCache) Bump(ctx context.Context, key string) error {
	return c.client.Incr(ctx, prefix+key).Err()
}

func (c *redisCache) Version(ctx context.Context, key string) (int64, error) {
	v, err := c.client.Get(ctx, prefix+key).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	return v, err
}

type memoryEntry struct {
	value   []byte
	count   int64
	expires time.Time // zero for never
}

type memoryCache struct {
	mu      sync.Mutex
	entries map[string]*memoryEntry
}

// NewMemory returns a cache in this process. Expired entries are dropped
// now and then until ctx ends.
func NewMemory(ctx context.Context) Cache {
	c := &memoryCache{entries: map[string]*memoryEntry{}}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				c.mu.Lock()
				for k, e := range c.entries {
					if !e.expires.IsZero() && now.After(e.expires) {
						delete(c.entries, k)
					}
				}
				c.mu.Unlock()
			}
		}
	}()
	return c
}

// live returns the entry for key unless it has expired. c.mu is held.
func (c *memoryCache) live(key string, now time.Time) *memoryEntry {
	e := c.entries[key]
	if e != nil && !e.expires.IsZero() && now.After(e.expires) {
		delete(c.entries, key)
		return nil
	}
	return e
}

func (c *memoryCache) Incr(_ context.Context, key string, window time.Duration) (int64, time.Duration, error) {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.live(key, now)
	if e == nil {
		e = &memoryEntry{expires: now.Add(window)}
		c.entries[key] = e
	}
	e.count++
	return e.count, e.expires.Sub(now), nil
}

func (c *memoryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.live(key, time.Now()); e != nil && e.value != nil {
		return e.value, true, nil
	}
	return nil, false, nil
}

func (c *memoryCache) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = &memoryEntry{value: value, expires: time.Now().Add(ttl)}
	return nil
}

func (c *memoryCache) Bump(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil {
		e = &memoryEntry{}
		c.entries[key] = e
	}
	e.count++
	return nil
}

func (c *memoryCache) Version(_ context.Context, key string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.entries[key]; e != nil {
		return e.count, nil
	}
	return 0, nil
}
