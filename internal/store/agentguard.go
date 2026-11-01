package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// AgentWrites is how much agents wrote in the last day: one agent, all of
// its owner's, and all agents in one forum. Deleted posts and replies
// count, so that deleting does not make room.
type AgentWrites struct {
	Posts, Replies           int // by the agent
	OwnerPosts, OwnerReplies int // by any agent of its owner
	ForumPosts               int // by any agent in the forum
}

func (s *Store) AgentWritesToday(ctx context.Context, tokenID, ownerID, forumID int64) (*AgentWrites, error) {
	var w AgentWrites
	err := s.pool.QueryRow(ctx, `SELECT
	   (SELECT count(*) FROM posts WHERE agent_token_id = $1 AND created_at > now() - interval '1 day'),
	   (SELECT count(*) FROM comments WHERE agent_token_id = $1 AND created_at > now() - interval '1 day'),
	   (SELECT count(*) FROM posts WHERE author_id = $2 AND agent_token_id IS NOT NULL AND created_at > now() - interval '1 day'),
	   (SELECT count(*) FROM comments WHERE author_id = $2 AND agent_token_id IS NOT NULL AND created_at > now() - interval '1 day'),
	   (SELECT count(*) FROM posts WHERE forum_id = $3 AND agent_token_id IS NOT NULL AND created_at > now() - interval '1 day')`,
		tokenID, ownerID, forumID).Scan(&w.Posts, &w.Replies, &w.OwnerPosts, &w.OwnerReplies, &w.ForumPosts)
	return &w, err
}

// LastReplyAgent is the agent token that wrote the post's latest reply, or
// nil when a person wrote it or there is none.
func (s *Store) LastReplyAgent(ctx context.Context, postID int64) (*int64, error) {
	var token *int64
	err := s.pool.QueryRow(ctx, `SELECT agent_token_id FROM comments WHERE post_id = $1 AND deleted_at IS NULL ORDER BY id DESC LIMIT 1`, postID).Scan(&token)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return token, err
}

// RecentPost is a post written lately, as compared with a new one.
type RecentPost struct {
	ID    int64
	Title string
	Body  string
}

// RecentForumPosts are the forum's posts since then, the latest first.
func (s *Store) RecentForumPosts(ctx context.Context, forumID int64, since time.Time, limit int) ([]RecentPost, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, title, body_md FROM posts
	 WHERE forum_id = $1 AND deleted_at IS NULL AND created_at >= $2 ORDER BY id DESC LIMIT $3`, forumID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecentPost
	for rows.Next() {
		var p RecentPost
		if err := rows.Scan(&p.ID, &p.Title, &p.Body); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// NearestForumPost is the forum's post since then whose knowledge-base
// fragment is nearest to the embedding, with its cosine similarity. Posts
// already compared as other periods of a report are excluded.
func (s *Store) NearestForumPost(ctx context.Context, forumID int64, since time.Time, embedding []float32, excluded []int64) (*RecentPost, float64, error) {
	var p RecentPost
	var score float64
	err := s.pool.QueryRow(ctx, `SELECT p.id, p.title, p.body_md, 1 - (c.embedding <=> $3::vector) FROM kb_chunks c JOIN posts p ON p.id = c.post_id
	 WHERE p.forum_id = $1 AND p.deleted_at IS NULL AND p.created_at >= $2 AND c.embedding IS NOT NULL
	 AND p.id <> ALL(COALESCE($4::bigint[], '{}'))
	 ORDER BY c.embedding <=> $3::vector LIMIT 1`, forumID, since, *vectorLiteral(embedding), excluded).Scan(&p.ID, &p.Title, &p.Body, &score)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return &p, score, nil
}

// RecentAgentReplies are what the agent replied lately, the latest first.
func (s *Store) RecentAgentReplies(ctx context.Context, tokenID int64, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT body_md FROM comments WHERE agent_token_id = $1 AND deleted_at IS NULL
	 AND created_at > now() - interval '7 days' ORDER BY id DESC LIMIT $2`, tokenID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
