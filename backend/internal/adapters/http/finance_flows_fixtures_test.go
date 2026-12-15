//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// openAppSessionFlowDB is openFlowIntegrationDB with the session defaults the
// app's pool sets (db.ApplyDefaultRuntimeParams), above all a UTC session
// time zone: finance stores a calendar day written as "2006-01-02" as that
// day's UTC midnight and compares it as a day. A bare pool takes the server's
// zone, so on a server west of UTC a document dated today is stored hours
// ahead of its midnight and, early in the UTC day, is still in the future for
// open items and aging.
func openAppSessionFlowDB(t *testing.T) (*pgxpool.Pool, context.Context, context.CancelFunc) {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(testutil.RequireIntegrationDB(t))
	if err != nil {
		t.Fatalf("parse integration database URL: %v", err)
	}
	dbpkg.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		cancel()
		t.Fatalf("connect integration database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx, cancel
}
