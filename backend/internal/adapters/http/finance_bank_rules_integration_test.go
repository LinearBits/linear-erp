//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A rule offers to post the statement lines with its text to its account. It
// posts nothing by itself, and stays with its bank account and its company.
func TestBankRules(t *testing.T) {
	f := newCashFixture(t)
	f.addAccount("2060", "Company Visa", "liability", "credit_card")
	bank, visa, charges := f.account("1010"), f.account("2060"), f.account("6700")
	add := func(row map[string]any) (map[string]any, error) { return f.fin.BankRules().Create(f.ctx, row) }

	for name, row := range map[string]map[string]any{
		"text too short":           {"name": "x", "match_text": " a ", "target_account_id": charges},
		"unknown direction":        {"name": "x", "match_text": "fee", "target_account_id": charges, "direction": "up"},
		"posts to a money account": {"name": "x", "match_text": "fee", "target_account_id": visa},
		"posts to customers' debt": {"name": "x", "match_text": "fee", "target_account_id": f.account("1100")},
		"for a sales account":      {"name": "x", "match_text": "fee", "target_account_id": charges, "account_id": f.account("4000")},
	} {
		if _, err := add(row); !apperr.IsBadRequest(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	rule, err := add(map[string]any{"name": "Bank fees", "match_text": " Monthly   fee ", "direction": "out", "account_id": bank, "target_account_id": "6700", "note": "Account fee"})
	f.must("add rule", err)
	if rule["match_text"] != "Monthly fee" || rule["target_account_id"] != charges {
		t.Fatalf("saved rule = %v", rule)
	}
	id := crud.Stringify(rule["id"])

	fee := f.statement("1010", "2026-03-31", "MONTHLY FEE MARCH", -4.5)
	f.statement("1010", "2026-03-31", "Monthly fee refund", 4.5)
	f.statement("2060", "2026-03-31", "Monthly fee", -9)
	rec := f.reconciliation("1010", "2026-03-01", "2026-03-31")
	if len(rec.RuleMatches) != 1 || rec.RuleMatches[0].StatementLineID != fee || rec.RuleMatches[0].AccountID != charges ||
		rec.RuleMatches[0].AccountLabel != "6700 Bank Charges" || rec.RuleMatches[0].Note != "Account fee" {
		t.Fatalf("rule matches = %+v", rec.RuleMatches)
	}
	if n := len(f.reconciliation("2060", "2026-03-01", "2026-03-31").RuleMatches); n != 0 {
		t.Fatalf("another account took %d rule matches", n)
	}
	f.wantBalance("a rule alone", "6700", 0)

	f.must("post by rule", f.call(f.ctx, "matchBankStatementLines", map[string]any{
		"statement_line_id": fee, "difference_account_id": rec.RuleMatches[0].AccountID, "difference_note": rec.RuleMatches[0].Note,
	}, nil))
	f.wantBalance("posted by rule", "6700", 4.5)
	if n := len(f.reconciliation("1010", "2026-03-01", "2026-03-31").RuleMatches); n != 0 {
		t.Fatalf("%d rule matches left", n)
	}

	next := f.statement("1010", "2026-04-30", "Monthly fee April", -4.5)
	if rec := f.reconciliation("1010", "2026-04-01", "2026-04-30"); len(rec.RuleMatches) != 1 || rec.RuleMatches[0].StatementLineID != next {
		t.Fatalf("April's rule matches = %+v", rec.RuleMatches)
	}
	if _, err := f.fin.BankRules().Update(f.ctx, id, map[string]any{"target_account_id": bank}); !apperr.IsBadRequest(err) {
		t.Fatalf("pointed at a money account: %v", err)
	}
	_, err = f.fin.BankRules().Update(f.ctx, id, map[string]any{"is_active": false})
	f.must("turn off", err)
	if n := len(f.reconciliation("1010", "2026-04-01", "2026-04-30").RuleMatches); n != 0 {
		t.Fatalf("a rule turned off still gave %d matches", n)
	}

	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.raw, t, f.db, otherTenant, otherCompany, "Other Tenant", "Other Co")
	other := f.as(otherTenant, otherCompany, "it-other")
	if _, err := f.fin.BankRules().Get(other, id); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant read the rule: %v", err)
	}
	if _, err := f.fin.BankRules().Create(other, map[string]any{"name": "x", "match_text": "fee", "target_account_id": charges}); err == nil {
		t.Fatal("another tenant's rule posts to this tenant's account")
	}
	f.balanced()
}
