//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The shop settings page saves the company's profile through the Company
// entity: name, address, phone, email and the receipt logo persist.
func TestCompanyProfileUpdatePersists(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Profile test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Corner Shop', 'EGP')`, companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityregistry.Register(entityregistry.EntityDefinition{Name: "Company", TableName: "companies"})
	svc := newCompanyService(provisioningDeps(pool), nil)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "tenant_admin"})
	if _, err := svc.Update(scoped, companyID, map[string]any{
		"name": " Mona's Boutique ", "address": "12 Nile St", "city": "Cairo", "phone": "+20 100 000 0000",
		"email": "hello@mona.example", "logo_url": "https://files.example/logo.png", "currency": "egp",
	}); err != nil {
		t.Fatalf("update company: %v", err)
	}
	var name, address, phone, logo, currency string
	if err := pool.QueryRow(ctx, `SELECT name, address, phone, COALESCE(logo_url,''), currency FROM companies WHERE id = $1`, companyID).
		Scan(&name, &address, &phone, &logo, &currency); err != nil {
		t.Fatalf("read company: %v", err)
	}
	if name != "Mona's Boutique" || address != "12 Nile St" || phone != "+20 100 000 0000" || logo != "https://files.example/logo.png" || currency != "EGP" {
		t.Fatalf("company = %q %q %q %q %q", name, address, phone, logo, currency)
	}
	if _, err := svc.Update(scoped, companyID, map[string]any{"name": "  "}); err == nil {
		t.Fatal("a blank name must be refused")
	}
}
