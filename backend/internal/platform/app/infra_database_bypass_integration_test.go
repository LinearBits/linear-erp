//go:build integration

package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A bypass pool on another database would let the outbox, scheduler and
// platform console act on that copy while reporting success.
func TestBypassPoolMustReachThePrimaryDatabase(t *testing.T) {
	dsn := testutil.RequireIntegrationDB(t)
	ctx := context.Background()
	primary := testutil.OpenIntegrationPool(t, ctx)
	require.NoError(t, checkSameDatabase(ctx, primary, testutil.OpenIntegrationRLSBypassPool(t, ctx)))

	name := fmt.Sprintf("erp_bypass_other_integration_test_%d", time.Now().UnixNano())
	ident := pgx.Identifier{name}.Sanitize()
	_, err := primary.Exec(ctx, "CREATE DATABASE "+ident)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := primary.Exec(context.Background(), "DROP DATABASE "+ident+" WITH (FORCE)")
		require.NoError(t, err)
	})
	cfg, err := testutil.IntegrationPoolConfigForDatabase(dsn, name)
	require.NoError(t, err)
	other, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(other.Close)
	require.Error(t, checkSameDatabase(ctx, primary, other))
}
