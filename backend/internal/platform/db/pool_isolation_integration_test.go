//go:build integration

package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDefaultIsoLevelAppliesOnlyWhenUnset_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw := testutil.OpenIntegrationPool(t, ctx)
	_, err := raw.Exec(ctx, "SELECT 1")
	require.NoError(t, err)

	pool := db.NewPoolWithCircuitBreaker(raw, resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{Name: "iso-test", MaxFailures: 5, ResetTimeout: time.Second, HalfOpenMaxCalls: 1}))
	pool.DefaultIsoLevel = pgx.RepeatableRead

	level := func(begin func() (pgx.Tx, error)) string {
		tx, err := begin()
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()
		var got string
		require.NoError(t, tx.QueryRow(ctx, "SHOW transaction_isolation").Scan(&got))
		return got
	}

	require.Equal(t, "repeatable read", level(func() (pgx.Tx, error) { return pool.Begin(ctx) }))
	require.Equal(t, "repeatable read", level(func() (pgx.Tx, error) { return pool.BeginTx(ctx, pgx.TxOptions{}) }))
	require.Equal(t, "read committed", level(func() (pgx.Tx, error) {
		return pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	}))
}
