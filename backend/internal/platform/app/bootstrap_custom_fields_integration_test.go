//go:build integration

package app

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBootstrapNamesTheCustomFieldsTheCallerSees(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Bootstrap fields", "Bootstrap fields")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM custom_field_definitions WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	for key, row := range map[string]struct {
		entity  string
		company any
		retired bool
	}{
		"area": {"Customer", companyID, false}, "site": {"Project", nil, false}, "old": {"Customer", nil, true},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO custom_field_definitions (id, tenant_id, company_id, entity_type, field_key, label, field_type, retired_at)
			VALUES ($1, $2, $3, $4, $5, $5, 'text', CASE WHEN $6 THEN now() END)`, uuid.NewString(), tenantID, row.company, row.entity, key, row.retired); err != nil {
			t.Fatal(err)
		}
	}
	h := newBootstrapHandler(pool, nil, nil, nil)
	for role, want := range map[string][]string{"tenant_admin": {"area", "site"}, "cashier": {"area"}, "customer": {}} {
		fields, err := h.loadCustomFields(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u", Role: role}))
		if err != nil {
			t.Fatal(err)
		}
		if len(fields) != len(want) {
			t.Errorf("%s gets %+v, want %v", role, fields, want)
			continue
		}
		for i, key := range want {
			if fields[i].Key != key {
				t.Errorf("%s gets %+v, want %v", role, fields, want)
			}
		}
	}
}
