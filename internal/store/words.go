package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Actions a watched word can call for.
const (
	WordBlock  = "block"  // the text is refused
	WordReview = "review" // the text waits for a moderator
	WordCensor = "censor" // the word is covered in the text
)

type WatchedWord struct {
	ID        int64     `json:"id"`
	Word      string    `json:"word"`
	Action    string    `json:"action" enum:"block,review,censor"`
	CreatedAt time.Time `json:"created_at"`
}

// ListWatchedWords returns every watched word, alphabetically.
func (s *Store) ListWatchedWords(ctx context.Context) ([]WatchedWord, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, word, action, created_at FROM watched_words ORDER BY lower(word)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	words := []WatchedWord{}
	for rows.Next() {
		var w WatchedWord
		if err := rows.Scan(&w.ID, &w.Word, &w.Action, &w.CreatedAt); err != nil {
			return nil, err
		}
		words = append(words, w)
	}
	return words, rows.Err()
}

// AddWatchedWords adds words with the action, or changes the action of
// those already watched, and returns them as they are now.
func (s *Store) AddWatchedWords(ctx context.Context, words []string, action string, by int64) ([]WatchedWord, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	out := make([]WatchedWord, 0, len(words))
	for _, word := range words {
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}
		var w WatchedWord
		if err := tx.QueryRow(ctx,
			`INSERT INTO watched_words (word, action, created_by) VALUES ($1, $2, $3)
			 ON CONFLICT (lower(word)) DO UPDATE SET action = EXCLUDED.action
			 RETURNING id, word, action, created_at`, word, action, by).Scan(&w.ID, &w.Word, &w.Action, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, tx.Commit(ctx)
}

// DeleteWatchedWord removes a word and returns what it was.
func (s *Store) DeleteWatchedWord(ctx context.Context, id int64) (*WatchedWord, error) {
	var w WatchedWord
	err := s.pool.QueryRow(ctx, `DELETE FROM watched_words WHERE id = $1 RETURNING id, word, action, created_at`, id).
		Scan(&w.ID, &w.Word, &w.Action, &w.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &w, nil
}
