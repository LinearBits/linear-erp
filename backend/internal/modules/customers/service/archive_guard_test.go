package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGuardCustomerArchive(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "KWD"})
	for id, row := range map[string]map[string]any{
		"owes":    {"full_name": "Owes", "account_balance": 120.5},
		"credit":  {"full_name": "Credit", "account_balance": -30.0},
		"fils":    {"full_name": "Fils", "account_balance": 0.004},
		"store":   {"full_name": "Store", "account_balance": 0.0, "store_credit_balance": 15.0},
		"settled": {"full_name": "Settled", "account_balance": 0.0, "store_credit_balance": 0.0},
	} {
		row["id"], row["tenant_id"], row["company_id"] = id, "t1", "c1"
		repo.Seed("Customer", row)
	}
	svc := &DefaultService{crud: crud.NewCRUDPort(repo)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	for _, id := range []string{"owes", "credit", "fils", "store"} {
		if err := svc.guardCustomerArchive(ctx, id, crud.LifecycleArchive); !apperr.IsConflict(err) {
			t.Errorf("%s: want conflict, got %v", id, err)
		}
		if err := svc.guardCustomerArchive(ctx, id, crud.LifecycleRestore); err != nil {
			t.Errorf("%s restore: %v", id, err)
		}
	}
	if err := svc.guardCustomerArchive(ctx, "settled", crud.LifecycleArchive); err != nil {
		t.Errorf("settled: %v", err)
	}
}
