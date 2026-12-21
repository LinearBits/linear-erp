package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ExecBatch runs the batch's statements in order on tx, in one round trip, and
// returns the first error. Statements that lock take their locks one after
// another, as separate calls would.
func ExecBatch(ctx context.Context, tx pgx.Tx, batch *pgx.Batch) error {
	if batch.Len() == 0 {
		return nil
	}
	results := tx.SendBatch(ctx, batch)
	for range batch.Len() {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return err
		}
	}
	return results.Close()
}
