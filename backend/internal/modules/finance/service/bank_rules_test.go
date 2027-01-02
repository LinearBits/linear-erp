package service

import (
	"slices"
	"strconv"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func TestMatchBankRules(t *testing.T) {
	rules := []types.BankRule{
		{ID: "fee", MatchText: "Monthly fee", Direction: types.BankRuleOut},
		{ID: "bank", MatchText: "bank", Direction: types.BankRuleAny},
		{ID: "interest", MatchText: "interest", Direction: types.BankRuleIn},
	}
	ledger := []types.BankLedgerLine{{Amount: 5, MatchedLineID: "other"}, {Amount: 7}, {Amount: 8, Offset: true}}
	for name, c := range map[string]struct {
		line types.BankStatementLine
		want string
	}{
		"any case and spacing":  {types.BankStatementLine{Description: "ACCT  MONTHLY   FEE", Amount: -5}, "fee"},
		"text in the reference": {types.BankStatementLine{Reference: "First Bank", Amount: 5}, "bank"},
		"the longest text wins": {types.BankStatementLine{Description: "bank monthly fee", Amount: -5}, "fee"},
		"money in only":         {types.BankStatementLine{Description: "Interest charged", Amount: -5}, ""},
		"money out only":        {types.BankStatementLine{Description: "Bank monthly fee refund", Amount: 5}, "bank"},
		"no rule":               {types.BankStatementLine{Description: "Rent", Amount: -5}, ""},
		"already matched":       {types.BankStatementLine{Description: "Bank", Amount: 5, LedgerID: "l"}, ""},
		"maybe in the books":    {types.BankStatementLine{Description: "Bank", Amount: 7}, ""},
		"a voided one is not":   {types.BankStatementLine{Description: "Bank", Amount: 8}, "bank"},
	} {
		got := matchBankRules([]types.BankStatementLine{c.line}, ledger, rules, 2)
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || got[0].RuleID != c.want) {
			t.Errorf("%s: %+v, want %q", name, got, c.want)
		}
	}
}

func TestMatchBankRulesStablePriority(t *testing.T) {
	t.Parallel()
	rules := []types.BankRule{
		{ID: "first", MatchText: "FEE", Direction: types.BankRuleOut},
		{ID: "second", MatchText: "fee", Direction: types.BankRuleAny},
		{ID: "longer", MatchText: "Card fee", Direction: types.BankRuleIn},
	}
	before := slices.Clone(rules)
	lines := []types.BankStatementLine{
		{ID: "paid", Description: "Card Fee", Amount: -5},
		{ID: "refund", Description: "Card Fee", Amount: 5},
		{ID: "discount", Description: "Fee", Amount: 1},
		{ID: "posted", Description: "Fee", Amount: 1, LedgerID: "entry"},
	}
	got := matchBankRules(lines, nil, rules, 2)
	want := []types.BankRuleMatch{
		{StatementLineID: "paid", RuleID: "first"},
		{StatementLineID: "refund", RuleID: "longer"},
		{StatementLineID: "discount", RuleID: "second"},
	}
	if !slices.Equal(got, want) || !slices.Equal(rules, before) {
		t.Fatalf("matches = %+v, want %+v, rules = %+v", got, want, rules)
	}
	if empty := matchBankRules(lines, nil, nil, 2); empty == nil || len(empty) != 0 {
		t.Fatalf("no rules should return an empty list, got %#v", empty)
	}
}

func BenchmarkMatchBankRules(b *testing.B) {
	lines := make([]types.BankStatementLine, 1000)
	ledger := make([]types.BankLedgerLine, len(lines))
	for i := range lines {
		lines[i] = types.BankStatementLine{
			ID: strconv.Itoa(i), Description: "Monthly card FEE #10", Amount: -float64(i + 1),
		}
		ledger[i] = types.BankLedgerLine{Amount: float64(i + 1)}
	}
	for _, count := range []int{0, 100} {
		b.Run(strconv.Itoa(count)+"Rules", func(b *testing.B) {
			rules := make([]types.BankRule, count)
			for i := range rules {
				rules[i] = types.BankRule{MatchText: "Card Fee #" + strconv.Itoa(i), Direction: types.BankRuleOut}
			}
			want := len(lines)
			if count == 0 {
				want = 0
			}
			b.ReportAllocs()
			for b.Loop() {
				if got := len(matchBankRules(lines, ledger, rules, 2)); got != want {
					b.Fatalf("matched %d lines, want %d", got, want)
				}
			}
		})
	}
}
