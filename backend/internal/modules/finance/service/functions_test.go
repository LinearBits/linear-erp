package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	//nolint:depguard
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestFinanceFunctions_GetFinanceMetrics(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	reg := functions.NewRegistry()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: repomock.NoOp{}}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: nil, Redis: nil}), repomock.NoOp{})
	RegisterFunctions(reg, svc)

	payload, _ := json.Marshal(map[string]any{})
	got, err := reg.Dispatch(ctx, "getFinanceMetrics", payload)
	if err != nil {
		t.Fatal(err)
	}
	res := got.(*types.GetFinanceMetricsResponse)
	if res.TotalInvoiced != 0 || res.UnpaidAmount != 0 {
		t.Fatalf("metrics = %+v, want nothing invoiced or unpaid", res)
	}
}

func TestFinanceFunctions_GetInvoiceMetrics(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	reg := functions.NewRegistry()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: nil, Redis: nil}), repomock.NoOp{})
	RegisterFunctions(reg, svc)

	got, err := reg.Dispatch(ctx, "getInvoiceMetrics", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	res := got.(*types.InvoiceListMetricsSnapshot)
	if res.TotalCount != 0 || res.PaidCount != 0 {
		t.Fatalf("metrics = %+v, want empty invoice list KPIs", res)
	}
	if _, err := reg.Dispatch(context.Background(), "getInvoiceMetrics", []byte(`{}`)); err == nil {
		t.Fatal("metrics without a company scope must fail")
	}
	if _, err := reg.Dispatch(ctx, "getInvoiceMetrics", []byte(`{"company_id":"other"}`)); err == nil {
		t.Fatal("a body scope must be refused")
	}
}

// BWC-206: finance plugin manifest functions must be registered at runtime.
func TestFinanceManifestFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus()}), repomock.NoOp{})
	RegisterFunctions(reg, svc)

	declared := []string{
		"convertCurrency", "postJournal", "reverseJournal", "getFinanceMetrics",
		"applyCreditNote", "allocatePayment", "getSubledgerReconciliation",
		"submitExpenseForApproval",
	}
	for _, fn := range declared {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in finance manifest but not registered", fn)
		}
	}
}
