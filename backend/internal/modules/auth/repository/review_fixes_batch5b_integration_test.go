//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestFindByOIDCSubject_BypassesRLSUntilTenantKnown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	rlsPool := testutil.OpenIntegrationRLSDBPool(t, ctx)

	tenantA, tenantB := uuid.NewString(), uuid.NewString()
	userID := uuid.NewString()
	issuer := "https://issuer.example/" + uuid.NewString()[:8]
	subject := "sub-" + uuid.NewString()[:8]
	for _, tid := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1::uuid, $1)`, tid); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = $1::uuid`, userID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
	})

	if _, err := admin.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, oidc_issuer, oidc_subject, status, is_active)
		VALUES ($1::uuid, $2::uuid, $3, 'hash', $4, $5, 'active', true)`,
		userID, tenantA, userID+"@example.test", issuer, subject,
	); err != nil {
		t.Fatal(err)
	}

	repo := NewUserRepository(rlsPool)

	// Unscoped pre-tenant OIDC login lookup must bypass RLS and return the user.
	found, err := repo.FindByOIDCSubject(ctx, issuer, subject)
	if err != nil {
		t.Fatalf("FindByOIDCSubject without tenant scope: %v", err)
	}
	if found.ID != userID || found.TenantID != tenantA {
		t.Fatalf("found user = %+v, want ID=%s TenantID=%s", found, userID, tenantA)
	}

	// Matching tenant scope finds the user.
	matchingCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantA})
	foundScoped, err := repo.FindByOIDCSubject(matchingCtx, issuer, subject)
	if err != nil || foundScoped.ID != userID {
		t.Fatalf("FindByOIDCSubject with matching tenant: user=%+v err=%v", foundScoped, err)
	}

	// Foreign tenant scope stays isolated and returns ErrUserNotFound.
	foreignCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantB})
	if _, err := repo.FindByOIDCSubject(foreignCtx, issuer, subject); !errors.Is(err, types.ErrUserNotFound) {
		t.Fatalf("FindByOIDCSubject in foreign tenant: err=%v, want ErrUserNotFound", err)
	}
}
