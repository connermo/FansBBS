// Command loadtest sends GET requests to a running server from many
// connections at once and reports throughput and latency.
//
//	go run ./bench/loadtest -base http://127.0.0.1:18090 -c 64 -d 15s /api/v1/posts /api/v1/forums
//
// Each worker picks paths in turn, so a mix of paths is spread evenly. A
// path may contain {post}, replaced by a random ID up to -posts.
//
// It is meant to run on the same machine as the servers, so they share the
// CPUs with it; numbers are for comparing changes, not absolute capacity.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

func main() {
	base := flag.String("base", "http://127.0.0.1:18090", "server address; several, comma-separated, share the connections out")
	conns := flag.Int("c", 64, "concurrent connections")
	duration := flag.Duration("d", 15*time.Second, "how long to run")
	token := flag.String("token", "", "bearer token to send, if any")
	lo := flag.Int("lo", 1, "lowest post ID for {post}")
	posts := flag.Int("posts", 1000, "highest post ID for {post}")
	flag.Parse()
	paths := flag.Args()
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "give at least one path")
		os.Exit(2)
	}

	bases := strings.Split(*base, ",")
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *conns, MaxConnsPerHost: *conns}}
	ctx, cancel := context.WithTimeout(context.Background(), *duration)
	defer cancel()

	type result struct {
		latencies []time.Duration
		errors    map[string]int
	}
	results := make([]result, *conns)
	var wg sync.WaitGroup
	start := time.Now()
	for w := range *conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := &results[w]
			r.errors = map[string]int{}
			for i := w; ctx.Err() == nil; i++ {
				path := strings.ReplaceAll(paths[i%len(paths)], "{post}", strconv.Itoa(*lo+rand.IntN(*posts-*lo+1)))
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, bases[w%len(bases)]+path, nil)
				if *token != "" {
					req.Header.Set("Authorization", "Bearer "+*token)
				}
				t := time.Now()
				res, err := client.Do(req)
				if err != nil {
					if ctx.Err() == nil {
						r.errors[err.Error()]++
					}
					continue
				}
				io.Copy(io.Discard, res.Body)
				res.Body.Close()
				if res.StatusCode != http.StatusOK {
					r.errors[fmt.Sprintf("status %d", res.StatusCode)]++
					continue
				}
				r.latencies = append(r.latencies, time.Since(t))
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)

	var all []time.Duration
	errors := map[string]int{}
	for _, r := range results {
		all = append(all, r.latencies...)
		for k, v := range r.errors {
			errors[k] += v
		}
	}
	slices.Sort(all)
	pct := func(p float64) time.Duration {
		if len(all) == 0 {
			return 0
		}
		return all[min(len(all)-1, int(float64(len(all))*p))]
	}
	fmt.Printf("%-8.0f req/s  ok %d  p50 %v  p95 %v  p99 %v",
		float64(len(all))/elapsed.Seconds(), len(all),
		pct(0.50).Round(10*time.Microsecond), pct(0.95).Round(10*time.Microsecond), pct(0.99).Round(10*time.Microsecond))
	for k, v := range errors {
		fmt.Printf("  [%s ×%d]", k, v)
	}
	fmt.Println()
}
