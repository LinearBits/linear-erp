//go:build integration

package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRetentionDropsExpiredIdempotencyKeys(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	expired, live := uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO http_idempotency_keys (key, value, expires_at)
		VALUES ($1, '{}', now() - interval '1 minute'), ($2, '{}', now() + interval '1 hour')`, expired, live); err != nil {
		t.Fatal(err)
	}
	if err := purgeExpiredIdempotencyKeys(ctx, db); err != nil {
		t.Fatal(err)
	}
	var left []string
	if err := db.QueryRow(ctx, `SELECT array_agg(key) FROM http_idempotency_keys WHERE key = ANY($1)`, []string{expired, live}).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != live {
		t.Fatalf("left %v", left)
	}
}
