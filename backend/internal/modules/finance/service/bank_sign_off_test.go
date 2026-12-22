package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func number(v float64) *float64 { return &v }

func TestSignOffPeriod(t *testing.T) {
	last := &types.BankSignOff{StatementDate: day("2026-03-31"), ClosingBalance: 840}
	for name, c := range map[string]struct {
		req     types.BankSignOffRequest
		last    *types.BankSignOff
		start   string
		opening float64
		refused string
	}{
		"a first one":            {req: types.BankSignOffRequest{StatementDate: "2026-03-31", PeriodStart: "2026-03-01", OpeningBalance: number(12.345)}, start: "2026-03-01", opening: 12.35},
		"a first one from zero":  {req: types.BankSignOffRequest{StatementDate: "2026-03-31", PeriodStart: "2026-03-31"}, start: "2026-03-31"},
		"the next one":           {req: types.BankSignOffRequest{StatementDate: "2026-04-30", PeriodStart: "2026-01-01", OpeningBalance: number(1)}, last: last, start: "2026-04-01", opening: 840},
		"no last day":            {req: types.BankSignOffRequest{PeriodStart: "2026-03-01"}, refused: "last day"},
		"no first day":           {req: types.BankSignOffRequest{StatementDate: "2026-03-31"}, refused: "first day"},
		"first after last":       {req: types.BankSignOffRequest{StatementDate: "2026-03-01", PeriodStart: "2026-03-02"}, refused: "first day"},
		"already signed off":     {req: types.BankSignOffRequest{StatementDate: "2026-03-31"}, last: last, refused: "up to 2026-03-31"},
		"a statement not over":   {req: types.BankSignOffRequest{StatementDate: "2026-06-01"}, last: last, refused: "future"},
		"a statement over today": {req: types.BankSignOffRequest{StatementDate: "2026-05-31"}, last: last, start: "2026-04-01", opening: 840},
	} {
		d := &signOffDraft{decimals: 2}
		err := d.setPeriod(c.req, c.last, day("2026-05-31"))
		if c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: %v, want a refusal about %q", name, err, c.refused)
			}
			continue
		}
		if err != nil || d.preview.PeriodStart != c.start || d.preview.OpeningBalance != c.opening {
			t.Errorf("%s: %v, %+v", name, err, d.preview)
		}
	}
}

func TestSignOffCompute(t *testing.T) {
	statement := []types.BankStatementLine{{Amount: 0.1, LedgerID: "a"}, {Amount: 0.2, LedgerID: "b"}}
	outstanding := func() []types.BankLedgerLine {
		return []types.BankLedgerLine{
			{LedgerID: "cheque", DocumentID: "1", Date: day("2026-03-28"), Amount: -45, MatchedLineID: "april"},
			{LedgerID: "paid", DocumentID: "2", Date: day("2026-03-10"), Amount: -9},
			{LedgerID: "void", DocumentID: "2", Date: day("2026-03-11"), Amount: 9},
			{LedgerID: "late", DocumentID: "3", Date: day("2026-04-01"), Amount: 100, MatchedLineID: "march"},
		}
	}
	draft := func(book float64, closing *float64) types.BankSignOffPreview {
		d := &signOffDraft{decimals: 2, end: day("2026-03-31")}
		d.preview.OpeningBalance = 1000
		d.compute(statement, outstanding(), book, closing)
		if closing != nil {
			if err := d.refusal(); (err == nil) != d.preview.Ready {
				t.Errorf("ready %v and refusal %v disagree", d.preview.Ready, err)
			}
		}
		return d.preview
	}
	p := draft(855.3, number(1000.3))
	if !p.Ready || p.OutstandingTotal != -145 || p.StatementTotal != 0.3 || p.Difference != 0 {
		t.Fatalf("ready = %+v", p)
	}
	if len(p.Outstanding) != 2 || p.Outstanding[0].LedgerID != "cheque" || !p.Outstanding[1].Later || p.Outstanding[1].Amount != -100 {
		t.Fatalf("outstanding = %+v", p.Outstanding)
	}
	if p = draft(855.3, nil); p.Ready || p.ExpectedClosing != 1000.3 || p.Difference != 0 {
		t.Fatalf("without a closing balance = %+v", p)
	}
	if p = draft(855.29, number(1000.3)); p.Ready || p.Difference != -0.01 {
		t.Fatalf("a cent off = %+v", p)
	}
	if p = draft(855.3, number(1000)); p.Ready {
		t.Fatalf("a closing balance the lines do not reach = %+v", p)
	}
	statement[1].LedgerID = ""
	if p = draft(855.3, number(1000.3)); p.Ready || p.UnmatchedLines != 1 {
		t.Fatalf("an unmatched line = %+v", p)
	}
}
