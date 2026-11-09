package kb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Service indexes posts in the background and answers searches.
type Service struct {
	store *store.Store
	// embedder is nil when no embedding model is configured; the knowledge
	// base then works on keywords alone.
	embedder Embedder
	// minSimilarity is the cosine similarity below which a fragment is not
	// considered related to the query at all.
	minSimilarity float64
	// minRunes is how long a post must be, with its replies that are kept,
	// to go into the knowledge base; nil or 0 lets every post in.
	minRunes func(context.Context) int
	// logTo makes what the indexer logs go to the site's log.
	logTo func(context.Context) context.Context
	wake  chan struct{}
}

// DefaultMinSimilarity is set high for BGE-M3: short queries and short
// fragments score 0.5 and more against anything ("AI" against "test" scored
// 0.53), so only near paraphrases are let through on meaning alone and the
// rest is left to keywords. Nearest-neighbour search always returns
// something, so without a floor every search would end in unrelated
// fragments.
const DefaultMinSimilarity = 0.8

func New(st *store.Store, embedder Embedder, minSimilarity float64) *Service {
	return &Service{store: st, embedder: embedder, minSimilarity: minSimilarity, wake: make(chan struct{}, 1)}
}

// SetMinRunes sets how the indexer learns how long a post must be to go
// into the knowledge base. It is asked for each post.
func (s *Service) SetMinRunes(f func(context.Context) int) {
	s.minRunes = f
}

// SetLog sets how the indexer's context is made to log into the site's
// log. It is called before Run.
func (s *Service) SetLog(f func(context.Context) context.Context) {
	s.logTo = f
}

// Wake makes the indexer look for work now instead of at its next poll.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

const (
	// pollInterval is how often the indexer looks for jobs it was not woken
	// for: retries, and posts written by other instances.
	pollInterval = 5 * time.Second
	// jobLease is how long a claimed job is hidden from other workers. It
	// must outlast the slowest embedding call.
	jobLease   = 5 * time.Minute
	maxBackoff = 10 * time.Minute
)

// Run indexes posts until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	if s.logTo != nil {
		ctx = s.logTo(ctx)
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		for {
			worked, err := s.indexNext(ctx)
			if err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "knowledge base indexer", "err", err)
			}
			if !worked || err != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
	}
}

// indexNext processes one due job. It reports whether there was one.
func (s *Service) indexNext(ctx context.Context) (bool, error) {
	job, err := s.store.ClaimKBJob(ctx, jobLease)
	if err != nil || job == nil {
		return false, err
	}

	post, err := s.store.GetPost(ctx, job.PostID)
	if errors.Is(err, store.ErrNotFound) {
		return true, s.store.DropKBJob(ctx, job)
	}
	if err != nil {
		return true, err
	}

	excluded, err := s.excluded(ctx, post)
	if err != nil {
		return true, err
	}
	chunks, err := s.buildChunks(ctx, post, !excluded)
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		backoff := min(maxBackoff, 5*time.Second<<min(job.Attempts, 10))
		slog.WarnContext(ctx, "indexing post failed, will retry", "post", post.ID, "attempt", job.Attempts+1, "retry_in", backoff, "err", err)
		return true, s.store.FailKBJob(ctx, job, err.Error(), backoff)
	}
	return true, s.store.CompleteKBJob(ctx, job, chunks, excluded)
}

// excluded reports whether the post is left out of the knowledge base. A
// moderator decides first: kb_excluded keeps a post out, featured lets it
// in. Then its forum may keep it out, and then its length, counting the
// replies that would go in with it.
func (s *Service) excluded(ctx context.Context, post *store.Post) (bool, error) {
	switch {
	case post.KBExcluded:
		return true, nil
	case post.Featured:
		return false, nil
	}
	if out, err := s.store.ForumKBExcluded(ctx, post.ForumID); err != nil || out {
		return out, err
	}
	if s.minRunes == nil {
		return false, nil
	}
	min := s.minRunes(ctx)
	if min <= 0 {
		return false, nil
	}
	n := utf8.RuneCountInString(post.Body)
	if n >= min {
		return false, nil
	}
	replies, err := s.store.LongReplies(ctx, post.ID)
	if err != nil {
		return false, err
	}
	for _, r := range replies {
		if n += utf8.RuneCountInString(r.Body); n >= min {
			return false, nil
		}
	}
	return true, nil
}

// buildChunks cuts the post, and its replies long enough to keep, into
// fragments. Embeddings are made only for text that is new since the post
// was last indexed, and only with embed set; a fragment that did not change
// keeps its own. A post left out of the knowledge base is searched by
// keywords alone.
func (s *Service) buildChunks(ctx context.Context, post *store.Post, embed bool) ([]store.KBChunk, error) {
	replies, err := s.store.LongReplies(ctx, post.ID)
	if err != nil {
		return nil, err
	}
	var chunks []store.KBChunk
	var texts []string
	add := func(commentID *int64, heading string, parts []Chunk) {
		for _, part := range parts {
			h := heading
			if part.Heading != "" {
				h = strings.TrimPrefix(h+" > "+part.Heading, " > ")
			}
			about := post.Title
			if h != "" {
				about += "\n" + h
			}
			// The title and headings are embedded with the fragment so that
			// a fragment still says what it is about when read on its own.
			text := about + "\n\n" + part.Content
			sum := sha256.Sum256([]byte(text))
			chunks = append(chunks, store.KBChunk{
				CommentID: commentID, Heading: h, Content: part.Content,
				TextHash: hex.EncodeToString(sum[:]), TSV: TSVector(about, part.Content),
			})
			texts = append(texts, text)
		}
	}
	add(nil, "", Split(post.Body))
	for _, r := range replies {
		add(&r.ID, "回复（"+r.Author.DisplayName+"）", Split(r.Body))
	}
	if s.embedder == nil || len(texts) == 0 {
		return chunks, nil
	}

	known, err := s.store.KBEmbeddings(ctx, post.ID)
	if err != nil {
		return nil, err
	}
	var missing []int
	for i := range chunks {
		if v, ok := known[chunks[i].TextHash]; ok {
			chunks[i].Embedding = v
		} else {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 || !embed {
		return chunks, nil
	}
	fresh := make([]string, len(missing))
	for j, i := range missing {
		fresh[j] = texts[i]
	}
	vectors, err := s.embedder.Embed(ctx, fresh)
	if err != nil {
		return nil, err
	}
	for j, i := range missing {
		chunks[i].Embedding = vectors[j]
	}
	return chunks, nil
}

const (
	ModeHybrid  = "hybrid"
	ModeKeyword = "keyword"
)

type SearchResult struct {
	// Mode is ModeKeyword when no embedding was available for the query.
	Mode string
	Hits []store.KBHit
}

const (
	// Each retriever contributes this many candidates per requested result.
	candidateFactor = 4
	minCandidates   = 40
	// rrfK is the usual constant of reciprocal rank fusion; it damps the
	// difference between adjacent ranks.
	rrfK = 60
)

// Search finds the fragments most relevant to query. It combines nearest
// embeddings with keyword matches: embeddings catch differently worded
// questions, keywords catch exact command names and error messages.
func (s *Service) Search(ctx context.Context, query string, filter store.KBFilter, limit int) (*SearchResult, error) {
	query = strings.TrimSpace(query)
	candidates := max(limit*candidateFactor, minCandidates)
	result := &SearchResult{Mode: ModeKeyword}
	if query == "" {
		return result, nil
	}
	var lists [][]store.KBHit

	if tsquery := TSQuery(query); tsquery != "" {
		hits, err := s.store.SearchKBKeyword(ctx, tsquery, filter, candidates)
		if err != nil {
			return nil, err
		}
		lists = append(lists, hits)
	}

	if s.embedder != nil && query != "" {
		vectors, err := s.embedder.Embed(ctx, []string{query})
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Keyword results are better than none while the model is down.
			slog.WarnContext(ctx, "query embedding failed, searching by keyword only", "err", err)
		} else {
			hits, err := s.store.SearchKBVector(ctx, vectors[0], filter, candidates, s.minSimilarity)
			if err != nil {
				return nil, err
			}
			lists = append(lists, hits)
			result.Mode = ModeHybrid
		}
	}

	if filter.All {
		titles, err := s.store.SearchKBTitle(ctx, query, filter, limit)
		if err != nil {
			return nil, err
		}
		metadata, err := s.store.SearchKBMetadata(ctx, query, filter, candidates)
		if err != nil {
			return nil, err
		}
		lists = append(lists, metadata)
		result.Hits = siteSearchOrder(titles, fuse(lists, candidates*len(lists)), limit)
	} else {
		result.Hits = fuse(lists, limit)
	}
	return result, nil
}

// fuse merges ranked lists by reciprocal rank fusion: a fragment scores
// 1/(rrfK+rank) in each list it appears in. Ranks are comparable across
// retrievers where their raw scores are not. The sum is then weighed by
// what readers and moderators made of the fragment.
func fuse(lists [][]store.KBHit, limit int) []store.KBHit {
	byChunk := map[int64]*store.KBHit{}
	var order []int64
	for _, list := range lists {
		for rank, hit := range list {
			merged, seen := byChunk[hit.ChunkID]
			if !seen {
				hit.Score = 0
				merged = &hit
				byChunk[hit.ChunkID] = merged
				order = append(order, hit.ChunkID)
			}
			merged.Score += 1 / float64(rrfK+rank+1)
		}
	}
	hits := make([]store.KBHit, len(order))
	for i, id := range order {
		hits[i] = *byChunk[id]
		hits[i].Score *= quality(&hits[i])
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// quality is what a fragment's score is multiplied by, 1 for one nobody
// has reacted to. It moves a fragment a few places, as between ranks 1 and
// 10 of one list; relevance still decides: a fragment found by both
// keywords and meaning stays ahead of a liked one found by one of them.
func quality(h *store.KBHit) float64 {
	likes := h.Post.LikeCount
	if h.Reply != nil {
		likes = h.Reply.LikeCount
	}
	q := 1 + 0.15*math.Log1p(float64(likes)) + 0.05*math.Log1p(float64(h.Post.CommentCount)) + 0.05*float64(h.AuthorTrust)
	if h.Post.Featured {
		q += 0.5
	}
	if h.Reported {
		q *= 0.6
	}
	return q
}

// Embed is the text's embedding, or nil when no embedding model is set up.
func (s *Service) Embed(ctx context.Context, text string) ([]float32, error) {
	if s.embedder == nil {
		return nil, nil
	}
	vectors, err := s.embedder.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

// Site search lists posts rather than fragments: title matches by publication
// time, then each remaining post's best fragment by relevance and publication time.
func siteSearchOrder(titles, content []store.KBHit, limit int) []store.KBHit {
	sort.SliceStable(titles, func(i, j int) bool {
		if !titles[i].Post.CreatedAt.Equal(titles[j].Post.CreatedAt) {
			return titles[i].Post.CreatedAt.After(titles[j].Post.CreatedAt)
		}
		return titles[i].Post.ID > titles[j].Post.ID
	})
	sort.SliceStable(content, func(i, j int) bool {
		if content[i].Score != content[j].Score {
			return content[i].Score > content[j].Score
		}
		if !content[i].Post.CreatedAt.Equal(content[j].Post.CreatedAt) {
			return content[i].Post.CreatedAt.After(content[j].Post.CreatedAt)
		}
		return content[i].Post.ID > content[j].Post.ID
	})
	hits := make([]store.KBHit, 0, limit)
	seen := map[int64]bool{}
	for _, list := range [][]store.KBHit{titles, content} {
		for _, hit := range list {
			if len(hits) >= limit {
				return hits
			}
			if !seen[hit.Post.ID] {
				hits = append(hits, hit)
				seen[hit.Post.ID] = true
			}
		}
	}
	return hits
}
