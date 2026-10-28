package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// claimIdempotencyKey records key for the user inside tx. If the key was
// already used it returns the ID of the resource created the first time.
func claimIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, key, kind string) (existing int64, err error) {
	tag, err := tx.Exec(ctx,
		`INSERT INTO idempotency_keys (user_id, key, kind) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		userID, key, kind)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 1 {
		return 0, nil
	}
	var gotKind string
	var resourceID *int64
	if err := tx.QueryRow(ctx,
		`SELECT kind, resource_id FROM idempotency_keys WHERE user_id = $1 AND key = $2`,
		userID, key).Scan(&gotKind, &resourceID); err != nil {
		return 0, err
	}
	if gotKind != kind || resourceID == nil {
		return 0, ErrIdempotencyMismatch
	}
	return *resourceID, nil
}

func fulfilIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, key string, resourceID int64) error {
	_, err := tx.Exec(ctx,
		`UPDATE idempotency_keys SET resource_id = $3 WHERE user_id = $1 AND key = $2`,
		userID, key, resourceID)
	return err
}

// IdempotencyKeyUsed tells whether the user's key already made something.
func (s *Store) IdempotencyKeyUsed(ctx context.Context, userID int64, key string) (bool, error) {
	var used bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM idempotency_keys WHERE user_id = $1 AND key = $2 AND resource_id IS NOT NULL)`,
		userID, key).Scan(&used)
	return used, err
}
