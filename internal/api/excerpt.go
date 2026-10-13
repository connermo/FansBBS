package api

import (
	"regexp"
	"strings"
)

const excerptRunes = 120

var (
	excerptFence = regexp.MustCompile("(?m)^\\s*(```|~~~).*$")
	excerptImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	excerptLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	excerptTag   = regexp.MustCompile(`<[^>]*>`)
	// What starts a heading, quote, list item or table rule line.
	excerptLead = regexp.MustCompile(`(?m)^\s*(#{1,6}\s+|>+\s?|[-*+]\s+(\[[ xX]\]\s+)?|\d+[.)]\s+|[-|: ]{3,}$)`)
	excerptMark = regexp.MustCompile("[*~`|]+")
	// An underscore marks emphasis only at the edge of a word: the one in
	// io_uring is part of the name.
	excerptUnderOpen  = regexp.MustCompile(`(^|[^\pL\pN_])_+`)
	excerptUnderClose = regexp.MustCompile(`_+([^\pL\pN_]|$)`)
)

// excerptOf is the start of a Markdown text as one line of plain text, for
// showing under a title. It reads well enough; it is not a Markdown parser.
func excerptOf(body string) string {
	// The start is all that is needed, and the patterns then cost little.
	if len(body) > 4*1024 {
		body = strings.ToValidUTF8(body[:4*1024], "")
	}
	s := excerptFence.ReplaceAllString(body, "")
	s = excerptImage.ReplaceAllString(s, "")
	s = excerptLink.ReplaceAllString(s, "$1")
	s = excerptTag.ReplaceAllString(s, "")
	s = excerptLead.ReplaceAllString(s, "")
	s = excerptMark.ReplaceAllString(s, "")
	s = excerptUnderOpen.ReplaceAllString(s, "$1")
	s = excerptUnderClose.ReplaceAllString(s, "$1")
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > excerptRunes {
		s = strings.TrimSpace(string(r[:excerptRunes])) + "…"
	}
	return s
}
