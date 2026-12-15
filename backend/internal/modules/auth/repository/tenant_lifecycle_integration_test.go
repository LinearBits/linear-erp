//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Sign-in and refresh refuse an archived workspace as they refuse a
// deactivated one.
func TestGetTenantLifecycleTreatsArchivedAsSuspended(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'lifecycle test')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID) })

	repo := NewUserRepository(testutil.OpenIntegrationRLSDBPool(t, ctx))
	state := func() string {
		t.Helper()
		s, err := repo.GetTenantLifecycle(ctx, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := state(); got != "active" {
		t.Fatalf("live tenant = %q, want active", got)
	}
	if _, err := admin.Exec(ctx, `UPDATE tenants SET archived = true, archived_at = now() WHERE id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "suspended" {
		t.Fatalf("archived tenant = %q, want suspended", got)
	}
}
