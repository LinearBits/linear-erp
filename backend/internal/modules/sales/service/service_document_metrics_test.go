package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubDocumentMetrics struct {
	tenantID, companyID string
	orders, quotes      types.DocumentListMetricsSnapshot
}

func (s *stubDocumentMetrics) AggregateSalesOrderMetrics(_ context.Context, tenantID, companyID string) (*types.DocumentListMetricsSnapshot, error) {
	s.tenantID, s.companyID = tenantID, companyID
	out := s.orders
	return &out, nil
}

func (s *stubDocumentMetrics) AggregateQuotationMetrics(_ context.Context, tenantID, companyID string) (*types.DocumentListMetricsSnapshot, error) {
	s.tenantID, s.companyID = tenantID, companyID
	out := s.quotes
	return &out, nil
}

func TestGetSalesOrderMetrics_ScopeFromContext(t *testing.T) {
	stub := &stubDocumentMetrics{orders: types.DocumentListMetricsSnapshot{TotalCount: 7, PositiveCount: 5, PendingCount: 2, TotalAmount: 631750}}
	svc := &DefaultService{
		deps:        depstest.Complete(pluginkit.ServiceDeps{}),
		metricsRepo: stub,
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	out, err := reg.Dispatch(ctx, "getSalesOrderMetrics", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if stub.tenantID != "t-1" || stub.companyID != "c-1" {
		t.Fatalf("scope = %s/%s", stub.tenantID, stub.companyID)
	}
	if m := out.(map[string]any); m["total_count"] != int64(7) || m["confirmed_count"] != int64(5) {
		t.Fatalf("out = %#v", out)
	}
	if _, err := reg.Dispatch(context.Background(), "getSalesOrderMetrics", []byte(`{}`)); err == nil {
		t.Fatal("metrics without a company scope must fail")
	}
	if _, err := reg.Dispatch(ctx, "getSalesOrderMetrics", []byte(`{"company_id":"other"}`)); err == nil {
		t.Fatal("a body scope must be refused")
	}
}

func TestGetQuotationMetrics_ScopeFromContext(t *testing.T) {
	stub := &stubDocumentMetrics{quotes: types.DocumentListMetricsSnapshot{TotalCount: 3, PositiveCount: 1, PendingCount: 2, TotalAmount: 90}}
	svc := &DefaultService{
		deps:        depstest.Complete(pluginkit.ServiceDeps{}),
		metricsRepo: stub,
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	out, err := reg.Dispatch(ctx, "getQuotationMetrics", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if m := out.(map[string]any); m["accepted_count"] != int64(1) || m["pending_count"] != int64(2) {
		t.Fatalf("out = %#v", out)
	}
	if _, err := reg.Dispatch(context.Background(), "getQuotationMetrics", []byte(`{}`)); err == nil {
		t.Fatal("metrics without a company scope must fail")
	}
	if _, err := reg.Dispatch(ctx, "getQuotationMetrics", []byte(`{"company_id":"other"}`)); err == nil {
		t.Fatal("a body scope must be refused")
	}
}
