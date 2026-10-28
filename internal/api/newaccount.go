package api

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// A new account, until it is NewAccounts.Age old, makes only so many posts
// and replies an hour and links to only a few other sites in each: what
// someone registering to advertise wants most. Staff and anyone given a
// trust level are not held to it.

var linkPattern = regexp.MustCompile(`(?i)\bhttps?://[^\s<>()\[\]"'` + "`" + `]+`)

// externalLinks counts the different addresses on other sites a body
// links to.
func (s *Server) externalLinks(body string) int { return len(s.externalLinkList(body)) }

// externalLinkList is the different addresses on other sites a body links
// to, in order.
func (s *Server) externalLinkList(body string) []string {
	own := ""
	if u, err := url.Parse(s.cfg.PublicURL); err == nil {
		own = u.Hostname()
	}
	seen := map[string]bool{}
	var out []string
	for _, link := range linkPattern.FindAllString(body, -1) {
		u, err := url.Parse(link)
		if err != nil || u.Hostname() == "" || (own != "" && u.Hostname() == own) || seen[link] {
			continue
		}
		seen[link] = true
		out = append(out, link)
	}
	return out
}

func (s *Server) isNewAccount(ctx context.Context, p *principal) bool {
	age := s.newAccountLimits(ctx).Age
	return age > 0 && !p.isStaff() && p.User.TrustLevel == 0 && time.Since(p.User.CreatedAt) < age
}

// checkNewAccount holds a new account to its limits for a body it writes;
// creating, a post or with reply set a reply, also to how many it makes.
func (s *Server) checkNewAccount(ctx context.Context, body string, creating, reply bool) error {
	p := currentPrincipal(ctx)
	if p == nil || !s.isNewAccount(ctx, p) {
		return nil
	}
	cfg := s.newAccountLimits(ctx)
	if cfg.MaxLinks > 0 && s.externalLinks(body) > cfg.MaxLinks {
		return newError(http.StatusUnprocessableEntity, "too_many_links",
			"an account this new may link to at most "+strconv.Itoa(cfg.MaxLinks)+" addresses on other sites in one post or reply")
	}
	limit, what := cfg.PostsPerHour, "posts"
	if reply {
		limit, what = cfg.RepliesPerHour, "replies"
	}
	if !creating || limit <= 0 {
		return nil
	}
	n, err := s.store.AuthoredSince(ctx, p.User.ID, reply, time.Now().Add(-time.Hour))
	if err != nil {
		return storeError(ctx, err, "user")
	}
	if n >= limit {
		return newError(http.StatusTooManyRequests, "new_account_rate_limited",
			"an account this new may make "+strconv.Itoa(limit)+" "+what+" an hour; try again later")
	}
	return nil
}
