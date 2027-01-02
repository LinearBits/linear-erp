package service

import (
	"context"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func day(s string) time.Time {
	d, _ := time.Parse("2006-01-02", s)
	return d
}

// Suggestions pair equal amounts within a week, nearest dates first, each
// line once; matched lines are not suggested.
func TestSuggestBankMatches(t *testing.T) {
	statement := []types.BankStatementLine{
		{ID: "s1", StatementDate: day("2026-09-10"), Amount: 100},
		{ID: "s2", StatementDate: day("2026-09-11"), Amount: 100},
		{ID: "s3", StatementDate: day("2026-09-30"), Amount: 100},
		{ID: "s4", StatementDate: day("2026-09-12"), Amount: -45.5},
		{ID: "s5", StatementDate: day("2026-09-12"), Amount: 70, LedgerID: "l9"},
	}
	ledger := []types.BankLedgerLine{
		{LedgerID: "l1", Date: day("2026-09-11"), Amount: 100},
		{LedgerID: "l2", Date: day("2026-09-09"), Amount: 100},
		{LedgerID: "l3", Date: day("2026-09-13"), Amount: -45.5},
		{LedgerID: "l4", Date: day("2026-09-12"), Amount: 70},
		{LedgerID: "l9", Date: day("2026-09-12"), Amount: 70, MatchedLineID: "s5"},
	}
	got := map[string]string{}
	for _, s := range suggestBankMatches(statement, ledger, 2) {
		got[s.StatementLineID] = s.LedgerID
	}
	want := map[string]string{"s2": "l1", "s1": "l2", "s4": "l3"}
	if len(got) != len(want) {
		t.Fatalf("suggestions = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("suggestions = %v, want %v", got, want)
		}
	}
}

func referenceBankMatches(statement []types.BankStatementLine, ledger []types.BankLedgerLine, decimals int) []types.BankMatchSuggestion {
	type pair struct {
		line, ledger int
		gap          time.Duration
	}
	var pairs []pair
	for i, st := range statement {
		if st.LedgerID != "" {
			continue
		}
		for j, l := range ledger {
			if l.MatchedLineID != "" || money.ToMinor(l.Amount, decimals) != money.ToMinor(st.Amount, decimals) {
				continue
			}
			gap := st.StatementDate.Sub(l.Date)
			if gap < 0 {
				gap = -gap
			}
			if gap <= bankMatchDays*24*time.Hour {
				pairs = append(pairs, pair{i, j, gap})
			}
		}
	}
	sort.SliceStable(pairs, func(a, b int) bool { return pairs[a].gap < pairs[b].gap })
	usedLine, usedLedger := map[int]bool{}, map[int]bool{}
	out := []types.BankMatchSuggestion{}
	for _, p := range pairs {
		if usedLine[p.line] || usedLedger[p.ledger] {
			continue
		}
		usedLine[p.line], usedLedger[p.ledger] = true, true
		out = append(out, types.BankMatchSuggestion{StatementLineID: statement[p.line].ID, LedgerID: ledger[p.ledger].LedgerID})
	}
	return out
}

func TestSuggestBankMatchesUsesCalendarDates(t *testing.T) {
	statement := []types.BankStatementLine{{ID: "s1", StatementDate: day("2026-09-10"), Amount: 100}}
	ledger := []types.BankLedgerLine{
		{LedgerID: "previous", Date: day("2026-09-09").Add(time.Hour), Amount: 100},
		{LedgerID: "same", Date: day("2026-09-10").Add(23 * time.Hour), Amount: 100},
	}
	got := suggestBankMatches(statement, ledger, 2)
	if len(got) != 1 || got[0].LedgerID != "same" {
		t.Fatalf("same calendar date should rank first: %v", got)
	}
	ledger = []types.BankLedgerLine{{LedgerID: "seventh-day", Date: day("2026-09-17").Add(23 * time.Hour), Amount: 100}}
	got = suggestBankMatches(statement, ledger, 2)
	if len(got) != 1 || got[0].LedgerID != "seventh-day" {
		t.Fatalf("last calendar day should be included: %v", got)
	}
}

func TestSuggestBankMatchesSkipsUnrepresentableAmounts(t *testing.T) {
	statement := []types.BankStatementLine{
		{ID: "huge", StatementDate: day("2026-09-10"), Amount: 1e20},
		{ID: "nonfinite", StatementDate: day("2026-09-10"), Amount: math.NaN()},
		{ID: "valid", StatementDate: day("2026-09-10"), Amount: 25},
	}
	ledger := []types.BankLedgerLine{
		{LedgerID: "different-huge", Date: day("2026-09-10"), Amount: 1e21},
		{LedgerID: "zero", Date: day("2026-09-10"), Amount: 0},
		{LedgerID: "valid", Date: day("2026-09-10"), Amount: 25},
	}
	got := suggestBankMatches(statement, ledger, 2)
	if len(got) != 1 || got[0].StatementLineID != "valid" || got[0].LedgerID != "valid" {
		t.Fatalf("invalid amounts produced suggestions: %v", got)
	}
}

func TestSuggestBankMatchesPreservesNearestDateAndInputOrder(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	base := day("2026-09-01")
	amounts := []float64{100, 100, -45.5, 0}
	for trial := 0; trial < 200; trial++ {
		statement := make([]types.BankStatementLine, rng.Intn(15))
		ledger := make([]types.BankLedgerLine, rng.Intn(15))
		for i := range statement {
			statement[i] = types.BankStatementLine{
				ID: "s" + strconv.Itoa(i), StatementDate: base.AddDate(0, 0, rng.Intn(20)), Amount: amounts[rng.Intn(len(amounts))],
			}
			if rng.Intn(7) == 0 {
				statement[i].LedgerID = "matched"
			}
		}
		for i := range ledger {
			ledger[i] = types.BankLedgerLine{
				LedgerID: "l" + strconv.Itoa(i), Date: base.AddDate(0, 0, rng.Intn(20)), Amount: amounts[rng.Intn(len(amounts))],
			}
			if rng.Intn(7) == 0 {
				ledger[i].MatchedLineID = "matched"
			}
		}
		got := suggestBankMatches(statement, ledger, 2)
		want := referenceBankMatches(statement, ledger, 2)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("trial %d: got=%v want=%v", trial, got, want)
		}
	}
}

func TestSuggestBankMatchesReservesDuplicateReferencesBeforeFallback(t *testing.T) {
	t.Parallel()
	date := day("2026-09-10")
	statement := []types.BankStatementLine{
		{ID: "fallback", StatementDate: date, Amount: 1.005},
		{ID: "first", StatementDate: date, Amount: 1.01, Reference: " PAY "},
		{ID: "second", StatementDate: date, Amount: 1.01, Reference: "Pay"},
		{ID: "third", StatementDate: date, Amount: 1.01, Reference: "pay"},
	}
	ledger := []types.BankLedgerLine{
		{LedgerID: "later", Date: date.AddDate(0, 0, 1), Amount: 1.01, Reference: "pay"},
		{LedgerID: "first", Date: date, Amount: 1.005, Reference: "pay"},
		{LedgerID: "second", Date: date, Amount: 1.01, Reference: "pay"},
		{LedgerID: "other", Date: date, Amount: 1.01, Reference: "other"},
		{LedgerID: "earlier", Date: date.AddDate(0, 0, -1), Amount: 1.01, Reference: "pay"},
	}
	want := []types.BankMatchSuggestion{
		{StatementLineID: "first", LedgerID: "first"},
		{StatementLineID: "second", LedgerID: "second"},
		{StatementLineID: "third", LedgerID: "earlier"},
		{StatementLineID: "fallback", LedgerID: "other"},
	}
	if got := suggestBankMatches(statement, ledger, 2); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func BenchmarkSuggestBankMatchesDistinctAmounts(b *testing.B) {
	const n = 1000
	statement := make([]types.BankStatementLine, n)
	ledger := make([]types.BankLedgerLine, n)
	date := day("2026-09-10")
	for i := range statement {
		id := strconv.Itoa(i)
		amount := float64(i + 1)
		statement[i] = types.BankStatementLine{ID: "s" + id, StatementDate: date, Amount: amount}
		ledger[i] = types.BankLedgerLine{LedgerID: "l" + id, Date: date, Amount: amount}
	}
	for _, tc := range []struct {
		name string
		want int
	}{
		{"paired", n},
		{"unpaired", 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			if tc.want == 0 {
				for i := range ledger {
					ledger[i].Amount = -statement[i].Amount
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				if got := len(suggestBankMatches(statement, ledger, 2)); got != tc.want {
					b.Fatalf("matched %d lines, want %d", got, tc.want)
				}
			}
		})
	}
}

func BenchmarkSuggestBankMatchesDense(b *testing.B) {
	const n = 1000
	statement := make([]types.BankStatementLine, n)
	ledger := make([]types.BankLedgerLine, n)
	for i := 0; i < n; i++ {
		statement[i] = types.BankStatementLine{ID: "s" + strconv.Itoa(i), StatementDate: day("2026-09-10"), Amount: 100}
		ledger[i] = types.BankLedgerLine{LedgerID: "l" + strconv.Itoa(i), Date: day("2026-09-10"), Amount: 100}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		suggestBankMatches(statement, ledger, 2)
	}
}

func BenchmarkSuggestBankMatchesDenseReferences(b *testing.B) {
	const n = 2500
	statement := make([]types.BankStatementLine, n)
	ledger := make([]types.BankLedgerLine, n)
	date := day("2026-09-10")
	for i := range statement {
		id := strconv.Itoa(i)
		statement[i] = types.BankStatementLine{ID: "s" + id, StatementDate: date, Amount: 100, Reference: "PAY-" + strconv.Itoa(n-1-i)}
		ledger[i] = types.BankLedgerLine{LedgerID: "l" + id, Date: date, Amount: 100, Reference: "pay-" + id}
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(suggestBankMatches(statement, ledger, 2)) != n {
			b.Fatal("the statement and ledger should match completely")
		}
	}
}

type bankStatementRepo struct {
	*stubFinanceRepo
	inserted []types.BankStatementLine
	hashes   map[string]bool
}

func (r *bankStatementRepo) InsertBankStatementLines(_ context.Context, _, _ string, lines []types.BankStatementLine) (int, error) {
	added := 0
	for _, l := range lines {
		if r.hashes[l.LineHash] {
			continue
		}
		r.hashes[l.LineHash] = true
		r.inserted = append(r.inserted, l)
		added++
	}
	return added, nil
}

// A statement imported twice adds its lines once; two identical lines on the
// same day are two lines; lines need a date and a non-zero amount, and the
// account must be an asset account of the company.
func TestImportBankStatement(t *testing.T) {
	mock := newCompanyMock()
	mock.Seed("Account", map[string]any{"id": "bank", "tenant_id": "t1", "company_id": "c1", "account_type": "asset", "account_subtype": "bank", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "sales", "tenant_id": "t1", "company_id": "c1", "account_type": "revenue", "is_active": true})
	repo := &bankStatementRepo{stubFinanceRepo: &stubFinanceRepo{entityRepo: crud.NewCRUDPort(mock)}, hashes: map[string]bool{}}
	svc, _ := newHookTestService(t, mock, repo.stubFinanceRepo)
	svc.financeRepo = repo
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	lines := []types.BankStatementLineInput{
		{Date: "2026-09-10", Description: "Coffee", Amount: -3.5},
		{Date: "2026-09-10", Description: "Coffee", Amount: -3.5},
		{Date: "2026-09-11", Reference: "INV-1", Description: "Customer", Amount: 250},
	}
	out, err := svc.ImportBankStatement(ctx, types.ImportBankStatementRequest{AccountID: "bank", Lines: lines})
	if err != nil || out.Imported != 3 || out.Skipped != 0 {
		t.Fatalf("first import = %+v, %v", out, err)
	}
	out, err = svc.ImportBankStatement(ctx, types.ImportBankStatementRequest{AccountID: "bank", Lines: append(lines, types.BankStatementLineInput{Date: "2026-09-12", Amount: 9})})
	if err != nil || out.Imported != 1 || out.Skipped != 3 {
		t.Fatalf("overlapping import = %+v, %v", out, err)
	}
	for name, req := range map[string]types.ImportBankStatementRequest{
		"revenue account":    {AccountID: "sales", Lines: lines},
		"unknown account":    {AccountID: "nope", Lines: lines},
		"no lines":           {AccountID: "bank"},
		"bad date":           {AccountID: "bank", Lines: []types.BankStatementLineInput{{Date: "10/09/2026", Amount: 1}}},
		"zero amount":        {AccountID: "bank", Lines: []types.BankStatementLineInput{{Date: "2026-09-10"}}},
		"unmatchable amount": {AccountID: "bank", Lines: []types.BankStatementLineInput{{Date: "2026-09-10", Amount: 1e20}}},
	} {
		if _, err := svc.ImportBankStatement(ctx, req); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A bank line that carries a payment number is suggested against the ledger
// line of that payment, not an earlier line of the same amount.
func TestSuggestBankMatchesPrefersTheSameReference(t *testing.T) {
	statement := []types.BankStatementLine{
		{ID: "deposit", StatementDate: day("2026-10-08"), Reference: "PAY-3B9B", Amount: 100},
		{ID: "other", StatementDate: day("2026-10-08"), Amount: 100},
	}
	ledger := []types.BankLedgerLine{
		{LedgerID: "reversal", Date: day("2026-10-08"), Amount: 100},
		{LedgerID: "payment", Date: day("2026-10-08"), Reference: "pay-3b9b", Amount: 100},
	}
	got := map[string]string{}
	for _, s := range suggestBankMatches(statement, ledger, 2) {
		got[s.StatementLineID] = s.LedgerID
	}
	if got["deposit"] != "payment" || got["other"] != "reversal" {
		t.Fatalf("suggestions = %v, want deposit→payment and other→reversal", got)
	}
}

// Receivables or inventory are assets too, but there is no statement to
// reconcile them against.
func TestBankAccountRequiresCashOrBankSubtype(t *testing.T) {
	mock := newCompanyMock()
	mock.Seed("Account", map[string]any{"id": "ar", "tenant_id": "t1", "company_id": "c1", "account_type": "asset", "account_subtype": "accounts_receivable", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "till", "tenant_id": "t1", "company_id": "c1", "account_type": "asset", "account_subtype": "cash", "is_active": true})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	if err := svc.bankAccount(ctx, "c1", "ar"); err == nil {
		t.Fatalf("receivables account: got %v, want validation error", err)
	}
	if err := svc.bankAccount(ctx, "c1", "till"); err != nil {
		t.Fatalf("cash account: %v", err)
	}
}
