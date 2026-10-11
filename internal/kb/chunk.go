package kb

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Chunk is one retrievable fragment of a post.
type Chunk struct {
	// Heading is the path of Markdown headings above the fragment,
	// e.g. "安装 > 编译内核".
	Heading string
	Content string
}

const (
	// targetRunes is the size chunks are filled up to; maxRunes is the size
	// above which a single paragraph or code block gets split.
	targetRunes = 1200
	maxRunes    = 2400
)

var (
	headingLine = regexp.MustCompile(`^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$`)
	fenceLine   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
)

type block struct {
	text string
	code bool
}

// Split cuts Markdown into chunks along its structure: a heading starts a
// new chunk, paragraphs are packed together up to targetRunes, and a fenced
// code block is kept whole unless it alone exceeds maxRunes.
func Split(markdown string) []Chunk {
	var chunks []Chunk
	var path []string // headings by level; path[i] is level i+1
	var pending []block
	size := 0

	flush := func() {
		if len(pending) == 0 {
			return
		}
		parts := make([]string, len(pending))
		for i, b := range pending {
			parts[i] = b.text
		}
		chunks = append(chunks, Chunk{Heading: headingPath(path), Content: strings.Join(parts, "\n\n")})
		pending, size = nil, 0
	}
	add := func(b block) {
		n := utf8.RuneCountInString(b.text)
		if n > maxRunes {
			flush()
			for _, piece := range splitLong(b) {
				pending, size = []block{piece}, 1
				flush()
			}
			return
		}
		if size > 0 && size+n > targetRunes {
			flush()
		}
		pending = append(pending, b)
		size += n
	}

	var para []string
	endPara := func() {
		if len(para) > 0 {
			add(block{text: strings.Join(para, "\n")})
			para = nil
		}
	}

	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			endPara()
			fence := m[1]
			code := []string{line}
			for i++; i < len(lines); i++ {
				code = append(code, lines[i])
				if closesFence(lines[i], fence) {
					break
				}
			}
			add(block{text: strings.Join(code, "\n"), code: true})
			continue
		}
		if m := headingLine.FindStringSubmatch(line); m != nil {
			endPara()
			flush()
			level := len(m[1])
			for len(path) < level {
				path = append(path, "")
			}
			path = path[:level]
			path[level-1] = m[2]
			continue
		}
		if strings.TrimSpace(line) == "" {
			endPara()
			continue
		}
		para = append(para, line)
	}
	endPara()
	flush()
	return chunks
}

func closesFence(line, fence string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == ""
}

func headingPath(path []string) string {
	var parts []string
	for _, h := range path {
		if h != "" {
			parts = append(parts, h)
		}
	}
	return strings.Join(parts, " > ")
}

// splitLong cuts an oversized block into pieces of about targetRunes. Code is
// cut between lines and each piece is fenced again; prose is cut after a
// sentence end where one is in reach.
func splitLong(b block) []block {
	if !b.code {
		var out []block
		for _, piece := range splitProse(b.text) {
			out = append(out, block{text: piece})
		}
		return out
	}

	lines := strings.Split(b.text, "\n")
	open, body := lines[0], lines[1:]
	closing := strings.TrimSpace(fenceLine.FindString(open))
	if n := len(body); n > 0 && closesFence(body[n-1], closing) {
		body = body[:n-1]
	}
	var out []block
	var piece []string
	size := 0
	emit := func() {
		if len(piece) > 0 {
			out = append(out, block{text: open + "\n" + strings.Join(piece, "\n") + "\n" + closing, code: true})
			piece, size = nil, 0
		}
	}
	for _, line := range body {
		// A single line longer than a chunk is cut by length.
		for _, part := range hardWrap(line, maxRunes) {
			n := utf8.RuneCountInString(part) + 1
			if size > 0 && size+n > targetRunes {
				emit()
			}
			piece = append(piece, part)
			size += n
		}
	}
	emit()
	return out
}

func hardWrap(line string, width int) []string {
	if utf8.RuneCountInString(line) <= width {
		return []string{line}
	}
	runes := []rune(line)
	var parts []string
	for len(runes) > width {
		parts = append(parts, string(runes[:width]))
		runes = runes[width:]
	}
	return append(parts, string(runes))
}

func splitProse(text string) []string {
	runes := []rune(text)
	var pieces []string
	for len(runes) > targetRunes {
		cut := targetRunes
		// Prefer the last sentence end in the second half of the window.
		for i := targetRunes - 1; i >= targetRunes/2; i-- {
			if strings.ContainsRune("。！？.!?\n", runes[i]) {
				cut = i + 1
				break
			}
		}
		pieces = append(pieces, strings.TrimSpace(string(runes[:cut])))
		runes = runes[cut:]
	}
	if rest := strings.TrimSpace(string(runes)); rest != "" {
		pieces = append(pieces, rest)
	}
	return pieces
}
