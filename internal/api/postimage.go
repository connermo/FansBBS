package api

import (
	"net/url"
	"regexp"
	"strings"
)

var firstLineImage = regexp.MustCompile(`!\[[^\]]*\]\(\s*(?:<([^>]+)>|([^\s]+?))(?:\s+"[^"]*")?\s*\)`)

func postImage(body string) string {
	line, _, _ := strings.Cut(strings.TrimLeft(body, "\r\n"), "\n")
	if len(line) > 4096 {
		return ""
	}
	m := firstLineImage.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	src := m[1]
	if src == "" {
		src = m[2]
	}
	u, err := url.Parse(src)
	if err != nil || u.User != nil {
		return ""
	}
	if strings.HasPrefix(src, "/media/") && u.Host == "" {
		return src
	}
	if (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		return src
	}
	return ""
}
