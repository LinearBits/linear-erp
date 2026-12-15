//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestLoadPredictionsSkipsPredictionsOfAnEarlierProduct(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString()}}
	model, oldProduct, newProduct := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants(id,name) VALUES ($1,'Outlook Tenant')`, scope.TenantID)
	exec(`INSERT INTO companies(id,tenant_id,name,currency) VALUES ($1,$2,'Outlook Company','USD')`, scope.CompanyID, scope.TenantID)
	exec(`INSERT INTO products(id, tenant_id, company_id, name)
		VALUES ($1, $3, $4, 'Old product'), ($2, $3, $4, 'New product')`,
		oldProduct, newProduct, scope.TenantID, scope.CompanyID)
	// Trained on the old product, then pointed at the new one.
	exec(`INSERT INTO forecast_models(id,tenant_id,company_id,name,status,product_id) VALUES ($1,$2,$3,'Outlook Model','trained',$4)`,
		model, scope.TenantID, scope.CompanyID, newProduct)
	insert := func(product, start, end string, value float64) {
		exec(`INSERT INTO forecast_predictions(id,tenant_id,company_id,model_id,product_id,period_start,period_end,predicted_value)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			uuid.NewString(), scope.TenantID, scope.CompanyID, model, product, start, end, value)
	}
	insert(oldProduct, "2026-10-01", "2026-10-31", 900)
	insert(newProduct, "2026-11-01", "2026-11-30", 40)

	got, err := loadPredictions(ctx, tx, scope, model)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].value != 40 {
		t.Fatalf("predictions = %+v; want only the new product's 40", got)
	}
}
