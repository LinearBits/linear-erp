package approvalchain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type chainRows struct {
	plugincaps.CRUDPort
	rows []map[string]any
}

func (r chainRows) ListData(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, error) {
	var out []map[string]any
	for _, row := range r.rows {
		if row["record_type"] == filters["record_type"] {
			out = append(out, row)
		}
	}
	return out, nil
}

type ruleFake struct {
	names []string
	err   error
	route *Chain
	asked []float64
}

func (r *ruleFake) Names(_ context.Context, recordType string) (bool, error) {
	return slices.Contains(r.names, recordType), r.err
}

func (r *ruleFake) Route(_ context.Context, _ plugincaps.CRUDPort, _ string, amount float64) (*Chain, error) {
	r.asked = append(r.asked, amount)
	return r.route, nil
}

func useRule(t *testing.T, rule Rule) {
	t.Helper()
	before := companyRule.Load()
	SetRule(rule)
	t.Cleanup(func() { companyRule.Store(before) })
}

func TestTheApprovalRuleRoutesWhatNoChainCovers(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	stages, err := json.Marshal([]Stage{roleStage("Manager", "manager")})
	if err != nil {
		t.Fatal(err)
	}
	over100 := chainRows{rows: []map[string]any{{
		"id": "chain-1", "name": "Long weeks", "record_type": RecordTimesheet, "min_amount": 100.0, "is_active": true, "stages": json.RawMessage(stages),
	}}}
	byRule := &Chain{ID: RuleRouteID, Name: "Approval rule", Stages: []Stage{roleStage("Approval", RoleSupervisor)}}

	for name, tc := range map[string]struct {
		rule       ruleFake
		recordType string
		amount     float64
		want       string
	}{
		"a chain comes first":                {rule: ruleFake{names: []string{RecordTimesheet}, route: byRule}, recordType: RecordTimesheet, amount: 120, want: "chain-1"},
		"the rule where no chain covers it":  {rule: ruleFake{names: []string{RecordTimesheet}, route: byRule}, recordType: RecordTimesheet, amount: 40, want: RuleRouteID},
		"a rule that does not name the type": {rule: ruleFake{names: []string{RecordExpense}, route: byRule}, recordType: RecordTimesheet, amount: 40},
		"a rule that asks nobody":            {rule: ruleFake{names: []string{RecordTimesheet}}, recordType: RecordTimesheet, amount: 40},
		// Purchase orders put themselves to the rule when they are submitted.
		"a type that asks the rule itself": {rule: ruleFake{names: []string{RecordPurchaseOrder}, route: byRule}, recordType: RecordPurchaseOrder, amount: 40},
	} {
		t.Run(name, func(t *testing.T) {
			rule := tc.rule
			useRule(t, &rule)
			chain, err := Match(ctx, over100, tc.recordType, tc.amount)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if chain != nil {
				got = chain.ID
			}
			if got != tc.want {
				t.Fatalf("routed by %q, want %q", got, tc.want)
			}
			byAmount, _, err := MatchAmount(ctx, over100, tc.recordType, func() (float64, error) { return tc.amount, nil })
			if err != nil || (byAmount == nil) != (chain == nil) || (chain != nil && byAmount.ID != chain.ID) {
				t.Fatalf("MatchAmount answered %v, %v, and Match %v", byAmount, err, chain)
			}
		})
	}
}

func TestAnAmountIsWorkedOutOnlyForAChainOrARule(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	noRate := func() (float64, error) { return 0, errors.New("no exchange rate") }

	useRule(t, &ruleFake{names: []string{RecordExpense}})
	if chain, _, err := MatchAmount(ctx, chainRows{}, RecordSupplierBill, noRate); chain != nil || err != nil {
		t.Fatalf("a company without either was asked for a rate: %v, %v", chain, err)
	}
	if active, err := HasActive(ctx, chainRows{}, RecordSupplierBill); active || err != nil {
		t.Fatalf("active = %v, %v", active, err)
	}
	useRule(t, &ruleFake{names: []string{RecordSupplierBill}})
	if _, _, err := MatchAmount(ctx, chainRows{}, RecordSupplierBill, noRate); err == nil {
		t.Fatal("the amount the rule decides by was not worked out")
	}
	if active, err := HasActive(ctx, chainRows{}, RecordSupplierBill); !active || err != nil {
		t.Fatalf("active = %v, %v", active, err)
	}
	unread := errors.New("the rule cannot be read")
	useRule(t, &ruleFake{err: unread})
	if _, err := Match(ctx, chainRows{}, RecordSupplierBill, 10); !errors.Is(err, unread) {
		t.Fatalf("a rule nobody could read let the bill through: %v", err)
	}
}

func TestAnyApproverOfARuleDecidesItsStage(t *testing.T) {
	custom := Approver{Type: ApproverRole, Role: "role-7", BaseRole: "manager", Name: "Buyer"}
	chain := Chain{ID: RuleRouteID, Name: "Approval rule", Stages: []Stage{{
		Name: "Approval", Approver: Approver{Type: ApproverRole, Role: RoleCompanyAdmin}, Others: []Approver{custom}, RequiredApprovals: 1,
	}}}
	row, err := NewRequest(chain, RecordStockCount, "count-1", []string{"asker"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := string(row[approversKey].(json.RawMessage)); got != `["company_admin","role-7"]` {
		t.Fatalf("the request waits for %s", got)
	}
	if err := Authorize(row, Actor{UserID: "u2", Role: "custom", BaseRole: "manager", RoleID: "role-7"}); err != nil {
		t.Fatalf("a holder of the second role was turned away: %v", err)
	}
	if err := Authorize(row, Actor{UserID: "u3", Role: "supervisor"}); err == nil {
		t.Fatal("a role the rule does not name decided")
	}
}
