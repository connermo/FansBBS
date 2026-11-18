// Command github-updates collects public GitHub release data without a model.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
)

func main() {
	days := flag.Int("days", 3, "look back 1–7 days")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: github-updates [-days 3] owner/repo ...")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := githubupdates.Client{HTTP: &http.Client{Timeout: 12 * time.Second}, Token: os.Getenv("FANSBBS_GITHUB_TOKEN")}
	report, err := c.Collect(ctx, githubupdates.Config{Repositories: flag.Args(), Days: *days}, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
