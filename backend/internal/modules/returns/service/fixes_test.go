package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type fixedRefundLimitAuthz struct {
	plugincaps.AuthorizationPort
	maxRefund float64
}

func (a fixedRefundLimitAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanRefund: true, MaxRefundAmount: a.maxRefund}, nil
}

type tieredReturnPolicy struct {
	plugincaps.SalesPolicyPort
	window int
}

func (p tieredReturnPolicy) EvaluateReturnPolicy(_ context.Context, saleAgeDays int, _ string, _ int, _ float64) plugincaps.ReturnPolicyResult {
	if saleAgeDays > p.window {
		return plugincaps.ReturnPolicyResult{UsedLogic: true, Own: true, RestockingFeePct: 20, RejectionReason: "Expired."}
	}
	return plugincaps.ReturnPolicyResult{UsedLogic: true, Allowed: true, RestockingFeePct: 0}
}

type stubReturnRules struct {
	liveFn func(context.Context) (map[string]struct{}, error)
	runFn  func(context.Context, string, rulehooks.Question) (map[string]any, error)
}

func (s stubReturnRules) Live(ctx context.Context) (map[string]struct{}, error) {
	if s.liveFn == nil {
		return nil, nil
	}
	return s.liveFn(ctx)
}

func (stubReturnRules) Describe(_ context.Context, key string) (rulehooks.Rule, error) {
	return rulehooks.Rule{Key: key, Open: true}, nil
}

func (s stubReturnRules) Run(ctx context.Context, key string, q rulehooks.Question) (map[string]any, error) {
	if s.runFn == nil {
		return nil, nil
	}
	return s.runFn(ctx, key, q)
}

func TestValidateReturn_PrefersSaleDateOverCreatedAt(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id":         "s-backdated",
		"tenant_id":  "t1",
		"company_id": "c1",
		"status":     "completed",
		"sale_date":  now.AddDate(0, 0, -90).Format(time.RFC3339),
		"created_at": now.Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 25.0}},
	})
	e := testReturnEngine(repo)
	e.now = func() time.Time { return now }

	out, err := e.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-backdated",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid || out.ReasonCode != plugincaps.ReturnRefusalWindowExpired {
		t.Fatalf("expected backdated sale_date outside window to fail with window_expired, got %+v", out)
	}
}

func TestValidateReturn_EnforcesCumulativeRefundLimitAgainstPriorRefunds(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id":          "s-split",
		"tenant_id":   "t1",
		"company_id":  "c1",
		"status":      "partially_refunded",
		"created_at":  now.Format(time.RFC3339),
		"raw_payload": map[string]any{"refund_amount": 80.0},
		"items":       []any{map[string]any{"product_id": "p1", "quantity": 3.0, "line_total": 300.0}},
	})
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crud.NewCRUDPort(repo)}, fixedRefundLimitAuthz{
		AuthorizationPort: authztest.RealAuthorizationPort(),
		maxRefund:         100,
	})
	e.now = func() time.Time { return now }

	out, err := e.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-split",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, // 100.00 + 80.00 prior = 180.00 > 100.00
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid || out.ReasonCode != plugincaps.ReturnRefusalLimitExceeded {
		t.Fatalf("expected cumulative refund limit exceeded, got %+v", out)
	}
}

func TestValidateReturn_PopulatesWindowDaysAndPreservesTieredFeeOnOverride(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s-ok", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": now.Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 100.0}},
	})
	repo.Seed("Sale", map[string]any{
		"id": "s-late", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": now.AddDate(0, 0, -25).Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 100.0}},
	})
	e := NewReturnEngine(tieredReturnPolicy{window: 14}, crudSalesLookup{repo: crud.NewCRUDPort(repo)}, approverAuthz{authztest.RealAuthorizationPort()})
	e.now = func() time.Time { return now }

	okOut, err := e.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-ok", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		SkipRefundAuthority: true,
	})
	if err != nil || !okOut.Valid || okOut.ReturnWindowDays != possettings.Defaults.ReturnWindowDays {
		t.Fatalf("expected ReturnWindowDays populated on allowed logic policy, got %+v, %v", okOut, err)
	}

	tok, err := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "s-late"}, now)
	if err != nil {
		t.Fatal(err)
	}
	lateOut, err := e.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-late", ApprovalToken: tok, Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		SkipRefundAuthority: true,
	})
	if err != nil || !lateOut.Valid || lateOut.RestockingFeePercent != 20 {
		t.Fatalf("expected override to keep age-band 20%% restocking fee, got %+v, %v", lateOut, err)
	}
}

func TestValidateReturn_TrimsStoredPriorReturnProductID(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s-trim", "tenant_id": "t1", "company_id": "c1", "status": "partially_refunded",
		"created_at": now.Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0}},
	})
	repo.Seed("Return", map[string]any{
		"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s-trim", "status": "completed",
		"items": []any{map[string]any{"product_id": " p1 ", "quantity_returned": 1.0}},
	})
	e := testReturnEngine(repo)
	e.now = func() time.Time { return now }

	out, err := e.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-trim", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		SkipRefundAuthority: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid || out.ReasonCode != plugincaps.ReturnRefusalInvalidItems {
		t.Fatalf("expected trimmed stored prior return product_id to exhaust sale line, got %+v", out)
	}
}

func TestValidateReturnFunction_HonorsExplicitZeroFeeWaiver(t *testing.T) {
	now := time.Now().UTC()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s-waive", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": now.AddDate(0, 0, -5).Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 100.0}},
	})
	repo.Seed("SystemSetting", map[string]any{
		"id": "k1", "tenant_id": "t1", "company_id": "c1",
		"category": possettings.Category, "setting_key": possettings.KeyReturnFeeFreeDays, "setting_value": "1",
	})
	repo.Seed("SystemSetting", map[string]any{
		"id": "k2", "tenant_id": "t1", "company_id": "c1",
		"category": possettings.Category, "setting_key": possettings.KeyReturnChangeOfMindFeePct, "setting_value": "15",
	})
	e := testReturnEngine(repo)
	e.UseCompanies(crud.NewCRUDPort(repo))

	reg := functions.NewRegistry()
	RegisterFunctions(reg, e, nil)

	cashierCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cash-1", Role: "cashier", BaseRoleType: "cashier",
	})
	body, _ := json.Marshal(map[string]any{
		"sale_id": "s-waive", "reason": "change_of_mind", "restocking_fee_percent": 0,
		"items": []map[string]any{{"product_id": "p1", "quantity": 1}},
	})
	if _, err := reg.Dispatch(cashierCtx, "validateReturn", body); !apperr.IsForbidden(err) {
		t.Fatalf("expected explicit 0%% fee by cashier to be forbidden as fee waiver, got %v", err)
	}
}

func TestNewReturnRefusal_PropagatesErrorAndContextFields(t *testing.T) {
	reg := crud.DefaultRegistry()
	prev := reg.Rules()
	t.Cleanup(func() { reg.SetRules(prev) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s-rule", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"currency": "EUR", "created_at": time.Now().UTC().Format(time.RFC3339),
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0}},
	})
	e := testReturnEngine(repo)

	boom := errors.New("rule engine down")
	errJudge := rulehooks.New(rulehooks.Config{})
	errJudge.Use(stubReturnRules{
		liveFn: func(context.Context) (map[string]struct{}, error) { return nil, boom },
	})
	reg.SetRules(errJudge)
	if _, err := e.ValidateReturn(withReturnPreview(adminReturnCtx()), plugincaps.ValidateReturnRequest{
		SaleID: "s-rule", Reason: "damaged", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	}); !errors.Is(err, boom) {
		t.Fatalf("expected ruleHas error to propagate, got %v", err)
	}

	var gotFacts map[string]any
	hookKey := rulehooks.Record("Return", rulehooks.Create).Key()
	okJudge := rulehooks.New(rulehooks.Config{})
	okJudge.Use(stubReturnRules{
		liveFn: func(context.Context) (map[string]struct{}, error) {
			return map[string]struct{}{hookKey: {}}, nil
		},
		runFn: func(_ context.Context, _ string, q rulehooks.Question) (map[string]any, error) {
			gotFacts = q.Facts
			return nil, nil
		},
	})
	reg.SetRules(okJudge)
	out, err := e.ValidateReturn(withReturnPreview(adminReturnCtx()), plugincaps.ValidateReturnRequest{
		SaleID: "s-rule", Reason: "damaged", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil || !out.Valid {
		t.Fatalf("expected valid preview, got %+v, %v", out, err)
	}
	if gotFacts["reason"] != "damaged" || gotFacts["currency"] != "EUR" || gotFacts["items"] == nil || gotFacts["raw_payload"] == nil {
		t.Fatalf("preview rule facts missing fields: %+v", gotFacts)
	}
}
