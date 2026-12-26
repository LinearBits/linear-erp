package onlinepay

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

const purgeEventsBatch = 1000

// PurgeEvents removes processed online_payment_events rows older than keep
// across all tenants in bounded batches. Callers must pass a bypass context
// (matching mailallowance.Purge and companytext.PurgeDays). keep must exceed
// the provider's maximum webhook retry window (e.g. 90 days for Stripe's
// 3-day retry window).
func PurgeEvents(ctx context.Context, pool db.Pool, now time.Time, keep time.Duration) error {
	if pool == nil || keep <= 0 {
		return nil
	}
	cutoff := now.Add(-keep)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		tag, err := pool.Exec(ctx, `
			DELETE FROM online_payment_events
			 WHERE id IN (
			     SELECT id FROM online_payment_events
			      WHERE created_at < $1
			      LIMIT $2
			 )`, cutoff, purgeEventsBatch)
		if err != nil {
			return fmt.Errorf("onlinepay: purge old payment events: %w", err)
		}
		if tag.RowsAffected() < purgeEventsBatch {
			return nil
		}
	}
}
