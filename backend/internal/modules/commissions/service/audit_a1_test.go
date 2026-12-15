package service

import (
	"strings"
	"testing"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// The built-in default table pays only a company that never set commission
// up. One whose active rules are not in force yet (dated ahead, or with no
// rate) pays nothing meanwhile.
func TestDefaultTableOnlyWithoutAnyActiveRule(t *testing.T) {
	defaultLogic := logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 8.0, "tier": "gold"}, UsedLogic: true, Source: logicinvoke.SourceEmbed}
	cases := []struct {
		name  string
		rules []map[string]any
		want  float64
	}{
		{"no rules: default table", nil, 8},
		{"only a draft rule: default table", []map[string]any{rule("d", map[string]any{"rate_percent": 3.0, "status": "draft"})}, 8},
		{"only an archived rule: default table", []map[string]any{rule("a", map[string]any{"rate_percent": 3.0, "archived": true})}, 8},
		{"active rule starting later: nothing yet", []map[string]any{rule("f", map[string]any{"rate_percent": 3.0, "effective_from": "2027-01-01"})}, 0},
		{"active rule at 0%: nothing", []map[string]any{rule("z", map[string]any{"rate_percent": 0.0})}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withLogic(t, defaultLogic, true)
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = tc.rules
			got, err := testService(f).calculate(scopedCtx("u1"), commissionCalcInput{EmployeeID: "emp-1", SaleID: "s1", Base: 100, Decimals: 2})
			if err != nil {
				t.Fatal(err)
			}
			if got.Amount != tc.want {
				t.Fatalf("commission = %v, want %v", got.Amount, tc.want)
			}
		})
	}
}

// A generic update cannot flag an entry voided: it would read as voided (and
// the void action would answer "already done") while it stays approved and
// payable with its accrual in the ledger.
func TestGenericUpdateCannotFlagEntryVoided(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		{"id": "e1", "entry_type": "sale", "status": "approved", "employee_id": "emp-2", "commission_amount": 5.0, "voided": false},
	}
	doc := map[string]any{"id": "e1", "entry_type": "sale", "status": "approved", "employee_id": "emp-2", "commission_amount": 5.0,
		"voided": true, "void_reason": "typo", "voided_by_id": "mgr"}
	if err := testService(f).GuardEntryUpdate(scopedCtx("mgr"), "e1", doc); err != nil {
		t.Fatal(err)
	}
	if doc["voided"] != false || doc["void_reason"] != nil || doc["voided_by_id"] != nil {
		t.Fatalf("void fields were not restored: %+v", doc)
	}
}

// Only a pending manual adjustment is deleted; an entry a sale or return
// created is voided with a reason instead.
func TestGenericDeleteKeepsSystemEntries(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = []map[string]any{{"id": "emp-2", "user_id": "u2"}}
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		{"id": "claw", "entry_type": "return_clawback", "status": "pending", "employee_id": "emp-2", "commission_amount": -5.0},
		{"id": "sale", "entry_type": "sale", "status": "pending", "employee_id": "emp-2", "commission_amount": 5.0},
		{"id": "manual", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 5.0},
	}
	svc := testService(f)
	ctx := scopedCtx("mgr")
	for _, id := range []string{"claw", "sale"} {
		if err := svc.GuardEntryDelete(ctx, id); !apperr.IsConflict(err) {
			t.Fatalf("deleting %s = %v, want a conflict", id, err)
		}
	}
	if err := svc.GuardEntryDelete(ctx, "manual"); err != nil {
		t.Fatalf("deleting a pending manual adjustment: %v", err)
	}
}

// A manual amount the company's currency cannot pay, or the column cannot
// hold, is refused instead of stored at a precision the journals do not post.
func TestManualEntryAmountFitsCurrency(t *testing.T) {
	for _, tc := range []struct {
		amount  float64
		wantErr string
	}{
		{10.25, ""},
		{10.005, "decimal places"},
		{1e12, "too large"},
		{-15.5, ""},
		{-1e12, "too large"},
	} {
		f := newFakeCRUD()
		f.rows["Employee"] = []map[string]any{{"id": "emp-2", "user_id": "u2"}}
		err := testService(f).PrepareManualEntryCreate(scopedCtx("mgr"), map[string]any{
			"employee_id": "emp-2", "commission_amount": tc.amount, "adjustment_reason": "bonus",
		})
		if tc.wantErr == "" && err != nil {
			t.Fatalf("%v: %v", tc.amount, err)
		}
		if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
			t.Fatalf("%v: err = %v, want %q", tc.amount, err, tc.wantErr)
		}
	}
}
