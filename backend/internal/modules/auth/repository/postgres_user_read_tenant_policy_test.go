package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGetTenantMFAEnforcementPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres tenant policy test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := NewUserRepository(pool)

	enforcing, untouched := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = ANY($1::uuid[])`, []string{enforcing, untouched})
	})
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name, mfa_enforcement) VALUES ($1, 'mfa policy tenant', 'admins')`, enforcing); err != nil {
		t.Fatalf("insert enforcing tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'default policy tenant')`, untouched); err != nil {
		t.Fatalf("insert default tenant: %v", err)
	}

	// Sign-in reads the policy before any tenant scope exists.
	for tenantID, want := range map[string]string{
		enforcing:        "admins",
		untouched:        "off",
		uuid.NewString(): "off", // no such tenant
		"":               "off",
	} {
		got, err := repo.GetTenantMFAEnforcement(ctx, tenantID)
		if err != nil || got != want {
			t.Errorf("GetTenantMFAEnforcement(%q) = %q, %v; want %q", tenantID, got, err, want)
		}
	}
}
