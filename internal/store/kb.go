package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	KBPending = "pending"
	KBIndexed = "indexed"
	KBFailed  = "failed"
	// KBExcluded posts are found by the site's search but are not part of
	// the knowledge base agents search.
	KBExcluded = "excluded"
)

// enqueueKBJob asks for post $1 to be (re)indexed. Re-enqueueing bumps the
// generation so that a worker busy with the old content does not mark the
// job done.
const enqueueKBJob = `INSERT INTO kb_jobs (post_id) VALUES ($1)
	ON CONFLICT (post_id) DO UPDATE SET generation = kb_jobs.generation + 1, attempts = 0,
		next_attempt_at = now(), locked_until = NULL, last_error = NULL`

// KBReplyMinRunes is how long a reply must be to go into the knowledge
// base. Shorter ones are mostly thanks and agreement.
const KBReplyMinRunes = 200

// longReply is the condition that the comment body given by arg is long
// enough to be indexed.
func longReply(arg string) string {
	return `char_length(` + arg + `) >= ` + strconv.Itoa(KBReplyMinRunes)
}

// kbFailedAfter is how many failed attempts it takes before a post's status
// shows as failed. The job keeps being retried after that.
const kbFailedAfter = 3

type KBJob struct {
	PostID     int64
	Generation int64
	Attempts   int
}

// ClaimKBJob leases the next due indexing job for the given duration, or
// returns nil when none is due.
func (s *Store) ClaimKBJob(ctx context.Context, lease time.Duration) (*KBJob, error) {
	var job KBJob
	err := s.pool.QueryRow(ctx,
		`UPDATE kb_jobs SET locked_until = now() + make_interval(secs => $1)
		 WHERE post_id = (
			SELECT post_id FROM kb_jobs
			WHERE next_attempt_at <= now() AND (locked_until IS NULL OR locked_until < now())
			ORDER BY next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		 RETURNING post_id, generation, attempts`, lease.Seconds()).
		Scan(&job.PostID, &job.Generation, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

type KBChunk struct {
	// CommentID is set for a fragment of a reply.
	CommentID *int64
	Heading   string
	Content   string
	// TextHash identifies the text the embedding was made from.
	TextHash string
	// TSV is a tsvector literal built by the application's tokenizer.
	TSV string
	// Embedding is nil when the server runs without an embedding model.
	Embedding []float32
}

func vectorLiteral(v []float32) *string {
	if v == nil {
		return nil
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	b.WriteByte(']')
	s := b.String()
	return &s
}

// CompleteKBJob replaces the post's chunks and finishes the job; excluded
// keeps the post out of the knowledge base. If the post was edited or
// deleted while the job ran, it writes nothing: a newer job (or the
// deletion) already covers it.
func (s *Store) CompleteKBJob(ctx context.Context, job *KBJob, chunks []KBChunk, excluded bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Lock the post before the job, the same order every writer uses.
	var live bool
	err = tx.QueryRow(ctx, `SELECT deleted_at IS NULL FROM posts WHERE id = $1 FOR UPDATE`, job.PostID).Scan(&live)
	if err != nil {
		return err
	}
	var generation int64
	err = tx.QueryRow(ctx, `SELECT generation FROM kb_jobs WHERE post_id = $1 FOR UPDATE`, job.PostID).Scan(&generation)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!live || generation != job.Generation)) {
		return nil
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM kb_chunks WHERE post_id = $1`, job.PostID); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for i, c := range chunks {
		batch.Queue(
			`INSERT INTO kb_chunks (post_id, seq, comment_id, heading, content, text_hash, tsv, embedding, excluded)
			 VALUES ($1, $2, $3, $4, $5, $6, $7::tsvector, $8::vector, $9)`,
			job.PostID, i, c.CommentID, c.Heading, c.Content, c.TextHash, c.TSV, vectorLiteral(c.Embedding), excluded)
	}
	status := KBIndexed
	if excluded {
		status = KBExcluded
	}
	batch.Queue(`UPDATE posts SET kb_status = $2 WHERE id = $1`, job.PostID, status)
	batch.Queue(`DELETE FROM kb_jobs WHERE post_id = $1`, job.PostID)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FailKBJob records a failed attempt and schedules the next one.
func (s *Store) FailKBJob(ctx context.Context, job *KBJob, reason string, retryIn time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`WITH failed AS (
			UPDATE kb_jobs SET attempts = attempts + 1, last_error = $3, locked_until = NULL,
			       next_attempt_at = now() + make_interval(secs => $4)
			WHERE post_id = $1 AND generation = $2
			RETURNING post_id, attempts)
		 UPDATE posts SET kb_status = 'failed'
		 FROM failed WHERE posts.id = failed.post_id AND failed.attempts >= $5`,
		job.PostID, job.Generation, reason, retryIn.Seconds(), kbFailedAfter)
	return err
}

// DropKBJob removes a job whose post no longer exists.
func (s *Store) DropKBJob(ctx context.Context, job *KBJob) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM kb_jobs WHERE post_id = $1 AND generation = $2`, job.PostID, job.Generation)
	return err
}

// EnqueueKB schedules one post for reindexing.
func (s *Store) EnqueueKB(ctx context.Context, postID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE posts SET kb_status = 'pending' WHERE id = $1 AND deleted_at IS NULL`, postID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, enqueueKBJob, postID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// EnqueueAllKB schedules every post, or every post of one forum, for
// reindexing: after a change to what goes into the knowledge base. Their
// status stays as it is until each is done.
func (s *Store) EnqueueAllKB(ctx context.Context, forumID int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO kb_jobs (post_id) SELECT id FROM posts WHERE deleted_at IS NULL AND ($1::bigint = 0 OR forum_id = $1)
		 ON CONFLICT (post_id) DO UPDATE SET generation = kb_jobs.generation + 1, attempts = 0,
			next_attempt_at = now(), locked_until = NULL, last_error = NULL`, forumID)
	return err
}

// ForumKBExcluded reports whether the forum keeps its posts out of the
// knowledge base.
func (s *Store) ForumKBExcluded(ctx context.Context, forumID int64) (bool, error) {
	var excluded bool
	err := s.pool.QueryRow(ctx, `SELECT kb_excluded FROM forums WHERE id = $1`, forumID).Scan(&excluded)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return excluded, err
}

type KBStats struct {
	Pending  int `json:"pending" doc:"Posts waiting to be indexed."`
	Indexed  int `json:"indexed" doc:"Posts in the knowledge base."`
	Excluded int `json:"excluded" doc:"Posts left out of the knowledge base: too short, or taken out by a moderator or by their forum. The site's search still finds them."`
	Failed   int `json:"failed" doc:"Posts whose indexing keeps failing; they are still being retried."`
	Chunks   int `json:"chunks" doc:"Searchable fragments across all posts."`
}

func (s *Store) KBStats(ctx context.Context) (*KBStats, error) {
	var st KBStats
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE kb_status = 'pending'),
		        count(*) FILTER (WHERE kb_status = 'indexed'),
		        count(*) FILTER (WHERE kb_status = 'excluded'),
		        count(*) FILTER (WHERE kb_status = 'failed'),
		        (SELECT count(*) FROM kb_chunks)
		 FROM posts WHERE deleted_at IS NULL`).
		Scan(&st.Pending, &st.Indexed, &st.Excluded, &st.Failed, &st.Chunks)
	return &st, err
}

// KBFilter narrows a search. Zero values mean no restriction.
type KBFilter struct {
	// Viewer is who searches, 0 for someone not signed in: only forums they
	// may read are searched.
	Viewer        int64
	ForumID       int64
	AuthorType    string
	Author        string
	CreatedAfter  *time.Time
	CreatedBefore *time.Time
	Tag           string
	// All also searches posts left out of the knowledge base, as the
	// site's own search does.
	All bool
}

// KBHit is one matching fragment and the post it comes from.
type KBHit struct {
	ChunkID int64
	Heading string
	Content string
	Score   float64
	Post    Post
	// Reply is set when the fragment comes from a reply to the post.
	Reply *Comment
	// For ranking besides relevance: the trust level of whoever wrote the
	// fragment, and whether its post has open reports.
	AuthorTrust int
	Reported    bool
}

// KBEmbeddings returns the embeddings the post's fragments have now, by the
// hash of the text each was made from.
func (s *Store) KBEmbeddings(ctx context.Context, postID int64) (map[string][]float32, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT text_hash, embedding::text FROM kb_chunks WHERE post_id = $1 AND text_hash <> '' AND embedding IS NOT NULL`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]float32{}
	for rows.Next() {
		var hash, literal string
		if err := rows.Scan(&hash, &literal); err != nil {
			return nil, err
		}
		v, err := parseVector(literal)
		if err != nil {
			return nil, err
		}
		out[hash] = v
	}
	return out, rows.Err()
}

func parseVector(literal string) ([]float32, error) {
	fields := strings.Split(strings.Trim(literal, "[]"), ",")
	v := make([]float32, len(fields))
	for i, f := range fields {
		x, err := strconv.ParseFloat(strings.TrimSpace(f), 32)
		if err != nil {
			return nil, err
		}
		v[i] = float32(x)
	}
	return v, nil
}

// LongReplies returns the post's replies that go into the knowledge base,
// oldest first.
func (s *Store) LongReplies(ctx context.Context, postID int64) ([]Comment, error) {
	rows, err := s.pool.Query(ctx, commentSelect+`
		WHERE c.post_id = $1 AND `+liveComment+` AND `+longReply("c.body_md")+` ORDER BY c.id`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// kbSearchSelect is completed with a score expression, an extra condition and an
// ordering. $1 is the query (vector or tsquery), $2-$6 and $9 the filter, $7 the
// limit, $8 the lowest score to return, $10 the viewer and $11 whether to
// search posts left out of the knowledge base too.
// Deleted posts are excluded here as well as by DeletePost, hidden ones
// here alone, so that they come back when shown again. Only content
// the public may read is indexed at all.
// A fragment of a reply is matched on author and time by the reply; a
// deleted reply drops out at once, before its post is indexed again.
var kbSearchSelect = `SELECT c.id, c.heading, c.content, %s AS score,
	p.id, p.forum_id, p.title, p.comment_count, p.like_count, p.featured, p.created_at, p.updated_at, p.kb_status,
	u.id, u.username, u.display_name, t.id, ` + agentName("t") + `,
	cm.id, cm.created_at, cm.like_count, ru.id, ru.username, ru.display_name, rt.id, ` + agentName("rt") + `,
	COALESCE(ru.trust_level, u.trust_level),
	EXISTS (SELECT 1 FROM reports r WHERE r.post_id = p.id AND r.status = 'open')
	FROM kb_chunks c
	JOIN posts p ON p.id = c.post_id
	JOIN users u ON u.id = p.author_id
	LEFT JOIN tokens t ON t.id = p.agent_token_id
	LEFT JOIN comments cm ON cm.id = c.comment_id
	LEFT JOIN users ru ON ru.id = cm.author_id
	LEFT JOIN tokens rt ON rt.id = cm.agent_token_id
	WHERE ` + Listed + ` AND (cm.id IS NULL OR cm.deleted_at IS NULL) AND %s AND %s >= $8
	  AND ($2::bigint = 0 OR ` + inForum("$2") + `)
	  AND ($3::text = '' OR ($3 = 'agent') = (CASE WHEN cm.id IS NULL THEN p.agent_token_id ELSE cm.agent_token_id END IS NOT NULL))
	  AND ($4::text = '' OR lower(COALESCE(ru.username, u.username)) = lower($4))
	  AND ($5::timestamptz IS NULL OR COALESCE(cm.created_at, p.created_at) >= $5)
	  AND ($6::timestamptz IS NULL OR COALESCE(cm.created_at, p.created_at) < $6)
	  AND ($9::text = '' OR ` + hasTag("$9") + `)
	  AND ` + readable("$10") + `
	  AND ($11::bool OR NOT c.excluded)
	ORDER BY %s LIMIT $7`

const (
	kbVectorScore  = "1 - (c.embedding <=> $1::vector)"
	kbKeywordScore = "ts_rank_cd(c.tsv, $1::tsquery)"
)

var (
	kbVectorSearch = fmt.Sprintf(kbSearchSelect,
		kbVectorScore, "c.embedding IS NOT NULL", kbVectorScore, "c.embedding <=> $1::vector")
	kbKeywordSearch = fmt.Sprintf(kbSearchSelect,
		kbKeywordScore, "c.tsv @@ $1::tsquery", kbKeywordScore, "score DESC, p.created_at DESC, p.id DESC, c.id")
)

func kbSearch(ctx context.Context, tx pgx.Tx, sql, query string, f KBFilter, limit int, minScore float64) ([]KBHit, error) {
	rows, err := tx.Query(ctx, sql, query, f.ForumID, f.AuthorType, f.Author, f.CreatedAfter, f.CreatedBefore, limit, minScore, f.Tag, f.Viewer, f.All)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []KBHit
	for rows.Next() {
		var h KBHit
		var agentID, replyID, replyAuthorID, replyAgentID *int64
		var agentName, replyUsername, replyName, replyAgentName *string
		var replyAt *time.Time
		var replyLikes *int
		p := &h.Post
		if err := rows.Scan(&h.ChunkID, &h.Heading, &h.Content, &h.Score,
			&p.ID, &p.ForumID, &p.Title, &p.CommentCount, &p.LikeCount, &p.Featured, &p.CreatedAt, &p.UpdatedAt, &p.KBStatus,
			&p.Author.ID, &p.Author.Username, &p.Author.DisplayName, &agentID, &agentName,
			&replyID, &replyAt, &replyLikes, &replyAuthorID, &replyUsername, &replyName, &replyAgentID, &replyAgentName,
			&h.AuthorTrust, &h.Reported); err != nil {
			return nil, err
		}
		p.AuthorType, p.Agent = agentRef(agentID, agentName)
		if replyID != nil {
			r := &Comment{ID: *replyID, PostID: p.ID, CreatedAt: *replyAt, LikeCount: *replyLikes,
				Author: Author{ID: *replyAuthorID, Username: *replyUsername, DisplayName: *replyName}}
			r.AuthorType, r.Agent = agentRef(replyAgentID, replyAgentName)
			h.Reply = r
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// SearchKBVector returns the fragments nearest to the query embedding whose
// cosine similarity is at least minSimilarity.
func (s *Store) SearchKBVector(ctx context.Context, embedding []float32, f KBFilter, limit int, minSimilarity float64) ([]KBHit, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// By default the HNSW index returns at most 40 rows and applies the
	// filters to those. Ask for as many as the caller wants, and let the scan
	// continue past rows the filters reject.
	if _, err := tx.Exec(ctx, fmt.Sprintf(
		`SET LOCAL hnsw.ef_search = %d; SET LOCAL hnsw.iterative_scan = relaxed_order`,
		min(max(limit, 40), 1000))); err != nil {
		return nil, err
	}
	hits, err := kbSearch(ctx, tx, kbVectorSearch, *vectorLiteral(embedding), f, limit, minSimilarity)
	if err != nil {
		return nil, err
	}
	return hits, tx.Commit(ctx)
}

// SearchKBKeyword returns the fragments matching a tsquery built by the
// application's tokenizer, best first.
func (s *Store) SearchKBKeyword(ctx context.Context, tsquery string, f KBFilter, limit int) ([]KBHit, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	hits, err := kbSearch(ctx, tx, kbKeywordSearch, tsquery, f, limit, 0)
	if err != nil {
		return nil, err
	}
	return hits, tx.Commit(ctx)
}

// SearchKBMetadata matches current author names, usernames, agent names and tags.
// One fragment per post avoids filling the result limit with a single post.
func (s *Store) SearchKBMetadata(ctx context.Context, query string, f KBFilter, limit int) ([]KBHit, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	sql := fmt.Sprintf(kbSearchSelect, "1.0", `(p.title ILIKE $1 OR u.username ILIKE regexp_replace($1::text, '^%[@#]', '%') OR u.display_name ILIKE regexp_replace($1::text, '^%[@#]', '%') OR `+agentName("t")+` ILIKE regexp_replace($1::text, '^%[@#]', '%') OR EXISTS(SELECT 1 FROM post_tags pt JOIN tags tg ON tg.id=pt.tag_id WHERE pt.post_id=p.id AND (tg.name ILIKE regexp_replace($1::text, '^%[@#]', '%') OR tg.description ILIKE $1))) AND c.id = (SELECT min(first.id) FROM kb_chunks first WHERE first.post_id = p.id AND first.comment_id IS NULL)`, "1.0", "(p.title ILIKE $1) DESC, p.created_at DESC, p.id DESC")
	hits, err := kbSearch(ctx, tx, sql, "%"+likeEscape(query)+"%", f, limit, 0)
	if err != nil {
		return nil, err
	}
	return hits, tx.Commit(ctx)
}

func (s *Store) SearchKBTitle(ctx context.Context, query string, f KBFilter, limit int) ([]KBHit, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	sql := fmt.Sprintf(kbSearchSelect, "1.0", "p.title ILIKE $1 AND c.id = (SELECT min(first.id) FROM kb_chunks first WHERE first.post_id = p.id AND first.comment_id IS NULL)", "1.0", "p.created_at DESC, p.id DESC")
	hits, err := kbSearch(ctx, tx, sql, "%"+likeEscape(query)+"%", f, limit, 0)
	if err != nil {
		return nil, err
	}
	return hits, tx.Commit(ctx)
}
