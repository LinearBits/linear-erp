package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func tipRule(t *testing.T, rule *stubTipGuardRunner) {
	t.Helper()
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
}

func twoTips() *fakeStore {
	return &fakeStore{unpaid: []tipRow{
		{ID: "a", Amount: dec("30"), Currency: "USD", SaleID: "s-1"},
		{ID: "b", Amount: dec("20"), Currency: "USD", SaleID: "s-2"},
	}}
}

// payer is the caller by role; the tips belong to emp-1, who is user u-1.
func payer(userID, role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: userID, Role: role})
}

func payoutServiceWithSales(store *fakeStore) *Service {
	svc := payoutService(store, &fakeFinance{})
	repo := testutil.NewMockEntityRepository()
	for id, total := range map[string]float64{"s-1": 150, "s-2": 100, "s-other": 999} {
		repo.Seed("Sale", map[string]any{"id": id, "tenant_id": "t-1", "company_id": "c-1", "total": total})
	}
	repo.Seed("Employee", map[string]any{"id": "emp-1", "tenant_id": "t-1", "company_id": "c-1", "user_id": "u-1"})
	svc.crud = crud.NewCRUDPort(repo)
	return svc
}

// tipPayers is a company in which every role may pay tips out and managers and
// administrators approve; others is how many of those there are besides the
// caller.
type tipPayers struct {
	authztest.DenyAll
	others int
}

func (tipPayers) CheckPermissionWithLimits(ctx context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	role := tenant.FromContext(ctx).Role
	return plugincaps.RoleLimits{CanApproveOrders: role == "manager" || role == "company_admin"}, nil
}

func (p tipPayers) CountCompanyApprovers(context.Context, plugincaps.AuthorizeRequest, int) (int, error) {
	return p.others, nil
}

func TestPayoutAsksTheTipRuleWithItsRealAmounts(t *testing.T) {
	rule := &stubTipGuardRunner{out: map[string]any{"allowed": true, "requires_approval": false}}
	tipRule(t, rule)
	req := validPayout()
	req.Method = "bank"
	if _, err := payoutServiceWithSales(twoTips()).PayoutTips(payer("u-9", "manager"), req); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"tip_amount": 50, "sale_total": 250, "tip_pct": 20, "payout_amount": 50}
	for field, value := range want {
		if got := rule.asked[0][field]; got != value {
			t.Errorf("%s = %v, want %v", field, got, value)
		}
	}
}

func TestTipsIsCaller_EmptyEmployeeIDIsFalse(t *testing.T) {
	svc := payoutServiceWithSales(twoTips())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: "u-9", Role: "manager"})
	own, err := svc.isCaller(ctx, "")
	if err != nil {
		t.Fatalf("isCaller empty: %v", err)
	}
	if own {
		t.Fatal("empty employeeID must not match empty scope.EmployeeID")
	}
}

func TestPayoutThatNeedsApproval(t *testing.T) {
	wants := map[string]any{"allowed": true, "requires_approval": true, "reason": "large_tip_payout"}
	for name, tc := range map[string]struct {
		source  string
		caller  context.Context
		others  int
		refused string
	}{
		"the default rule leaves it to whoever may pay":      {source: "platform", caller: payer("u-1", "manager")},
		"a manager pays somebody else":                       {caller: payer("u-9", "manager")},
		"an administrator pays somebody else":                {caller: payer("u-9", "company_admin")},
		"a manager does not pay their own":                   {caller: payer("u-1", "manager"), others: 1, refused: "your own tips are paid out by another manager"},
		"nor does an administrator beside a manager":         {caller: payer("u-1", "company_admin"), others: 1, refused: "your own tips are paid out by another manager"},
		"an administrator with nobody beside them does":      {caller: payer("u-1", "company_admin")},
		"nobody without the right to approve pays any":       {caller: payer("u-9", "supervisor"), refused: "ask a manager to pay it out"},
		"the workspace's rule counts like the company's own": {source: "tenant", caller: payer("u-1", "manager"), others: 1, refused: "(large tip payout)"},
	} {
		t.Run(name, func(t *testing.T) {
			tipRule(t, &stubTipGuardRunner{source: tc.source, out: wants})
			store := twoTips()
			svc := payoutServiceWithSales(store)
			svc.authz = tipPayers{others: tc.others}
			req := validPayout()
			req.Method = "bank"
			_, err := svc.PayoutTips(tc.caller, req)
			if tc.refused == "" {
				if err != nil || len(store.marked) != 1 {
					t.Fatalf("payout = %v, marked %d", err, len(store.marked))
				}
				return
			}
			if !apperr.IsForbidden(err) || !strings.Contains(err.Error(), tc.refused) {
				t.Fatalf("err = %v, want a refusal that says %q", err, tc.refused)
			}
			if len(store.marked) != 0 {
				t.Fatal("a refused payout marked the tips paid")
			}
		})
	}
}
