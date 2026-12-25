package erpschema_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestUnifiedSuiteLayoutReconcilesCleanly verifies that a greenfield database
// places every ERP table in the unified `erp` schema.
func TestUnifiedSuiteLayoutReconcilesCleanly(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite layout test in short mode")
	}
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	dsn, name := throwawayDatabase(t, ctx, "lb_erp_layout_test")
	pool := openDatabase(t, ctx, dsn, name)
	if strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_EMAIL")) == "" {
		t.Setenv("PLATFORM_ADMIN_EMAIL", "owner@linearbits.com")
	}
	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatalf("fresh install failed: %v", err)
	}

	for _, table := range []string{"tenants", "workspace_members", "user_roles", "companies", "products", "sales", "invoices", "customers", "employees", "ml_predictions"} {
		var schema string
		if err := pool.QueryRow(ctx, `SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = $1 AND n.nspname = 'erp'`, table).Scan(&schema); err != nil {
			t.Fatalf("table %s in erp schema: %v", table, err)
		}
		if schema != "erp" {
			t.Fatalf("table %s schema = %s, want erp", table, schema)
		}
	}
}
