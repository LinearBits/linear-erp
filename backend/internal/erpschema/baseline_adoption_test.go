package erpschema_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/suiteschema"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestUnifiedSuiteLayoutReconcilesCleanly verifies that a greenfield database
// starts in canonical suite schemas and reconciles cleanly across both "all"
// and "none" layouts.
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

	for _, tc := range []struct {
		layout     string
		wantSchema string
	}{
		{layout: "all", wantSchema: "kernel"},
		{layout: "none", wantSchema: "public"},
		{layout: "all", wantSchema: "kernel"},
	} {
		t.Setenv(suiteschema.EnvSuiteSchemas, tc.layout)
		t.Setenv(suiteschema.EnvDecoupleFKs, "0")
		if _, err := suiteschema.Apply(ctx, pool, pluginkit.All(), nil); err != nil {
			t.Fatalf("reconcile %s: %v", tc.layout, err)
		}
		var schema string
		if err := pool.QueryRow(ctx, `SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = 'tenants'`).Scan(&schema); err != nil {
			t.Fatal(err)
		}
		if schema != tc.wantSchema {
			t.Fatalf("layout %s placed tenants in %s, want %s", tc.layout, schema, tc.wantSchema)
		}
	}
}
