package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBindSaleSession(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CashierSession", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-9", "cashier_name": "Dana", "status": "open",
	})
	repo.Seed("CashierSession", map[string]any{"id": "s-closed", "tenant_id": "t1", "company_id": "c1", "cashier_id": "emp-9", "status": "closed"})
	repo.Seed("CashierSession", map[string]any{"id": "s-other", "tenant_id": "t1", "company_id": "c2", "cashier_id": "emp-2", "status": "open"})
	repo.Seed("CashierSession", map[string]any{"id": "s-no-register", "tenant_id": "t1", "company_id": "c1", "cashier_id": "emp-9", "status": "open"})
	repo.Seed("CashierSession", map[string]any{"id": "s-blank-register", "tenant_id": "t1", "company_id": "c1", "register_id": " ", "cashier_id": "emp-9", "status": "open"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &DefaultService{posLookup: stubPOSLookupPort{crud: crud.NewCRUDPort(repo)}}

	got, err := svc.bindSaleSession(ctx, saleParams{TenantID: "t1", CompanyID: "c1", SessionID: "s1", CashierID: "someone-else"})
	if err != nil {
		t.Fatal(err)
	}
	if got.CashierID != "emp-9" || got.RegisterID != "reg-1" || got.CashierName != "Dana" || got.LateSale {
		t.Fatalf("bound = %+v, want the session's cashier and register", got)
	}
	for name, p := range map[string]saleParams{
		"closed session":              {TenantID: "t1", CompanyID: "c1", SessionID: "s-closed"},
		"other company":               {TenantID: "t1", CompanyID: "c1", SessionID: "s-other"},
		"another register":            {TenantID: "t1", CompanyID: "c1", SessionID: "s1", RegisterID: "reg-2"},
		"session without register":    {TenantID: "t1", CompanyID: "c1", SessionID: "s-no-register", RegisterID: "client-register"},
		"session with blank register": {TenantID: "t1", CompanyID: "c1", SessionID: "s-blank-register", RegisterID: "client-register"},
	} {
		if _, err := svc.bindSaleSession(ctx, p); !apperr.IsClientStatus(err) {
			t.Fatalf("%s: err = %v, want a client error", name, err)
		}
	}
}
