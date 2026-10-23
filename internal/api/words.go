package api

import (
	"context"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Watched words: a list administrators keep, looked for in every post and
// reply as it is written. A word is matched whole when it is plain Latin
// text, anywhere otherwise, Chinese having no word boundaries; case does
// not matter.

type wordMatcher struct {
	words    []store.WatchedWord
	patterns []*regexp.Regexp
}

// wordsCache is the matcher every instance builds from the list, rebuilt
// when the list changes anywhere or a minute has passed.
type wordsCache struct {
	mu      sync.Mutex
	matcher *wordMatcher
	version int64
	at      time.Time
}

const wordsVersionKey = "watched-words"

var latinWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 '_-]*$`)

func wordPattern(word string) *regexp.Regexp {
	if latinWord.MatchString(word) {
		return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(word) + `\b`)
	}
	return regexp.MustCompile(`(?i)` + regexp.QuoteMeta(word))
}

func (s *Server) wordMatcher(ctx context.Context) (*wordMatcher, error) {
	c := &s.words
	c.mu.Lock()
	defer c.mu.Unlock()
	version, err := s.cache.Version(ctx, wordsVersionKey)
	if err != nil {
		version = -1 // read the list rather than trust the one here
	}
	if c.matcher != nil && version == c.version && version >= 0 && time.Since(c.at) < time.Minute {
		return c.matcher, nil
	}
	words, err := s.store.ListWatchedWords(ctx)
	if err != nil {
		return nil, err
	}
	m := &wordMatcher{words: words, patterns: make([]*regexp.Regexp, len(words))}
	for i, w := range words {
		m.patterns[i] = wordPattern(w.Word)
	}
	c.matcher, c.version, c.at = m, version, time.Now()
	return m, nil
}

// wordsChanged makes every instance rebuild its matcher.
func (s *Server) wordsChanged(ctx context.Context) {
	_ = s.cache.Bump(context.WithoutCancel(ctx), wordsVersionKey)
	s.words.mu.Lock()
	s.words.matcher = nil
	s.words.mu.Unlock()
}

// covered is a match with every character covered.
func covered(match string) string { return strings.Repeat("*", utf8.RuneCountInString(match)) }

// A wordVerdict is what the watched words make of a text.
type wordVerdict struct {
	Blocked, Review, Censored []string
}

// orEmpty is the list, or an empty one in place of none, which reads as
// [] rather than null.
func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// judge finds the watched words in texts and covers the censored ones in
// place.
func (m *wordMatcher) judge(texts ...*string) wordVerdict {
	var v wordVerdict
	for i, w := range m.words {
		pat := m.patterns[i]
		hit := false
		for _, t := range texts {
			if pat.MatchString(*t) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		switch w.Action {
		case store.WordBlock:
			v.Blocked = append(v.Blocked, w.Word)
		case store.WordReview:
			v.Review = append(v.Review, w.Word)
		case store.WordCensor:
			v.Censored = append(v.Censored, w.Word)
			for _, t := range texts {
				*t = pat.ReplaceAllStringFunc(*t, covered)
			}
		}
	}
	return v
}

// screen applies the watched words to what the caller is about to write
// in the forum: refuses it when it has a blocked word, covers censored
// ones in place, and returns why it should wait for a moderator when it
// has a word to review, unless the caller moderates there. An edit cannot
// wait, so review words refuse it too.
func (s *Server) screen(ctx context.Context, forumID int64, editing bool, texts ...*string) (reason string, err error) {
	m, err := s.wordMatcher(ctx)
	if err != nil {
		return "", storeError(ctx, err, "watched words")
	}
	if len(m.words) == 0 {
		return "", nil
	}
	v := m.judge(texts...)
	if len(v.Blocked) > 0 {
		logx.Emit(ctx, logx.Event{Name: logx.ContentBlocked, Code: "blocked_words", Attrs: logx.Attrs{"words": v.Blocked, "editing": editing}}.Target("forum", forumID, ""))
		return "", newError(http.StatusUnprocessableEntity, "blocked_words", "the text has words not allowed here: "+strings.Join(v.Blocked, ", "))
	}
	if len(v.Review) == 0 {
		return "", nil
	}
	p := currentPrincipal(ctx)
	exempt := p.isStaff()
	if !exempt {
		if exempt, err = s.store.ModeratesForum(ctx, p.User.ID, forumID); err != nil {
			return "", storeError(ctx, err, "forum")
		}
	}
	if exempt {
		return "", nil
	}
	if editing {
		logx.Emit(ctx, logx.Event{Name: logx.ContentBlocked, Code: "review_words", Attrs: logx.Attrs{"words": v.Review, "editing": true}}.Target("forum", forumID, ""))
		return "", newError(http.StatusUnprocessableEntity, "review_words", "the text has words a moderator must look at first, which an edit cannot wait for: "+strings.Join(v.Review, ", "))
	}
	return "敏感词：" + strings.Join(v.Review, "、"), nil
}

type watchedWordsOutput struct {
	Body struct {
		Items []store.WatchedWord `json:"items"`
	}
}

type addWatchedWordsInput struct {
	Body struct {
		Words  string `json:"words" minLength:"1" maxLength:"20000" doc:"Words or phrases, one a line or separated by commas. One already watched gets the new action."`
		Action string `json:"action" enum:"block,review,censor" doc:"block refuses a post or reply with the word. review holds it for a moderator. censor covers the word with asterisks."`
	}
}

type wordIDInput struct {
	ID int64 `path:"id"`
}

type testWordsInput struct {
	Body struct {
		Text string `json:"text" maxLength:"100000"`
	}
}

type testWordsOutput struct {
	Body struct {
		Blocked  []string `json:"block" doc:"Words found that refuse the text."`
		Review   []string `json:"review" doc:"Words found that hold the text for a moderator."`
		Censored []string `json:"censor" doc:"Words found that are covered in the text."`
		Text     string   `json:"text" doc:"The text with censored words covered."`
	}
}

func splitWords(text string) []string {
	var words []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' || r == '，' }) {
		if w = strings.TrimSpace(w); w != "" && len(w) <= 100 {
			words = append(words, w)
		}
	}
	return words
}

func (s *Server) registerWords(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-watched-words",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/watched-words",
		Summary:     "Words watched for in posts and replies (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*watchedWordsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		words, err := s.store.ListWatchedWords(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "watched words")
		}
		out := &watchedWordsOutput{}
		out.Body.Items = words
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "add-watched-words",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/watched-words",
		Summary:     "Watch for words (administrators)",
		Description: "A plain Latin word is matched whole, case aside; anything else is matched wherever it appears. " +
			"Moderators of a forum and staff are not held for review there; blocking and censoring apply to everyone.",
		Tags:          []string{"administration"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *addWatchedWordsInput) (*watchedWordsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		words := splitWords(in.Body.Words)
		if len(words) == 0 {
			return nil, newError(http.StatusUnprocessableEntity, "", "give at least one word of up to 100 characters")
		}
		if len(words) > 1000 {
			return nil, newError(http.StatusUnprocessableEntity, "", "at most 1000 words at a time")
		}
		added, err := s.store.AddWatchedWords(ctx, words, in.Body.Action, currentPrincipal(ctx).User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "watched words")
		}
		s.wordsChanged(ctx)
		s.logAction(ctx, "word.add", target{kind: "word"}, map[string]any{"words": words, "action": in.Body.Action})
		out := &watchedWordsOutput{}
		out.Body.Items = added
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-watched-word",
		Method:        http.MethodDelete,
		Path:          "/api/v1/admin/watched-words/{id}",
		Summary:       "Stop watching for a word (administrators)",
		Tags:          []string{"administration"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *wordIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		w, err := s.store.DeleteWatchedWord(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "watched word")
		}
		s.wordsChanged(ctx)
		s.logAction(ctx, "word.remove", target{"word", w.ID, w.Word}, map[string]any{"action": w.Action})
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "test-watched-words",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/watched-words/test",
		Summary:     "What the watched words would make of a text (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *testWordsInput) (*testWordsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		m, err := s.wordMatcher(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "watched words")
		}
		text := in.Body.Text
		v := m.judge(&text)
		out := &testWordsOutput{}
		out.Body.Blocked, out.Body.Review, out.Body.Censored, out.Body.Text = orEmpty(v.Blocked), orEmpty(v.Review), orEmpty(v.Censored), text
		return out, nil
	})
}
