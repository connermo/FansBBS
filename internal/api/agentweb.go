package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// The site's agents may search the web and read pages, when the site and
// the agent allow it: searching through configured search APIs (Tavily,
// Brave, Serper, Exa, Bocha), and reading pages through the link fetcher,
// which reaches only the public internet.

// WebSearchConfig holds API keys (and optional base URL overrides) for the
// search services agents may query. When multiple keys are set they are
// tried in order: Tavily, Brave, Serper, Exa, Bocha.
type WebSearchConfig struct {
	TavilyKey, TavilyURL string
	BraveKey, BraveURL   string
	SerperKey, SerperURL string
	ExaKey, ExaURL       string
	BochaKey, BochaURL   string
}

const (
	settingAgentWeb      = "agent_web_enabled"
	settingAgentWebDaily = "agent_web_daily"

	webSearchResults = 8
	// A page is given the model this much at a time; it asks for more with
	// start.
	webPageRunes   = 12000
	webPageBytes   = 3 << 20
	webToolResult  = 48 << 10
	webSearchLimit = 12 * time.Second
)

var agentWebTools = map[string]bool{"web_search": true, "fetch_url": true}

type webSearchIn struct {
	Query     string `json:"query" jsonschema:"what to search for, as a search engine is best asked"`
	Topic     string `json:"topic,omitempty" jsonschema:"general (the default), or news for recent reports"`
	TimeRange string `json:"time_range,omitempty" jsonschema:"day, week, month or year: only what was published since then; omit for any time"`
}

type webResult struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Snippet   string `json:"snippet,omitempty"`
	Published string `json:"published,omitempty"`
}

type webSearchOut struct {
	Query   string      `json:"query"`
	Results []webResult `json:"results"`
	Hint    string      `json:"hint,omitempty"`
}

type fetchURLIn struct {
	URL   string `json:"url" jsonschema:"the page's address, http or https"`
	Start int    `json:"start,omitempty" jsonschema:"where to go on reading a long page: next_start from the previous call"`
}

type fetchURLOut struct {
	URL       string `json:"url"`
	Title     string `json:"title,omitempty"`
	Text      string `json:"text"`
	Start     int    `json:"start,omitempty"`
	More      bool   `json:"more,omitempty"`
	NextStart int    `json:"next_start,omitempty"`
	// Links are those in the page's main part, to read on; with its first
	// part only.
	Links []webLink `json:"links,omitempty"`
}

type webLink struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

const webPageLinks = 30

// A searcher asks one search service, in one category (general or news),
// for what was published since a day, week, month or year, or any time.
type searcher func(ctx context.Context, q, category, since string) (*webSearchOut, error)

// registerWebTools offers the web to the site's agents: reading pages
// always, searching when at least one search API key is set. Multiple
// providers are tried in order until one succeeds with results.
func (s *Server) registerWebTools(cfg WebSearchConfig) {
	client := &http.Client{Timeout: webSearchLimit}
	var searchers []searcher
	add := func(key, rawBase, defaultBase string, fn func(context.Context, *http.Client, string, string, string, string, string) (*webSearchOut, error)) {
		key = strings.TrimSpace(key)
		if key == "" {
			return
		}
		base := strings.TrimRight(strings.TrimSpace(rawBase), "/")
		if base == "" {
			base = defaultBase
		}
		searchers = append(searchers, func(ctx context.Context, q, category, since string) (*webSearchOut, error) {
			return fn(ctx, client, base, key, q, category, since)
		})
	}
	add(cfg.TavilyKey, cfg.TavilyURL, "https://api.tavily.com", tavilySearch)
	add(cfg.BraveKey, cfg.BraveURL, "https://api.search.brave.com", braveSearch)
	add(cfg.SerperKey, cfg.SerperURL, "https://google.serper.dev", serperSearch)
	add(cfg.ExaKey, cfg.ExaURL, "https://api.exa.ai", exaSearch)
	add(cfg.BochaKey, cfg.BochaURL, "https://api.bochaai.com", bochaSearch)
	if len(searchers) > 0 {
		addWebTool(s, "web_search",
			"Search the web, for what is new or not on the forum. Gives titles, links and snippets; read a page with fetch_url for more than a snippet says.",
			func(ctx context.Context, in webSearchIn) (any, error) { return s.webSearch(ctx, searchers, in) })
	}
	addWebTool(s, "fetch_url",
		"Read a web page, or a text file on the web, as plain text: its title and main text, a part at a time for a long one.",
		func(ctx context.Context, in fetchURLIn) (any, error) { return s.fetchURL(ctx, in) })
}

func addWebTool[In any](s *Server, name, description string, fn func(context.Context, In) (any, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic("agent tool " + name + ": " + err.Error())
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	s.agentTools[name] = &agentTool{Name: name, Description: description, Schema: raw, Web: true, Limit: webToolResult,
		call: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in In
			if len(args) > 0 && string(args) != "null" {
				if err := json.Unmarshal(args, &in); err != nil {
					return nil, newError(http.StatusBadRequest, "", "the arguments do not fit the tool: "+err.Error())
				}
			}
			if err := s.countWeb(ctx); err != nil {
				return nil, err
			}
			return fn(ctx, in)
		}}
}

// countWeb counts a use of the web against the person talked to, a day at
// a time.
func (s *Server) countWeb(ctx context.Context) error {
	p := currentPrincipal(ctx)
	if p == nil {
		return newError(http.StatusUnauthorized, "", "no one to count it for")
	}
	_, limit := s.agentLimits(ctx, p.User.ID)
	if limit < 0 {
		return nil
	}
	if limit == 0 {
		return newError(http.StatusTooManyRequests, "web_quota", "你没有联网的次数，这次不能联网")
	}
	day := time.Now().Format("2006-01-02")
	n, _, err := s.cache.Incr(ctx, "agent-web:"+strconv.FormatInt(p.User.ID, 10)+":"+day, 25*time.Hour)
	if err != nil {
		return nil
	}
	if n > int64(limit) {
		return newError(http.StatusTooManyRequests, "web_quota", fmt.Sprintf("今天的联网次数（%d 次）用完了，明天再来", limit))
	}
	return nil
}

func (s *Server) webSearch(ctx context.Context, searchers []searcher, in webSearchIn) (*webSearchOut, error) {
	q := strings.TrimSpace(in.Query)
	if q == "" || utf8.RuneCountInString(q) > 300 {
		return nil, newError(http.StatusBadRequest, "", "a query of 1 to 300 characters is needed")
	}
	category := "general"
	if in.Topic == "news" {
		category = "news"
	}
	since := ""
	switch in.TimeRange {
	case "day", "week", "month", "year":
		since = in.TimeRange
	}
	search := func(since string) (out *webSearchOut, err error) {
		for _, one := range searchers {
			if out, err = one(ctx, q, category, since); err == nil && len(out.Results) > 0 {
				return out, nil
			}
			if err != nil {
				slog.Warn("web search failed", "err", err)
			}
		}
		return out, err
	}
	out, err := search(since)
	// Some engines, news ones among them, cannot keep to a time; without
	// one they may still find what is recent.
	if err == nil && len(out.Results) == 0 && since != "" {
		out, err = search("")
		if err == nil && len(out.Results) > 0 {
			out.Hint = "搜索服务不能按时间筛选，这些结果不限时间：留意发布日期"
		}
	}
	if err != nil {
		return nil, err
	}
	if len(out.Results) == 0 {
		out.Hint = "没有搜到结果，可以换个说法或语言再搜"
	}
	return out, nil
}

func (s *Server) fetchURL(ctx context.Context, in fetchURLIn) (*fetchURLOut, error) {
	link, err := s.links.normalize(in.URL)
	if err != nil {
		if errors.Is(err, errPrivateAddress) {
			return nil, newError(http.StatusBadRequest, "", "不能访问内网地址")
		}
		return nil, newError(http.StatusBadRequest, "", "这不是可以读取的网址：只能是 http 或 https")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := s.links.get(ctx, link, map[string]string{
		"Accept":          "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.5",
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
	})
	if err != nil {
		return nil, newError(http.StatusBadGateway, "fetch_failed", fetchWords(err))
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	body, err := charset.NewReader(io.LimitReader(resp.Body, webPageBytes), ct)
	if err != nil {
		return nil, newError(http.StatusBadGateway, "fetch_failed", "网页的编码看不懂")
	}
	out := &fetchURLOut{URL: resp.Request.URL.String()}
	switch {
	case mt == "text/html" || mt == "application/xhtml+xml" || mt == "":
		out.Title, out.Text, out.Links, err = readablePage(body, resp.Request.URL)
	case strings.HasPrefix(mt, "text/") || mt == "application/json" || strings.HasSuffix(mt, "+json") || strings.HasSuffix(mt, "+xml") || mt == "application/xml":
		var data []byte
		data, err = io.ReadAll(body)
		out.Text = strings.ToValidUTF8(string(data), "")
	case mt == "application/pdf":
		return nil, newError(http.StatusUnsupportedMediaType, "not_text", "这是 PDF，暂时不能读")
	default:
		return nil, newError(http.StatusUnsupportedMediaType, "not_text", "这不是网页或文本（"+mt+"）")
	}
	if err != nil {
		return nil, newError(http.StatusBadGateway, "fetch_failed", "网页没有读完")
	}
	runes := []rune(out.Text)
	start := min(max(in.Start, 0), len(runes))
	end := min(start+webPageRunes, len(runes))
	out.Text, out.Start = string(runes[start:end]), start
	if end < len(runes) {
		out.More, out.NextStart = true, end
	}
	if start > 0 {
		out.Links = nil
	}
	if strings.TrimSpace(out.Text) == "" && start == 0 {
		out.Text = "（这个网页没有可读的文字，可能要在浏览器里运行脚本才显示）"
	}
	return out, nil
}

func fetchWords(err error) string {
	var st statusError
	var ne net.Error
	switch {
	case errors.As(err, &st):
		return fmt.Sprintf("网页返回了 %d", int(st))
	case errors.Is(err, errPrivateAddress):
		return "不能访问内网地址"
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "网页太久没有回应"
	}
	return "打不开这个网页"
}

// readablePage gives a page's title and its main text: the article or main
// part when it marks one, without menus, scripts and the like, with a line
// for each paragraph and heading.
func readablePage(r io.Reader, base *url.URL) (title, text string, links []webLink, err error) {
	doc, err := html.Parse(r)
	if err != nil {
		return "", "", nil, err
	}
	var body, main *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Title:
				if title == "" && n.FirstChild != nil {
					title = clip(n.FirstChild.Data, 200)
				}
			case atom.Meta:
				if attr(n, "property") == "og:title" && attr(n, "content") != "" {
					title = clip(attr(n, "content"), 200)
				}
			case atom.Body:
				body = n
			case atom.Main:
				if main == nil {
					main = n
				}
			case atom.Article:
				if main == nil || main.DataAtom != atom.Article || len(nodeText(n)) > len(nodeText(main)) {
					main = n
				}
			}
			if attr(n, "role") == "main" && main == nil {
				main = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	root := main
	if root == nil || len(strings.TrimSpace(nodeText(root))) < 200 {
		root = mainPart(body)
	}
	if root == nil {
		root = body
	}
	if root == nil {
		root = doc
	}
	var b strings.Builder
	writeText(&b, root, root == body)
	return title, tidyText(b.String()), pageLinks(root, base), nil
}

// pageLinks lists the links in a part of a page that have words to them,
// once each, in the order they come.
func pageLinks(root *html.Node, base *url.URL) []webLink {
	var out []webLink
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(out) >= webPageLinks {
			return
		}
		if n.Type == html.ElementNode {
			if skipped[n.DataAtom] || menuLike(n) {
				return
			}
			if n.DataAtom == atom.A {
				text := clip(nodeText(n), 100)
				u, err := base.Parse(strings.TrimSpace(attr(n, "href")))
				if err == nil && (u.Scheme == "http" || u.Scheme == "https") && utf8.RuneCountInString(text) >= 4 {
					u.Fragment = ""
					if link := u.String(); !seen[link] && link != base.String() {
						seen[link] = true
						out = append(out, webLink{Text: text, URL: link})
					}
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	if base != nil {
		walk(root)
	}
	return out
}

// mainPart finds what holds a page's text, as readers do: from the body
// down, into the one part that has most of its words outside links, until
// the words spread over several parts. Menus and sidebars, mostly links,
// weigh little. It gives nil when the body itself is that.
func mainPart(body *html.Node) *html.Node {
	if body == nil {
		return nil
	}
	n := body
	for {
		total := plainWords(n)
		var best *html.Node
		bestWords := 0
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if w := plainWords(c); w > bestWords {
				best, bestWords = c, w
			}
		}
		if best == nil || total == 0 || float64(bestWords) < 0.7*float64(total) {
			break
		}
		n = best
	}
	if n == body {
		return nil
	}
	return n
}

// plainWords counts the characters of an element's text outside links.
func plainWords(n *html.Node) int {
	switch {
	case n.Type == html.TextNode:
		return utf8.RuneCountInString(strings.TrimSpace(n.Data))
	case n.Type == html.ElementNode && (skipped[n.DataAtom] || n.DataAtom == atom.A || menuLike(n)):
		return 0
	}
	count := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		count += plainWords(c)
	}
	return count
}

// linkShare is how much of an element's text is in links.
func linkShare(n *html.Node) float64 {
	all := utf8.RuneCountInString(nodeText(n))
	if all == 0 {
		return 0
	}
	linked := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.A {
			linked += utf8.RuneCountInString(nodeText(n))
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return float64(linked) / float64(all)
}

var menuWords = []string{"sidebar", "navbar", "navigation", "breadcrumb", "menu", "footer", "comment", "related", "share", "cookie", "advert"}

// menuLike tells a page's menus, sidebars and the like: by their role, or
// by their names when they are mostly links, since a name alone may be on
// what holds the whole page.
func menuLike(n *html.Node) bool {
	if role := attr(n, "role"); role == "navigation" || role == "banner" || role == "contentinfo" || role == "complementary" {
		return true
	}
	names := strings.ToLower(attr(n, "id") + " " + attr(n, "class"))
	if strings.TrimSpace(names) == "" {
		return false
	}
	for _, w := range menuWords {
		if strings.Contains(names, w) {
			return linkShare(n) > 0.4
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && skipped[n.DataAtom] {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// Parts of a page that are not what it says.
var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Svg: true, atom.Template: true,
	atom.Nav: true, atom.Aside: true, atom.Form: true, atom.Button: true, atom.Select: true,
	atom.Iframe: true, atom.Canvas: true, atom.Object: true, atom.Dialog: true,
}

var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Main: true, atom.Header: true,
	atom.Footer: true, atom.Ul: true, atom.Ol: true, atom.Li: true, atom.Table: true, atom.Tr: true,
	atom.Blockquote: true, atom.Pre: true, atom.Figure: true, atom.Figcaption: true, atom.Dl: true,
	atom.Dt: true, atom.Dd: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true,
	atom.H5: true, atom.H6: true, atom.Hr: true, atom.Br: true, atom.Details: true, atom.Summary: true,
}

func writeText(b *strings.Builder, n *html.Node, page bool) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(n.Data)
		return
	case html.ElementNode:
		if skipped[n.DataAtom] || attr(n, "hidden") != "" || attr(n, "aria-hidden") == "true" || n.DataAtom != atom.Body && menuLike(n) {
			return
		}
		// A whole page's own header and footer are its menus.
		if page && (n.DataAtom == atom.Header || n.DataAtom == atom.Footer) {
			return
		}
		if n.DataAtom == atom.Pre {
			b.WriteString("\n```\n" + nodeText(n) + "\n```\n")
			return
		}
		if blocks[n.DataAtom] {
			b.WriteString("\n")
		}
		switch n.DataAtom {
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
			b.WriteString(strings.Repeat("#", int(n.Data[1]-'0')) + " ")
		case atom.Li:
			b.WriteString("- ")
		case atom.Td, atom.Th:
			b.WriteString(" | ")
		case atom.Img:
			if alt := strings.TrimSpace(attr(n, "alt")); alt != "" {
				b.WriteString("[图：" + alt + "]")
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeText(b, c, page)
	}
	if n.Type == html.ElementNode && blocks[n.DataAtom] {
		b.WriteString("\n")
	}
}

// tidyText collapses the spaces within each line, outside code, and keeps
// at most one empty line between paragraphs.
func tidyText(s string) string {
	var out []string
	code, blank := false, true
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == "```" {
			code = !code
			out, blank = append(out, "```"), false
			continue
		}
		if !code {
			line = strings.Join(strings.Fields(line), " ")
		}
		if !code && (line == "-" || line == "|") {
			line = ""
		}
		if strings.TrimSpace(line) == "" {
			if !blank && !code {
				out = append(out, "")
			}
			blank = true
			continue
		}
		// Items of a list follow one another without a line between.
		if n := len(out); strings.HasPrefix(line, "- ") && n >= 2 && out[n-1] == "" && strings.HasPrefix(out[n-2], "- ") {
			out = out[:n-1]
		}
		out, blank = append(out, line), false
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// publishedDay is the day a search service says a page was published, as
// 2006-01-02.
func publishedDay(s string) string {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, time.RFC1123, time.RFC1123Z} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if len(s) >= 10 && s[4] == '-' {
		return s[:10]
	}
	return ""
}

func buildWebResults(q string, items []webResult) *webSearchOut {
	out := &webSearchOut{Query: q, Results: []webResult{}}
	seen := map[string]bool{}
	for _, r := range items {
		link := strings.TrimSpace(r.URL)
		if link == "" || seen[link] {
			continue
		}
		seen[link] = true
		out.Results = append(out.Results, webResult{
			Title:     clip(r.Title, 200),
			URL:       link,
			Snippet:   clip(r.Snippet, 300),
			Published: publishedDay(r.Published),
		})
		if len(out.Results) == webSearchResults {
			break
		}
	}
	return out
}

// tavilySearch asks Tavily's search API.
func tavilySearch(ctx context.Context, client *http.Client, base, key, q, category, since string) (*webSearchOut, error) {
	in := map[string]any{"query": q, "topic": category, "max_results": webSearchResults, "search_depth": "basic"}
	if since != "" {
		in["time_range"] = since
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/search", strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务暂时连不上")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, newError(http.StatusBadGateway, "search_unavailable", fmt.Sprintf("搜索服务出错了（Tavily %d）", resp.StatusCode))
	}
	var body struct {
		Results []struct {
			Title         string `json:"title"`
			URL           string `json:"url"`
			Content       string `json:"content"`
			PublishedDate string `json:"published_date"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务的回答看不懂")
	}
	items := make([]webResult, 0, len(body.Results))
	for _, r := range body.Results {
		items = append(items, webResult{Title: r.Title, URL: r.URL, Snippet: r.Content, Published: r.PublishedDate})
	}
	return buildWebResults(q, items), nil
}

// braveSearch asks Brave Search API (web or news endpoint).
func braveSearch(ctx context.Context, client *http.Client, base, key, q, category, since string) (*webSearchOut, error) {
	v := url.Values{"q": {q}, "count": {strconv.Itoa(webSearchResults)}}
	switch since {
	case "day":
		v.Set("freshness", "pd")
	case "week":
		v.Set("freshness", "pw")
	case "month":
		v.Set("freshness", "pm")
	case "year":
		v.Set("freshness", "py")
	}
	path := "/res/v1/web/search"
	if category == "news" {
		path = "/res/v1/news/search"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务暂时连不上")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, newError(http.StatusBadGateway, "search_unavailable", fmt.Sprintf("搜索服务出错了（Brave %d）", resp.StatusCode))
	}
	type braveItem struct {
		Title       string `json:"title"`
		URL         string `json:"url"`
		Description string `json:"description"`
		PageAge     string `json:"page_age"`
	}
	var body struct {
		Web struct {
			Results []braveItem `json:"results"`
		} `json:"web"`
		Results []braveItem `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务的回答看不懂")
	}
	raw := body.Web.Results
	if category == "news" && len(body.Results) > 0 {
		raw = body.Results
	}
	items := make([]webResult, 0, len(raw))
	for _, r := range raw {
		items = append(items, webResult{Title: r.Title, URL: r.URL, Snippet: r.Description, Published: r.PageAge})
	}
	return buildWebResults(q, items), nil
}

// serperSearch asks Serper (Google Search API).
func serperSearch(ctx context.Context, client *http.Client, base, key, q, category, since string) (*webSearchOut, error) {
	in := map[string]any{"q": q, "num": webSearchResults}
	switch since {
	case "day":
		in["tbs"] = "qdr:d"
	case "week":
		in["tbs"] = "qdr:w"
	case "month":
		in["tbs"] = "qdr:m"
	case "year":
		in["tbs"] = "qdr:y"
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	path := "/search"
	if category == "news" {
		path = "/news"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-KEY", key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务暂时连不上")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, newError(http.StatusBadGateway, "search_unavailable", fmt.Sprintf("搜索服务出错了（Serper %d）", resp.StatusCode))
	}
	type serperItem struct {
		Title   string `json:"title"`
		Link    string `json:"link"`
		Snippet string `json:"snippet"`
		Date    string `json:"date"`
	}
	var body struct {
		Organic []serperItem `json:"organic"`
		News    []serperItem `json:"news"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务的回答看不懂")
	}
	list := body.Organic
	if category == "news" && len(body.News) > 0 {
		list = body.News
	}
	items := make([]webResult, 0, len(list))
	for _, r := range list {
		items = append(items, webResult{Title: r.Title, URL: r.Link, Snippet: r.Snippet, Published: r.Date})
	}
	return buildWebResults(q, items), nil
}

// exaSearch asks Exa's search API.
func exaSearch(ctx context.Context, client *http.Client, base, key, q, category, since string) (*webSearchOut, error) {
	in := map[string]any{
		"query":      q,
		"numResults": webSearchResults,
		"type":       "auto",
		"contents":   map[string]any{"highlights": map[string]any{"numSentences": 2}},
	}
	if category == "news" {
		in["category"] = "news"
	}
	now := time.Now().UTC()
	switch since {
	case "day":
		in["startPublishedDate"] = now.AddDate(0, 0, -1).Format(time.RFC3339)
	case "week":
		in["startPublishedDate"] = now.AddDate(0, 0, -7).Format(time.RFC3339)
	case "month":
		in["startPublishedDate"] = now.AddDate(0, -1, 0).Format(time.RFC3339)
	case "year":
		in["startPublishedDate"] = now.AddDate(-1, 0, 0).Format(time.RFC3339)
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/search", strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务暂时连不上")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, newError(http.StatusBadGateway, "search_unavailable", fmt.Sprintf("搜索服务出错了（Exa %d）", resp.StatusCode))
	}
	var body struct {
		Results []struct {
			Title         string   `json:"title"`
			URL           string   `json:"url"`
			PublishedDate string   `json:"publishedDate"`
			Highlights    []string `json:"highlights"`
			Text          string   `json:"text"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务的回答看不懂")
	}
	items := make([]webResult, 0, len(body.Results))
	for _, r := range body.Results {
		snippet := strings.Join(r.Highlights, " ")
		if strings.TrimSpace(snippet) == "" {
			snippet = r.Text
		}
		items = append(items, webResult{Title: r.Title, URL: r.URL, Snippet: snippet, Published: r.PublishedDate})
	}
	return buildWebResults(q, items), nil
}

// bochaSearch asks Bocha (博查) web search API.
func bochaSearch(ctx context.Context, client *http.Client, base, key, q, category, since string) (*webSearchOut, error) {
	freshness := "noLimit"
	switch since {
	case "day":
		freshness = "oneDay"
	case "week":
		freshness = "oneWeek"
	case "month":
		freshness = "oneMonth"
	case "year":
		freshness = "oneYear"
	}
	in := map[string]any{"query": q, "count": webSearchResults, "summary": true, "freshness": freshness}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/web-search", strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务暂时连不上")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, newError(http.StatusBadGateway, "search_unavailable", fmt.Sprintf("搜索服务出错了（Bocha %d）", resp.StatusCode))
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			WebPages struct {
				Value []struct {
					Name          string `json:"name"`
					URL           string `json:"url"`
					Snippet       string `json:"snippet"`
					Summary       string `json:"summary"`
					DatePublished string `json:"datePublished"`
				} `json:"value"`
			} `json:"webPages"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, newError(http.StatusBadGateway, "search_unavailable", "搜索服务的回答看不懂")
	}
	if body.Code != 0 && body.Code != http.StatusOK {
		return nil, newError(http.StatusBadGateway, "search_unavailable", fmt.Sprintf("搜索服务出错了（Bocha %d）", body.Code))
	}
	items := make([]webResult, 0, len(body.Data.WebPages.Value))
	for _, r := range body.Data.WebPages.Value {
		snippet := r.Summary
		if strings.TrimSpace(snippet) == "" {
			snippet = r.Snippet
		}
		items = append(items, webResult{Title: r.Name, URL: r.URL, Snippet: snippet, Published: r.DatePublished})
	}
	return buildWebResults(q, items), nil
}
