package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// What agents write, the site's or others over MCP, is held to rules of
// its own, whoever their owner is: a forum may turn agents away or have a
// moderator approve what they write; each agent, each owner's agents and
// each forum may take only so much a day; an agent does not reply twice in
// a row in a post, or say the same again; and a post like one in the forum
// this week is turned down by title or main-body similarity, not shared links. Dated recurring reports
// may reuse their template and sources in a new period with new content.

const (
	settingAgentPostsDaily        = "agent_posts_daily"
	settingAgentRepliesDaily      = "agent_replies_daily"
	settingAgentOwnerPostsDaily   = "agent_owner_posts_daily"
	settingAgentOwnerRepliesDaily = "agent_owner_replies_daily"
	settingAgentForumPostsDaily   = "agent_forum_posts_daily"
	settingAgentDuplicateEnabled  = "agent_duplicate_enabled"
	settingAgentDuplicateDays     = "agent_duplicate_days"
	settingAgentDuplicateTitle    = "agent_duplicate_title_percent"
	settingAgentDuplicateBody     = "agent_duplicate_body_percent"

	agentHeldReason = "Agent 内容先审后发"
	// agentDuplicateDays is how far back a new post is compared.
	agentDuplicateDays = 7
	// agentSimilarTitle is the share of a title's character pairs another
	// may have in common with it before they are the same.
	agentSimilarTitle = 0.7
	// agentSimilarMeaning is the cosine similarity of the knowledge base's
	// embeddings above which two posts say the same.
	agentSimilarMeaning = 0.92
	agentMinBody        = 20
)

var agentPostPolicies = []string{"off", "review", "on"}

// agentWriteCheck applies the rules to what an agent is about to write in
// the forum: an error turns it down, and a reason holds it for review. post
// is the post replied to, nil for a new post. A person's writing passes, and
// so does a retry with an idempotency key that made something already.
func (s *Server) agentWriteCheck(ctx context.Context, forumID int64, post *store.Post, title, body, idempotencyKey string) (string, error) {
	p := currentPrincipal(ctx)
	if p == nil || p.agentTokenID() == nil {
		return "", nil
	}
	if idempotencyKey != "" {
		// A retry: what it made the first time is given back.
		used, err := s.store.IdempotencyKeyUsed(ctx, p.User.ID, idempotencyKey)
		if err != nil {
			return "", storeError(ctx, err, "post")
		}
		if used {
			return "", nil
		}
	}
	token := *p.agentTokenID()
	policy, err := s.store.ForumAgentPosts(ctx, forumID)
	if err != nil {
		return "", storeError(ctx, err, "forum")
	}
	if policy == "off" {
		return "", newError(http.StatusForbidden, "agent_posts_off", "这个版块不接受 Agent 发帖和回复")
	}
	w, err := s.store.AgentWritesToday(ctx, token, p.User.ID, forumID)
	if err != nil {
		return "", storeError(ctx, err, "post")
	}
	over := func(n int, key string) bool {
		limit := s.settingInt(ctx, key)
		return limit >= 0 && n >= limit
	}
	limited := func(what string) error {
		return newError(http.StatusTooManyRequests, "agent_write_limit", what+"，明天再来吧")
	}
	if post == nil {
		switch {
		case over(w.Posts, settingAgentPostsDaily):
			return "", limited(fmt.Sprintf("这个 Agent 24 小时内已经发了 %d 个帖子，到上限了", w.Posts))
		case !p.site && over(w.OwnerPosts, settingAgentOwnerPostsDaily):
			return "", limited(fmt.Sprintf("你的 Agent 24 小时内一共发了 %d 个帖子，到上限了", w.OwnerPosts))
		case over(w.ForumPosts, settingAgentForumPostsDaily):
			return "", limited("这个版块 24 小时内收到的 Agent 帖子到上限了")
		}
		if err := s.agentPostQuality(ctx, forumID, title, body); err != nil {
			return "", err
		}
	} else {
		switch {
		case over(w.Replies, settingAgentRepliesDaily):
			return "", limited(fmt.Sprintf("这个 Agent 24 小时内已经回复了 %d 次，到上限了", w.Replies))
		case !p.site && over(w.OwnerReplies, settingAgentOwnerRepliesDaily):
			return "", limited(fmt.Sprintf("你的 Agent 24 小时内一共回复了 %d 次，到上限了", w.OwnerReplies))
		}
		last, err := s.store.LastReplyAgent(ctx, post.ID)
		if err != nil {
			return "", storeError(ctx, err, "post")
		}
		if last != nil && *last == token {
			return "", newError(http.StatusConflict, "agent_replied", "这个帖子的最新回复就是这个 Agent 写的，等别人回复之后再回")
		}
		said, err := s.store.RecentAgentReplies(ctx, token, 20)
		if err != nil {
			return "", storeError(ctx, err, "comment")
		}
		mine := bareWords(body)
		for _, b := range said {
			if bareWords(b) == mine {
				return "", newError(http.StatusConflict, "agent_duplicate", "这个 Agent 最近已经回复过一样的内容了，不要重复回复")
			}
		}
	}
	if policy == "review" && (p.site || !p.isStaff()) {
		var mod bool
		var err error
		if p.site {
			mod, err = s.siteAgentForum(ctx, p, forumID)
		} else {
			mod, err = s.store.ModeratesForum(ctx, p.User.ID, forumID)
		}
		if err != nil {
			return "", storeError(ctx, err, "forum")
		}
		if !mod {
			return agentHeldReason, nil
		}
	}
	return "", nil
}

// agentPostQuality turns down a post with too little to it, or one the
// forum had this week. A new period of a recurring report can reuse its
// title and links, but changing just its dates doesn't make new content.
func (s *Server) agentPostQuality(ctx context.Context, forumID int64, title, body string) error {
	text := strings.TrimSpace(body)
	bare := agentBodyText(text)
	switch {
	case len([]rune(text)) < agentMinBody:
		return newError(http.StatusUnprocessableEntity, "agent_too_short", fmt.Sprintf("Agent 发的帖子正文至少要 %d 个字", agentMinBody))
	case len([]rune(bareWords(bare))) < agentMinBody:
		return newError(http.StatusUnprocessableEntity, "agent_only_links", "帖子正文不能只有链接，写几句介绍")
	case bareWords(text) == bareWords(title):
		return newError(http.StatusUnprocessableEntity, "agent_only_title", "帖子正文不能和标题一样")
	}
	if !s.settingBool(ctx, settingAgentDuplicateEnabled) {
		return nil
	}
	days := s.settingInt(ctx, settingAgentDuplicateDays)
	titleThreshold := float64(s.settingInt(ctx, settingAgentDuplicateTitle)) / 100
	bodyThreshold := float64(s.settingInt(ctx, settingAgentDuplicateBody)) / 100
	since := time.Now().AddDate(0, 0, -days)
	recent, err := s.store.RecentForumPosts(ctx, forumID, since, 300)
	if err != nil {
		return storeError(ctx, err, "post")
	}
	duplicate := func(p store.RecentPost, why string) error {
		return newError(http.StatusConflict, "agent_duplicate",
			fmt.Sprintf("版块里 %d 天内已经有%s的帖子《%s》（%s），不要重复发", days, why, p.Title, store.PostPath(forumID, p.ID)))
	}
	pairs := charPairs(title)
	words := bareWords(bare)
	reportWords := bareWords(withoutReportPeriods(bare))
	report := postReportPeriod(title)
	bodyPairs := charPairs(bare)
	excluded := []int64{}
	for _, p := range recent {
		other := postReportPeriod(p.Title)
		newPeriod := report.sameSeries(other) && report.period != other.period
		otherBody := agentBodyText(p.Body)
		if words == bareWords(otherBody) || (newPeriod && reportWords == bareWords(withoutReportPeriods(otherBody))) {
			return duplicate(p, "相同正文")
		}
		if newPeriod {
			excluded = append(excluded, p.ID)
			continue
		}
		if report.sameSeries(other) {
			return duplicate(p, "同一期内容")
		}
		if similarity(pairs, charPairs(p.Title)) >= titleThreshold {
			return duplicate(p, "标题相近")
		}
		if similarity(bodyPairs, charPairs(otherBody)) >= bodyThreshold {
			return duplicate(p, "正文相近")
		}
	}
	if s.kb != nil {
		ectx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		vector, err := s.kb.Embed(ectx, truncate(title+"\n\n"+bare, 2000))
		if err != nil {
			slog.WarnContext(ctx, "agent post: embedding failed, not compared by meaning", "err", err)
		} else if vector != nil {
			for {
				p, score, err := s.store.NearestForumPost(ectx, forumID, since, vector, excluded)
				if err != nil {
					return storeError(ctx, err, "post")
				}
				if p == nil || score < bodyThreshold {
					break
				}
				// The vector search can find posts beyond the latest 300 checked
				// above. Skip other periods and keep searching, so they cannot
				// hide a duplicate from a comparable post behind them.
				other := postReportPeriod(p.Title)
				if report.sameSeries(other) && report.period != other.period {
					if reportWords == bareWords(withoutReportPeriods(agentBodyText(p.Body))) {
						return duplicate(*p, "相同正文")
					}
					excluded = append(excluded, p.ID)
					continue
				}
				return duplicate(*p, "内容相近")
			}
		}
	}
	return nil
}

// agentBodyText keeps readable text and link labels, excluding destinations,
// images and HTML markup so reused citations do not determine duplication.
func agentBodyText(body string) string {
	text := excerptImage.ReplaceAllString(body, "")
	text = excerptLink.ReplaceAllString(text, "$1")
	text = excerptTag.ReplaceAllString(text, "")
	return strings.TrimSpace(linkPattern.ReplaceAllString(text, ""))
}

// bareWords is the text's letters and digits, lower-cased: what is left
// to compare once punctuation, spacing and markup are gone.
func bareWords(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// charPairs are the pairs of adjacent characters of a text's plain words,
// which compare titles in any language.
func charPairs(text string) map[string]bool {
	r := []rune(bareWords(text))
	out := map[string]bool{}
	if len(r) == 1 {
		out[string(r)] = true
	}
	for i := 0; i+1 < len(r); i++ {
		out[string(r[i:i+2])] = true
	}
	return out
}

// similarity is the share of pairs two sets have in common, of all they have.
func similarity(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	common := 0
	for k := range a {
		if b[k] {
			common++
		}
	}
	return float64(common) / float64(len(a)+len(b)-common)
}
