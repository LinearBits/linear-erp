//go:build integration

package http_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCustomFieldRestoreChecksAllCompaniesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)

	co2 := uuid.NewString()
	if _, err := f.db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Second Branch', 'EGP')`, co2, f.tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = f.db.Exec(bg, `DELETE FROM custom_field_definitions WHERE tenant_id = $1::uuid`, f.tenantID)
		_, _ = f.db.Exec(bg, `DELETE FROM companies WHERE id = $1`, co2)
	})

	// 1. Add and retire a shared field in company 1.
	shared := f.add(t, "Customer", "Tax ID", customfields.Text, map[string]any{"all_companies": true})
	if resp := f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": shared.ID, "retired": true}); resp.Code != http.StatusOK {
		t.Fatalf("retire shared: %d %s", resp.Code, resp.Body.String())
	}

	// 2. Company 2 creates a company-specific field with the same label ("Tax ID").
	origCo := f.companyID
	f.companyID = co2
	f.add(t, "Customer", "Tax ID", customfields.Text, map[string]any{"all_companies": false})
	f.companyID = origCo

	// Restoring the shared field from company 1 must conflict because company 2 has an active "Tax ID".
	if resp := f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": shared.ID, "retired": false}); resp.Code != http.StatusConflict {
		t.Fatalf("restore shared colliding with other company: got %d (%s), want 409", resp.Code, resp.Body.String())
	}

	// 3. Verify another shared retired field cannot be restored when company 2 already sits at MaxFields.
	sharedCap := f.add(t, "Product", "Shared Batch", customfields.Text, map[string]any{"all_companies": true})
	if resp := f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": sharedCap.ID, "retired": true}); resp.Code != http.StatusOK {
		t.Fatalf("retire sharedCap: %d %s", resp.Code, resp.Body.String())
	}
	for i := 0; i < customfields.MaxFields; i++ {
		if _, err := f.db.Exec(ctx, `
			INSERT INTO custom_field_definitions (id, tenant_id, company_id, entity_type, field_key, label, field_type, position)
			VALUES ($1, $2::uuid, $3, 'Product', $4, $5, 'text', $6)`,
			uuid.NewString(), f.tenantID, co2, fmt.Sprintf("f_%d", i), fmt.Sprintf("Co2 Field %d", i), i+10,
		); err != nil {
			t.Fatal(err)
		}
	}
	if resp := f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": sharedCap.ID, "retired": false}); resp.Code != http.StatusConflict {
		t.Fatalf("restore shared exceeding other company's MaxFields: got %d (%s), want 409", resp.Code, resp.Body.String())
	}

	// 4. Restoring a company-1-only field when company 2 has an active field of the same label still succeeds.
	co1Local := f.add(t, "Customer", "LocalCode", customfields.Text, map[string]any{"all_companies": false})
	if resp := f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": co1Local.ID, "retired": true}); resp.Code != http.StatusOK {
		t.Fatalf("retire co1Local: %d %s", resp.Code, resp.Body.String())
	}
	if _, err := f.db.Exec(ctx, `
		INSERT INTO custom_field_definitions (id, tenant_id, company_id, entity_type, field_key, label, field_type, position)
		VALUES ($1, $2::uuid, $3, 'Customer', 'local_code_co2', 'LocalCode', 'text', 99)`,
		uuid.NewString(), f.tenantID, co2,
	); err != nil {
		t.Fatal(err)
	}
	restoreResp := f.call(t, tenant.Scope{UserID: customFieldOwner.UserID, Role: customFieldOwner.Role}, "retireCustomField", map[string]any{"id": co1Local.ID, "retired": false})
	if restoreResp.Code != http.StatusOK {
		t.Fatalf("restore company-scoped field with distinct label per company: got %d (%s)", restoreResp.Code, restoreResp.Body.String())
	}
}
