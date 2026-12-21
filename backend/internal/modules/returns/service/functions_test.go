package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubReturnsProcessPort struct{}

func (stubReturnsProcessPort) ValidateReturn(_ context.Context, _ plugincaps.ValidateReturnRequest) (*plugincaps.ValidateReturnResponse, error) {
	return &plugincaps.ValidateReturnResponse{Valid: true}, nil
}

type recordingReturnsProcessPort struct {
	req plugincaps.ValidateReturnRequest
}

func (p *recordingReturnsProcessPort) ValidateReturn(_ context.Context, req plugincaps.ValidateReturnRequest) (*plugincaps.ValidateReturnResponse, error) {
	p.req = req
	return &plugincaps.ValidateReturnResponse{Valid: true}, nil
}

type stubReturnMetrics struct {
	tenantID, companyID string
	since               time.Time
}

func (s *stubReturnMetrics) AggregateReturnWindow(_ context.Context, _, _ string, since time.Time) (*returnstypes.ReturnWindowMetrics, error) {
	s.since = since
	return &returnstypes.ReturnWindowMetrics{
		Count: 3, Refunded: 90, RestockingFees: 5,
		ByMethod: []returnstypes.ReturnMethodTotal{{Method: "cash", Amount: 60, Count: 2}, {Method: "card", Amount: 30, Count: 1}},
	}, nil
}

func (s *stubReturnMetrics) AggregateReturnMetrics(_ context.Context, tenantID, companyID string) (*returnstypes.ReturnMetricsSnapshot, error) {
	s.tenantID, s.companyID = tenantID, companyID
	return &returnstypes.ReturnMetricsSnapshot{
		TotalCount: 4, TotalAmount: 120, AmountsByCurrency: map[string]float64{"USD": 20, "EGP": 100},
	}, nil
}

func TestRegisterFunctions_validateReturn(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubReturnsProcessPort{}, &stubReturnMetrics{})
	raw, _ := json.Marshal(plugincaps.ValidateReturnRequest{SaleID: "sale-1"})
	out, err := reg.Dispatch(context.Background(), "validateReturn", raw)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	resp, ok := out.(*plugincaps.ValidateReturnResponse)
	if !ok || !resp.Valid {
		t.Fatalf("unexpected result: %#v", out)
	}
}

// A cashier may not refund alone, but the till shows them the amount before
// processReturn asks a manager: the preview leaves refund authority to it.
func TestValidateReturnPreview_LeavesRefundAuthorityToProcessReturn(t *testing.T) {
	port := &recordingReturnsProcessPort{}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, port, &stubReturnMetrics{})
	if _, err := reg.Dispatch(context.Background(), "validateReturn", []byte(`{"sale_id":"sale-1"}`)); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if !port.req.SkipRefundAuthority {
		t.Fatal("the preview must not refuse a caller who needs an approval to refund")
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubReturnsProcessPort{}, &stubReturnMetrics{})
	spec := returnstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

func TestGetReturnMetrics_ScopeFromContext(t *testing.T) {
	stub := &stubReturnMetrics{}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubReturnsProcessPort{}, stub)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	out, err := reg.Dispatch(ctx, "getReturnMetrics", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if stub.tenantID != "t-1" || stub.companyID != "c-1" {
		t.Fatalf("scope = %s/%s", stub.tenantID, stub.companyID)
	}
	if m := out.(map[string]any); m["total_count"] != int64(4) {
		t.Fatalf("out = %#v", out)
	}
	if amounts, ok := out.(map[string]any)["amounts_by_currency"].(map[string]float64); !ok || amounts["USD"] != 20 || amounts["EGP"] != 100 {
		t.Fatalf("currency totals = %#v", amounts)
	}
	if _, err := reg.Dispatch(context.Background(), "getReturnMetrics", []byte(`{}`)); err == nil {
		t.Fatal("metrics without a company scope must fail")
	}
	if _, err := reg.Dispatch(ctx, "getReturnMetrics", []byte(`{"company_id":"other"}`)); err == nil {
		t.Fatal("a body scope must be refused")
	}
}

func TestGetReturnMetrics_WindowTotalsEveryReturnSinceFrom(t *testing.T) {
	stub := &stubReturnMetrics{}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubReturnsProcessPort{}, stub)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})

	out, err := reg.Dispatch(ctx, "getReturnMetrics", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, has := out.(map[string]any)["window"]; has || !stub.since.IsZero() {
		t.Fatalf("no window was asked for: %#v", out)
	}

	out, err = reg.Dispatch(ctx, "getReturnMetrics", []byte(`{"from":"2026-11-08T22:00:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 8, 22, 0, 0, 0, time.UTC); !stub.since.Equal(want) {
		t.Fatalf("since = %v, want %v", stub.since, want)
	}
	window, ok := out.(map[string]any)["window"].(*returnstypes.ReturnWindowMetrics)
	if !ok || window.Count != 3 || window.Refunded != 90 || window.RestockingFees != 5 || len(window.ByMethod) != 2 {
		t.Fatalf("window = %#v", out.(map[string]any)["window"])
	}

	if _, err := reg.Dispatch(ctx, "getReturnMetrics", []byte(`{"from":"last week"}`)); err == nil {
		t.Fatal("an unreadable from must be refused")
	}
}
