package logic

import "testing"

func TestBadExpressionsFindsWhatNeverMatches(t *testing.T) {
	for name, tc := range map[string]struct {
		field, cell, answer string
		bad                 int
	}{
		"fine":                       {"total", "> customer.credit_limit * 2", "false", 0},
		"fine list":                  {"status", "'draft', 'sent'", "'No: ' + status", 0},
		"fine whole condition":       {"", "total > 5 and status == 'draft'", "false", 0},
		"operator without a value":   {"total", ">", "false", 1},
		"one equals sign":            {"total", "= 5", "false", 1},
		"open quote in an answer":    {"total", "> 5", "'No", 1},
		"function that is not there": {"total", "> doubled(5)", "false", 1},
		"both cells":                 {"total", "5 5", "a b", 2},
	} {
		got, err := BadExpressions(chain(tableStep("only", false, tc.field, tc.cell, "allowed", tc.answer)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != tc.bad {
			t.Errorf("%s: %d bad expressions, want %d: %+v", name, len(got), tc.bad, got)
		}
		for _, bad := range got {
			if bad.Row != 1 || bad.Step != "only" || bad.Reason == "" {
				t.Errorf("%s: %+v does not say where it is", name, bad)
			}
		}
	}
}
