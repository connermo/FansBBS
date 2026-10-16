package kb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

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
	wake          chan struct{}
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

	chunks, err := s.buildChunks(ctx, post)
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		backoff := min(maxBackoff, 5*time.Second<<min(job.Attempts, 10))
		slog.WarnContext(ctx, "indexing post failed, will retry", "post", post.ID, "attempt", job.Attempts+1, "retry_in", backoff, "err", err)
		return true, s.store.FailKBJob(ctx, job, err.Error(), backoff)
	}
	return true, s.store.CompleteKBJob(ctx, job, chunks)
}

// buildChunks cuts the post, and its replies long enough to keep, into
// fragments. Embeddings are made only for text that is new since the post
// was last indexed; a fragment that did not change keeps its own.
func (s *Service) buildChunks(ctx context.Context, post *store.Post) ([]store.KBChunk, error) {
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
	if len(missing) == 0 {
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

	result.Hits = fuse(lists, limit)
	return result, nil
}

// fuse merges ranked lists by reciprocal rank fusion: a fragment scores
// 1/(rrfK+rank) in each list it appears in. Ranks are comparable across
// retrievers where their raw scores are not.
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
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}
