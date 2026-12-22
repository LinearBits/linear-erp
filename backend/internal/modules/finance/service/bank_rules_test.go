package service

import (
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
