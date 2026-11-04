package kb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"内核技术", []string{"内核", "核技", "技术"}},
		{"树莓派支持 64 位", []string{"树莓", "莓派", "派支", "支持", "64", "位"}},
		{"Run `uname -m` on Arm64!", []string{"run", "uname", "m", "on", "arm64"}},
		{"x86_64、aarch64", []string{"x86", "64", "aarch64"}},
		{"it's a 'quote' \\ test", []string{"it", "s", "a", "quote", "test"}},
		{"", nil},
		{"。，！", nil},
	}
	for _, tt := range tests {
		if got := Tokenize(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Tokenize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTSVectorAndQuery(t *testing.T) {
	if got, want := TSVector("内核 kernel", "kernel 内核"), `'内核':1A,4 'kernel':2A,3`; got != want {
		t.Errorf("TSVector = %s, want %s", got, want)
	}
	if got, want := TSQuery("内核 内核 panic go"), `'内核' | 'panic':* | 'go'`; got != want {
		t.Errorf("TSQuery = %s, want %s", got, want)
	}
	if got := TSQuery("？！"); got != "" {
		t.Errorf("TSQuery of punctuation = %q, want empty", got)
	}
}

func TestSplit(t *testing.T) {
	md := "开头一段。\n\n# 安装\n\n先装依赖。\n\n## 编译\n\n```sh\nmake -j8\n\n# not a heading\nmake install\n```\n\n完成。\n\n# 排错\n\n看日志。"
	got := Split(md)
	want := []Chunk{
		{"", "开头一段。"},
		{"安装", "先装依赖。"},
		{"安装 > 编译", "```sh\nmake -j8\n\n# not a heading\nmake install\n```\n\n完成。"},
		{"排错", "看日志。"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Split:\n got %#v\nwant %#v", got, want)
	}
}

func TestSplitLongContent(t *testing.T) {
	// Many paragraphs are packed up to the target size.
	para := strings.Repeat("字", 500)
	chunks := Split(strings.Join([]string{para, para, para, para, para}, "\n\n"))
	if len(chunks) != 3 {
		t.Fatalf("5 paragraphs of 500 runes made %d chunks, want 3", len(chunks))
	}

	// One oversized paragraph is cut at sentence ends, losing nothing.
	sentence := strings.Repeat("句", 99) + "。"
	long := strings.Repeat(sentence, 50)
	chunks = Split(long)
	var joined strings.Builder
	for _, c := range chunks {
		if n := utf8.RuneCountInString(c.Content); n > targetRunes {
			t.Errorf("prose chunk has %d runes, want at most %d", n, targetRunes)
		}
		if !strings.HasSuffix(c.Content, "。") {
			t.Errorf("prose chunk does not end at a sentence end: …%q", c.Content[len(c.Content)-12:])
		}
		joined.WriteString(c.Content)
	}
	if joined.String() != long {
		t.Error("splitting prose lost or reordered text")
	}

	// An oversized code block is cut between lines and each piece is fenced.
	code := "```go\n" + strings.Repeat("fmt.Println(\"hello, world\")\n", 200) + "```"
	chunks = Split(code)
	if len(chunks) < 2 {
		t.Fatalf("oversized code block made %d chunks, want several", len(chunks))
	}
	lines := 0
	for _, c := range chunks {
		if !strings.HasPrefix(c.Content, "```go\n") || !strings.HasSuffix(c.Content, "\n```") {
			t.Fatalf("code piece is not fenced: %q", c.Content)
		}
		lines += strings.Count(c.Content, "fmt.Println")
	}
	if lines != 200 {
		t.Errorf("code pieces hold %d lines, want 200", lines)
	}
}

func TestHTTPEmbedder(t *testing.T) {
	dims := Dimensions
	var batches []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		batches = append(batches, len(req.Input))
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		var data []item
		// Reply out of order: the index decides which text a vector is for.
		for i := len(req.Input) - 1; i >= 0; i-- {
			vec := make([]float32, dims)
			vec[0] = float32(len(req.Input[i]))
			data = append(data, item{Index: i, Embedding: vec})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()

	e := &HTTPEmbedder{BaseURL: srv.URL + "/v1/", Model: "bge-m3", APIKey: "secret"}
	texts := make([]string, 20)
	for i := range texts {
		texts[i] = strings.Repeat("x", i+1)
	}
	vectors, err := e.Embed(context.Background(), texts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(batches, []int{16, 4}) {
		t.Errorf("batches = %v, want [16 4]", batches)
	}
	for i, v := range vectors {
		if v[0] != float32(i+1) {
			t.Fatalf("vector %d belongs to a text of length %v", i, v[0])
		}
	}

	dims = 768
	if _, err := e.Embed(context.Background(), texts[:1]); err == nil || !strings.Contains(err.Error(), "768 dimensions") {
		t.Errorf("wrong dimension: err = %v, want a dimension error", err)
	}
}

func TestHardWrap(t *testing.T) {
	if got := hardWrap("短", 4); !reflect.DeepEqual(got, []string{"短"}) {
		t.Fatalf("short line: %q", got)
	}
	// Counted in characters, not bytes, so a Chinese line is not cut mid-rune.
	got := hardWrap("一二三四五六七八九", 4)
	if want := []string{"一二三四", "五六七八", "九"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("hardWrap = %q, want %q", got, want)
	}
	if got := hardWrap("abcdefgh", 4); !reflect.DeepEqual(got, []string{"abcd", "efgh"}) {
		t.Fatalf("exact multiple: %q", got)
	}
}

func TestSplitUnbrokenLine(t *testing.T) {
	// One line with nowhere to break, such as a minified blob, still ends up
	// in pieces small enough to embed.
	chunks := Split(strings.Repeat("字", 3*maxRunes))
	if len(chunks) < 3 {
		t.Fatalf("got %d chunks", len(chunks))
	}
	total := 0
	for _, c := range chunks {
		n := utf8.RuneCountInString(c.Content)
		if n > maxRunes {
			t.Fatalf("chunk of %d runes, above %d", n, maxRunes)
		}
		total += n
	}
	if total != 3*maxRunes {
		t.Fatalf("pieces hold %d runes, want %d", total, 3*maxRunes)
	}
}

func TestFuseWeighsQuality(t *testing.T) {
	hit := func(id int64) store.KBHit { return store.KBHit{ChunkID: id, Post: store.Post{ID: id}} }
	plain, liked, featured, reported, both := hit(1), hit(2), hit(3), hit(4), hit(5)
	liked.Post.LikeCount = 10
	featured.Post.Featured = true
	reported.Reported = true
	// Each list holds its fragments in this order of relevance.
	keyword := []store.KBHit{both, reported, plain, liked, featured}
	vector := []store.KBHit{both}
	got := fuse([][]store.KBHit{keyword, vector}, 10)
	var ids []int64
	for _, h := range got {
		ids = append(ids, h.ChunkID)
	}
	// Found twice beats any weighing; featured and liked rise past plain;
	// reported falls behind it.
	want := []int64{5, 3, 2, 1, 4}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("order = %v, want %v", ids, want)
	}
}

func TestSiteSearchOrder(t *testing.T) {
	hit := func(id int64, day int, score float64) store.KBHit {
		return store.KBHit{Post: store.Post{ID: id, CreatedAt: time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC)}, Score: score}
	}
	// Older title beats a highly relevant recent body; title scores do not
	// affect chronology. Duplicate fragments must not consume a result slot.
	titles := []store.KBHit{hit(1, 1, 100), hit(2, 3, 0)}
	content := []store.KBHit{hit(3, 4, 10), hit(2, 3, 20), hit(3, 4, 9), hit(4, 2, 10), hit(5, 5, 1)}
	got := siteSearchOrder(titles, content, 4)
	var ids []int64
	for _, h := range got {
		ids = append(ids, h.Post.ID)
	}
	if !reflect.DeepEqual(ids, []int64{2, 1, 3, 4}) {
		t.Fatalf("order = %v", ids)
	}
	if got := siteSearchOrder(titles, content, 1); len(got) != 1 || got[0].Post.ID != 2 {
		t.Fatalf("title limit = %v", got)
	}
	if got := siteSearchOrder(nil, nil, 4); len(got) != 0 {
		t.Fatal(got)
	}
}
