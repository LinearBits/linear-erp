//go:build integration

package app

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBootstrapTellsOnlyAShopsAdministratorAboutALateBackup(t *testing.T) {
	ctx := context.Background()
	owner := testutil.OpenIntegrationRLSBypassPool(t, ctx)
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	reset := func() { _, _ = owner.Exec(ctx, `DELETE FROM backup_runs`) }
	reset()
	t.Cleanup(reset)
	if _, err := owner.Exec(ctx, `INSERT INTO backup_runs (source, started_at, finished_at, ok, location)
		VALUES ('nightly', now(), now() - interval '3 days', true, '/Volumes/USB')`); err != nil {
		t.Fatal(err)
	}
	as := func(role string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: "t", CompanyID: "c", UserID: "u", Role: role})
	}
	shop := newBootstrapHandler(pool, nil, nil, nil).withShopBackups(config.Config{SingleUnit: true, BackupMaxAge: 36 * time.Hour})
	hosted := newBootstrapHandler(pool, nil, nil, nil).withShopBackups(config.Config{BackupMaxAge: 36 * time.Hour})
	late := shop.lateBackup(as("tenant_admin"))
	if late == nil || late["limitHours"] != 36 || late["lastGoodAt"].(*time.Time) == nil || late["location"] != nil {
		t.Fatalf("the shop's administrator is told %v", late)
	}
	if got := shop.lateBackup(as("cashier")); got != nil {
		t.Fatalf("a cashier is told %v", got)
	}
	if got := hosted.lateBackup(as("tenant_admin")); got != nil {
		t.Fatalf("a hosted workspace is told %v", got)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO backup_runs (source, started_at, finished_at, ok) VALUES ('manual', now(), now(), true)`); err != nil {
		t.Fatal(err)
	}
	if got := shop.lateBackup(as("tenant_admin")); got != nil {
		t.Fatalf("after a new backup the administrator is told %v", got)
	}
}
