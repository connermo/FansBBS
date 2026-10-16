// Package kb turns posts into a searchable knowledge base: it splits
// Markdown into chunks, tokenizes and embeds them, and answers searches.
package kb

import (
	"strconv"
	"strings"
	"unicode"
)

// PostgreSQL's built-in text search cannot segment Chinese, so tokenizing
// happens here and PostgreSQL only stores and matches the resulting lexemes.
// Runs of CJK characters become overlapping bigrams ("内核技术" -> 内核, 核技,
// 技术), which needs no dictionary and still matches any phrase of two or more
// characters. Other letters and digits form lower-cased words.
//
// Tokens contain only letters and digits, which is what makes it safe to
// write them into tsvector and tsquery literals below.

const maxTokenRunes = 64

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Tokenize returns the search tokens of text, in order, with repeats.
func Tokenize(text string) []string {
	var tokens []string
	var word, cjk []rune

	flushWord := func() {
		if len(word) > 0 {
			if len(word) > maxTokenRunes {
				word = word[:maxTokenRunes]
			}
			tokens = append(tokens, string(word))
			word = word[:0]
		}
	}
	flushCJK := func() {
		switch {
		case len(cjk) == 1:
			tokens = append(tokens, string(cjk))
		case len(cjk) > 1:
			for i := 0; i+1 < len(cjk); i++ {
				tokens = append(tokens, string(cjk[i:i+2]))
			}
		}
		cjk = cjk[:0]
	}

	for _, r := range text {
		switch {
		case isCJK(r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word = append(word, unicode.ToLower(r))
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return tokens
}

// Limits of the tsvector type.
const (
	maxPosition         = 16383
	maxPositionsPerWord = 256
)

// TSVector builds a tsvector literal for a chunk. Tokens from the title and
// heading get weight A so that they rank above matches in the body.
func TSVector(titleAndHeading, body string) string {
	positions := map[string][]string{}
	var order []string
	pos := 0
	add := func(text, weight string) {
		for _, tok := range Tokenize(text) {
			pos++
			if pos > maxPosition {
				return
			}
			if _, seen := positions[tok]; !seen {
				order = append(order, tok)
			}
			if len(positions[tok]) < maxPositionsPerWord {
				positions[tok] = append(positions[tok], strconv.Itoa(pos)+weight)
			}
		}
	}
	add(titleAndHeading, "A")
	add(body, "")

	var b strings.Builder
	for i, tok := range order {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("'" + tok + "':" + strings.Join(positions[tok], ","))
	}
	return b.String()
}

const maxQueryTokens = 48

// minPrefixRunes is the shortest word of a query that also matches longer
// words starting with it, so that system finds systemd. Shorter ones would
// match too much.
const minPrefixRunes = 3

// TSQuery builds a tsquery literal that matches chunks containing any of the
// query's tokens; ranking then favours chunks containing more of them. Words
// of letters and digits match as prefixes; CJK bigrams match whole. It
// returns "" when the query has no searchable tokens.
func TSQuery(query string) string {
	seen := map[string]bool{}
	var terms []string
	for _, tok := range Tokenize(query) {
		if seen[tok] {
			continue
		}
		seen[tok] = true
		term := "'" + tok + "'"
		if r := []rune(tok); len(r) >= minPrefixRunes && !isCJK(r[0]) {
			term += ":*"
		}
		terms = append(terms, term)
		if len(terms) == maxQueryTokens {
			break
		}
	}
	return strings.Join(terms, " | ")
}
