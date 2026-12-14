package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // for image.DecodeConfig
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"git.cocotask.com/connermo/fansbbs/internal/store"
	"git.cocotask.com/connermo/fansbbs/internal/thumb"
)

// linkFetcher fetches what links in posts lead to, for the cards pages show
// in their place: a page's title, description and image from its Open
// Graph tags, and from GitHub, Bilibili and YouTube what their APIs say.
// Like webhooks, it reaches only addresses on the public internet.
type linkFetcher struct {
	client       *http.Client
	allowPrivate bool
	githubToken  string
	// Where the sites' APIs are, and GitHub's pages when set; tests point
	// them elsewhere.
	githubAPI, bilibiliAPI, youtubeOEmbed, githubPage string
	// slots bounds how many links are fetched at once.
	slots chan struct{}
}

const (
	linkFetchTimeout = 10 * time.Second
	linkPageBytes    = 1 << 20
	linkAPIBytes     = 1 << 20
	linkImageBytes   = 5 << 20
	// The image kept is no larger than this on a side, or the original
	// when it is smaller than both of these.
	linkImageSide     = 480
	linkImageKeepSize = 256 << 10
	linkUserAgent     = "Mozilla/5.0 (compatible; FansBBSBot/1.0; +link preview)"
)

func newLinkFetcher(allowPrivate bool, githubToken string) *linkFetcher {
	f := &linkFetcher{
		allowPrivate:  allowPrivate,
		githubToken:   githubToken,
		githubAPI:     "https://api.github.com",
		bilibiliAPI:   "https://api.bilibili.com",
		youtubeOEmbed: "https://www.youtube.com/oembed",
		slots:         make(chan struct{}, 4),
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: f.checkDial}
	f.client = &http.Client{
		Timeout: linkFetchTimeout,
		Transport: &http.Transport{
			// No proxy: the address check has to see the real target.
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 8 * time.Second,
			MaxIdleConnsPerHost:   2,
			IdleConnTimeout:       time.Minute,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			_, err := f.normalize(req.URL.String())
			return err
		},
	}
	return f
}

// checkDial runs on the address a name resolved to, as for webhooks.
func (f *linkFetcher) checkDial(_, address string, _ syscall.RawConn) error {
	if f.allowPrivate {
		return nil
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !publicAddress(ap.Addr()) {
		return errPrivateAddress
	}
	return nil
}

var errBadLink = errors.New("not a link the server fetches")

// normalize returns the form of a link it is kept under: http or https,
// on the usual ports, without credentials or a fragment.
func (f *linkFetcher) normalize(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return "", errBadLink
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Opaque != "" {
		return "", errBadLink
	}
	u.Host = strings.ToLower(u.Host)
	host := u.Hostname()
	if !f.allowPrivate {
		if port := u.Port(); port != "" && port != "80" && port != "443" {
			return "", errBadLink
		}
		if ip, err := netip.ParseAddr(host); err == nil {
			if !publicAddress(ip) {
				return "", errPrivateAddress
			}
		} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return "", errPrivateAddress
		}
	}
	u.Fragment, u.RawFragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

// statusError is an answer other than success.
type statusError int

func (e statusError) Error() string { return "status " + strconv.Itoa(int(e)) }

// linkErrorCode is the short reason a fetch failed, for the log.
func linkErrorCode(err error) string {
	var status statusError
	switch {
	case errors.Is(err, errPrivateAddress):
		return "blocked"
	case errors.Is(err, errBadLink):
		return "bad_link"
	case errors.Is(err, errNotPage):
		return "not_a_page"
	case errors.Is(err, errNoTitle):
		return "no_title"
	case errors.As(err, &status):
		return "status_" + strconv.Itoa(int(status))
	case errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	return "failed"
}

// fetched is what a fetch found, and how long it holds.
type fetched struct {
	store.FetchedLink
	refresh  time.Duration
	imageURL string
	// note says what went wrong on the way, for the log.
	note string
}

// Fetch finds what link leads to. Its image is fetched too; that failing
// does not fail the link.
func (f *linkFetcher) Fetch(ctx context.Context, link string) (*fetched, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*linkFetchTimeout)
	defer cancel()
	u, err := url.Parse(link)
	if err != nil {
		return nil, errBadLink
	}
	var got *fetched
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	switch site, id := videoOf(u); {
	case audioPath.MatchString(u.Path):
		got, err = f.audio(ctx, link)
	case site == "bilibili":
		got, err = f.bilibili(ctx, id)
	case site == "youtube":
		got, err = f.youtube(ctx, id)
	case host == "github.com":
		// What the API does not know, such as a file in a repository,
		// GitHub's own page tells.
		var apiErr error
		if got, apiErr = f.github(ctx, u); got == nil {
			page := link
			if f.githubPage != "" {
				page = f.githubPage + u.RequestURI()
			}
			got, err = f.page(ctx, page)
			if err == nil && apiErr != nil {
				// The API may tell next time.
				got.refresh, got.note = time.Hour, "github api: "+apiErr.Error()
			}
		}
	default:
		got, err = f.page(ctx, link)
	}
	if err != nil {
		return nil, err
	}
	if got.imageURL != "" {
		var imageErr error
		if got.Image, got.ImageType, imageErr = f.image(ctx, got.imageURL); imageErr != nil && got.note == "" {
			got.note = "image: " + imageErr.Error()
		}
	}
	return got, nil
}

func (f *linkFetcher) get(ctx context.Context, link string, header map[string]string) (*http.Response, error) {
	if _, err := f.normalize(link); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, errBadLink
	}
	req.Header.Set("User-Agent", linkUserAgent)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		resp.Body.Close()
		return nil, statusError(resp.StatusCode)
	}
	return resp, nil
}

func (f *linkFetcher) getJSON(ctx context.Context, link string, header map[string]string, v any) error {
	resp, err := f.get(ctx, link, header)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, linkAPIBytes)).Decode(v)
}

// clip cuts s, its spaces collapsed, to n characters.
func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

var (
	errNotPage = errors.New("not a web page")
	errNoTitle = errors.New("the page has no title")
)

// page reads a web page's head: its Open Graph and Twitter tags, else its
// title and description.
func (f *linkFetcher) page(ctx context.Context, link string) (*fetched, error) {
	resp, err := f.get(ctx, link, map[string]string{
		"Accept":          "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5",
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if mt, _, _ := mime.ParseMediaType(ct); mt != "text/html" && mt != "application/xhtml+xml" {
		return nil, fmt.Errorf("%w: %s", errNotPage, mt)
	}
	body, err := charset.NewReader(io.LimitReader(resp.Body, linkPageBytes), ct)
	if err != nil {
		return nil, err
	}
	meta, title := readHead(body)
	pick := func(names ...string) string {
		for _, n := range names {
			if v := strings.TrimSpace(meta[n]); v != "" {
				return v
			}
		}
		return ""
	}
	got := &fetched{refresh: 7 * 24 * time.Hour}
	got.Kind = "page"
	got.Title = clip(pick("og:title", "twitter:title"), 200)
	if got.Title == "" {
		got.Title = clip(title, 200)
	}
	if got.Title == "" {
		return nil, errNoTitle
	}
	got.Description = clip(pick("og:description", "twitter:description", "description"), 300)
	final := resp.Request.URL
	got.SiteName = clip(pick("og:site_name", "application-name"), 60)
	if got.SiteName == "" {
		got.SiteName = strings.TrimPrefix(final.Hostname(), "www.")
	}
	if img := pick("og:image:secure_url", "og:image", "og:image:url", "twitter:image", "twitter:image:src"); img != "" {
		if u, err := final.Parse(img); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
			got.imageURL = u.String()
		}
	}
	return got, nil
}

// readHead reads the meta tags of a page's head, by property or name, and
// its title. It stops where the body begins.
func readHead(r io.Reader) (meta map[string]string, title string) {
	meta = map[string]string{}
	z := html.NewTokenizer(r)
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return meta, title
		case html.TextToken:
			if inTitle {
				title += string(z.Text())
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "title":
				inTitle = false
			case "head":
				return meta, title
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch string(name) {
			case "body":
				return meta, title
			case "title":
				inTitle = title == ""
			case "meta":
				var key, content string
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					switch string(k) {
					case "property", "name":
						if key == "" {
							key = strings.ToLower(strings.TrimSpace(string(v)))
						}
					case "content":
						content = string(v)
					}
				}
				if key != "" {
					if _, seen := meta[key]; !seen {
						meta[key] = content
					}
				}
			}
		}
	}
}

// githubReserved are the first parts of GitHub paths that are not an
// account's.
var githubReserved = map[string]bool{
	"about": true, "apps": true, "collections": true, "contact": true, "customer-stories": true, "enterprise": true,
	"explore": true, "features": true, "login": true, "marketplace": true, "new": true, "notifications": true,
	"orgs": true, "organizations": true, "pricing": true, "pulls": true, "issues": true, "search": true,
	"settings": true, "signup": true, "sponsors": true, "topics": true, "trending": true, "join": true, "site": true,
}

var githubName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// githubError is why the API did not tell, when it may next time: not for
// what it does not know.
func githubError(err error) error {
	var status statusError
	if err == nil || (errors.As(err, &status) && status == http.StatusNotFound) {
		return nil
	}
	return err
}

// github reads a repository, issue or pull request from GitHub's API. It
// returns nil for any other GitHub page, or what the API will not tell,
// with the reason when it may tell later: it was out of reach, or its
// limit was reached.
func (f *linkFetcher) github(ctx context.Context, u *url.URL) (*fetched, error) {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || githubReserved[strings.ToLower(parts[0])] || !githubName.MatchString(parts[0]) {
		return nil, nil
	}
	owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
	if !githubName.MatchString(repo) {
		return nil, nil
	}
	header := map[string]string{"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
	if f.githubToken != "" {
		header["Authorization"] = "Bearer " + f.githubToken
	}
	avatar := func(a string) string {
		if a == "" {
			return ""
		}
		if strings.Contains(a, "?") {
			return a + "&s=96"
		}
		return a + "?s=96"
	}
	switch {
	case len(parts) == 2:
		var r struct {
			FullName    string   `json:"full_name"`
			Description string   `json:"description"`
			Stars       int      `json:"stargazers_count"`
			Forks       int      `json:"forks_count"`
			Language    string   `json:"language"`
			Archived    bool     `json:"archived"`
			Topics      []string `json:"topics"`
			License     *struct {
				SPDX string `json:"spdx_id"`
			} `json:"license"`
			Owner struct {
				Avatar string `json:"avatar_url"`
			} `json:"owner"`
		}
		if err := f.getJSON(ctx, f.githubAPI+"/repos/"+owner+"/"+repo, header, &r); err != nil || r.FullName == "" {
			return nil, githubError(err)
		}
		got := &fetched{refresh: 24 * time.Hour, imageURL: avatar(r.Owner.Avatar)}
		got.Kind, got.SiteName, got.Title, got.Description = "github_repo", "GitHub", r.FullName, clip(r.Description, 300)
		details := map[string]any{"stars": r.Stars, "forks": r.Forks}
		if r.Language != "" {
			details["language"] = r.Language
		}
		if r.License != nil && r.License.SPDX != "" && r.License.SPDX != "NOASSERTION" {
			details["license"] = r.License.SPDX
		}
		if r.Archived {
			details["archived"] = true
		}
		if len(r.Topics) > 0 {
			details["topics"] = r.Topics[:min(len(r.Topics), 5)]
		}
		got.Details = details
		return got, nil

	case len(parts) >= 4 && (parts[2] == "issues" || parts[2] == "pull"):
		n, err := strconv.Atoi(parts[3])
		if err != nil || n <= 0 {
			return nil, nil
		}
		var r struct {
			Title       string `json:"title"`
			Body        string `json:"body"`
			State       string `json:"state"`
			StateReason string `json:"state_reason"`
			Draft       bool   `json:"draft"`
			Comments    int    `json:"comments"`
			CreatedAt   string `json:"created_at"`
			User        struct {
				Login  string `json:"login"`
				Avatar string `json:"avatar_url"`
			} `json:"user"`
			Labels []struct {
				Name string `json:"name"`
			} `json:"labels"`
			PullRequest *struct {
				MergedAt *string `json:"merged_at"`
			} `json:"pull_request"`
		}
		if err := f.getJSON(ctx, f.githubAPI+"/repos/"+owner+"/"+repo+"/issues/"+strconv.Itoa(n), header, &r); err != nil || r.Title == "" {
			return nil, githubError(err)
		}
		got := &fetched{refresh: 6 * time.Hour, imageURL: avatar(r.User.Avatar)}
		got.Kind, got.SiteName, got.Title, got.Description = "github_issue", "GitHub", clip(r.Title, 200), excerptOf(r.Body)
		state := r.State
		if r.PullRequest != nil {
			got.Kind = "github_pull"
			if r.PullRequest.MergedAt != nil {
				state = "merged"
			} else if r.Draft && state == "open" {
				state = "draft"
			}
		}
		details := map[string]any{"repo": owner + "/" + repo, "number": n, "state": state, "author": r.User.Login, "comments": r.Comments}
		if r.StateReason != "" {
			details["state_reason"] = r.StateReason
		}
		if r.CreatedAt != "" {
			details["created_at"] = r.CreatedAt
		}
		var labels []string
		for _, l := range r.Labels[:min(len(r.Labels), 5)] {
			labels = append(labels, l.Name)
		}
		if len(labels) > 0 {
			details["labels"] = labels
		}
		got.Details = details
		return got, nil
	}
	return nil, nil
}

var (
	bilibiliVideo = regexp.MustCompile(`^(BV[0-9A-Za-z]{10}|av[0-9]{1,12})$`)
	youtubeVideo  = regexp.MustCompile(`^[0-9A-Za-z_-]{11}$`)
)

// videoOf reads a link to a video page as the web pages do: the site and
// the video's ID, or nothing.
func videoOf(u *url.URL) (site, id string) {
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(strings.TrimPrefix(host, "www."), "m.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case host == "bilibili.com" && len(parts) == 2 && parts[0] == "video" && bilibiliVideo.MatchString(parts[1]):
		return "bilibili", parts[1]
	case host == "youtu.be" && len(parts) == 1:
		id = parts[0]
	case host == "youtube.com" || host == "music.youtube.com":
		if len(parts) == 1 && parts[0] == "watch" {
			id = u.Query().Get("v")
		} else if len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed") {
			id = parts[1]
		}
	}
	if youtubeVideo.MatchString(id) {
		return "youtube", id
	}
	return "", ""
}

func (f *linkFetcher) bilibili(ctx context.Context, id string) (*fetched, error) {
	q := url.Values{}
	if strings.HasPrefix(id, "BV") {
		q.Set("bvid", id)
	} else {
		q.Set("aid", strings.TrimPrefix(id, "av"))
	}
	var r struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Title    string `json:"title"`
			Desc     string `json:"desc"`
			Pic      string `json:"pic"`
			Duration int    `json:"duration"`
			Pubdate  int64  `json:"pubdate"`
			Owner    struct {
				Name string `json:"name"`
			} `json:"owner"`
			Stat struct {
				View int `json:"view"`
			} `json:"stat"`
		} `json:"data"`
	}
	header := map[string]string{"Referer": "https://www.bilibili.com/"}
	if err := f.getJSON(ctx, f.bilibiliAPI+"/x/web-interface/view?"+q.Encode(), header, &r); err != nil {
		return nil, err
	}
	if r.Code != 0 || r.Data.Title == "" {
		return nil, fmt.Errorf("bilibili: %d %s", r.Code, r.Message)
	}
	pic := r.Data.Pic
	if strings.HasPrefix(pic, "//") {
		pic = "https:" + pic
	}
	got := &fetched{refresh: 7 * 24 * time.Hour, imageURL: pic}
	got.Kind, got.SiteName, got.Title = "bilibili", "哔哩哔哩", clip(r.Data.Title, 200)
	if d := strings.TrimSpace(r.Data.Desc); d != "-" {
		got.Description = clip(d, 300)
	}
	got.Details = map[string]any{"author": r.Data.Owner.Name, "duration": r.Data.Duration, "views": r.Data.Stat.View}
	return got, nil
}

func (f *linkFetcher) youtube(ctx context.Context, id string) (*fetched, error) {
	q := url.Values{"url": {"https://www.youtube.com/watch?v=" + id}, "format": {"json"}}
	var r struct {
		Title  string `json:"title"`
		Author string `json:"author_name"`
	}
	if err := f.getJSON(ctx, f.youtubeOEmbed+"?"+q.Encode(), nil, &r); err != nil {
		return nil, err
	}
	if r.Title == "" {
		return nil, errNoTitle
	}
	// The 16:9 frame, without the bars of the larger ones.
	got := &fetched{refresh: 7 * 24 * time.Hour, imageURL: "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg"}
	got.Kind, got.SiteName, got.Title = "youtube", "YouTube", clip(r.Title, 200)
	got.Details = map[string]any{"author": r.Author}
	return got, nil
}

var linkImageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// image fetches an image and returns a small copy of it.
func (f *linkFetcher) image(ctx context.Context, link string) ([]byte, string, error) {
	resp, err := f.get(ctx, link, map[string]string{"Accept": "image/webp,image/*;q=0.9"})
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, linkImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	return linkThumbnail(data)
}

func linkThumbnail(data []byte) ([]byte, string, error) {
	if len(data) > linkImageBytes {
		return nil, "", errors.New("image too large")
	}
	kind := http.DetectContentType(data)
	if !linkImageTypes[kind] {
		return nil, "", fmt.Errorf("not an image: %s", kind)
	}
	previewSlots <- struct{}{}
	out, outKind, err := thumb.Make(data, linkImageSide)
	<-previewSlots
	if err != nil {
		return nil, "", err
	}
	if out != nil {
		return out, outKind, nil
	}
	// Small enough already, or one thumb does not make: kept as it is
	// when it is small in bytes and in pixels.
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || len(data) > linkImageKeepSize || c.Width > 2*linkImageSide || c.Height > 2*linkImageSide {
		return nil, "", errors.New("image not kept")
	}
	return data, kind, nil
}
