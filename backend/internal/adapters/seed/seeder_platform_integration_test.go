//go:build integration

package seed

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSeeder_PlatformOnlyBootstrap(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("SEED_DEMO_USER_PASSWORD", "LocalTestPassword123!")
	t.Setenv("SEED_DEV_USER_PASSWORD", "LocalTestPassword123!")
	t.Setenv("SEED_DATA_DIR", "")
	t.Setenv("SEED_PRIVATE_DATA_DIR", "")
	ctx := context.Background()
	db := testutil.OpenIntegrationPool(t, ctx)

	s := NewSeeder(db, "development")
	if err := s.Run(ctx); err != nil {
		t.Fatalf("seed run failed: %v", err)
	}

	var moduleCount int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM modules").Scan(&moduleCount); err != nil {
		t.Fatalf("query modules: %v", err)
	}
	if moduleCount == 0 {
		t.Error("expected at least one module after development seed")
	}
}
