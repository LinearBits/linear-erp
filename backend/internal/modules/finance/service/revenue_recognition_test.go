package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// revenueTestRepo keeps revenue schedules in memory and writes each posted
// journal's ledger lines where journalLines reads them.
type revenueTestRepo struct {
	*stubFinanceRepo
	lines       []types.RevenueScheduleLine
	costCenters []types.CostCenter
	seq         int
}

func (r *revenueTestRepo) CostCenters(_ context.Context, _, _ string) ([]types.CostCenter, error) {
	return r.costCenters, nil
}

func (r *revenueTestRepo) CreateJournalWithEntries(ctx context.Context, j *types.Journal, entries []types.TransactionLedger) error {
	if err := r.stubFinanceRepo.CreateJournalWithEntries(ctx, j, entries); err != nil {
		return err
	}
	for i, e := range entries {
		if _, err := r.entityRepo.Create(ctx, "TransactionLedger", map[string]any{
			"id": fmt.Sprintf("%s-%d", j.ID, i), "tenant_id": j.TenantID, "company_id": j.CompanyID, "journal_id": j.ID,
			"account_id": e.AccountID, "debit": e.Debit, "credit": e.Credit, "cost_center_id": e.CostCenterID, "status": "posted",
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *revenueTestRepo) InsertRevenueScheduleLines(_ context.Context, lines []types.RevenueScheduleLine) (int, error) {
	n := 0
	for _, l := range lines {
		dup := false
		for _, e := range r.lines {
			if e.SourceType == l.SourceType && e.SourceID == l.SourceID && e.LineNo == l.LineNo {
				dup = true
			}
		}
		if dup {
			continue
		}
		r.seq++
		l.ID = fmt.Sprintf("rsl-%02d", r.seq)
		r.lines = append(r.lines, l)
		n++
	}
	return n, nil
}

func (r *revenueTestRepo) filter(keep func(types.RevenueScheduleLine) bool) []types.RevenueScheduleLine {
	var out []types.RevenueScheduleLine
	for _, l := range r.lines {
		if keep(l) {
			out = append(out, l)
		}
	}
	return out
}

func (r *revenueTestRepo) RevenueScheduleLinesOfInvoice(_ context.Context, _, _, invoiceID string, _ bool) ([]types.RevenueScheduleLine, error) {
	return r.filter(func(l types.RevenueScheduleLine) bool { return l.InvoiceID == invoiceID }), nil
}

func (r *revenueTestRepo) RevenueScheduleLinesOfSource(_ context.Context, _, _, sourceType, sourceID string, _ bool) ([]types.RevenueScheduleLine, error) {
	return r.filter(func(l types.RevenueScheduleLine) bool { return l.SourceType == sourceType && l.SourceID == sourceID }), nil
}

func (r *revenueTestRepo) RevenueScheduleLinesOfInvoices(_ context.Context, _, _ string, ids []string) ([]types.RevenueScheduleLine, error) {
	return r.filter(func(l types.RevenueScheduleLine) bool {
		for _, id := range ids {
			if l.InvoiceID == id {
				return true
			}
		}
		return false
	}), nil
}

func (r *revenueTestRepo) RevenueScheduleLinesFrom(_ context.Context, _, _ string, from time.Time, _ int) ([]types.RevenueScheduleLine, error) {
	return r.filter(func(l types.RevenueScheduleLine) bool { return !l.RecognitionDate.Before(from) }), nil
}

func (r *revenueTestRepo) RevenueScheduleTotals(_ context.Context, _, _ string, _ []string) (map[string]float64, error) {
	out := map[string]float64{}
	for _, l := range r.lines {
		out[l.Status] += l.Amount
	}
	return out, nil
}

func (r *revenueTestRepo) line(id string) *types.RevenueScheduleLine {
	for i := range r.lines {
		if r.lines[i].ID == id {
			return &r.lines[i]
		}
	}
	return nil
}

func (r *revenueTestRepo) LockRevenueScheduleLine(_ context.Context, _, _, id string) (*types.RevenueScheduleLine, error) {
	if l := r.line(id); l != nil {
		cp := *l
		return &cp, nil
	}
	return nil, nil
}

func (r *revenueTestRepo) MarkRevenueScheduleLineRecognized(_ context.Context, _, _, id, journalID string) error {
	l := r.line(id)
	if l == nil || l.Status != revenueLinePending {
		return fmt.Errorf("line %s is not pending", id)
	}
	l.Status, l.JournalID = revenueLineRecognized, journalID
	return nil
}

func (r *revenueTestRepo) CloseRevenueScheduleLines(_ context.Context, _, _ string, ids []string, reversalJournalID string) error {
	for _, id := range ids {
		l := r.line(id)
		switch {
		case l == nil:
		case l.Status == revenueLinePending:
			l.Status = revenueLineCancelled
		case l.Status == revenueLineRecognized && reversalJournalID != "":
			l.Status, l.ReversalJournalID = revenueLineReversed, reversalJournalID
		}
	}
	return nil
}

func (r *revenueTestRepo) DueRevenueScheduleLineIDs(_ context.Context, _, _ string, day time.Time, limit int) ([]string, error) {
	due := r.filter(func(l types.RevenueScheduleLine) bool {
		return l.Status == revenueLinePending && !l.RecognitionDate.After(day)
	})
	sort.SliceStable(due, func(i, j int) bool { return due[i].RecognitionDate.Before(due[j].RecognitionDate) })
	var ids []string
	for _, l := range due {
		if len(ids) < limit {
			ids = append(ids, l.ID)
		}
	}
	return ids, nil
}

func (r *revenueTestRepo) byStatus(status string) []types.RevenueScheduleLine {
	return r.filter(func(l types.RevenueScheduleLine) bool { return l.Status == status })
}

func (r *revenueTestRepo) journalsOfType(journalType string) []*types.Journal {
	var out []*types.Journal
	for _, j := range r.journals {
		if j.JournalType == journalType {
			out = append(out, j)
		}
	}
	return out
}

var revenueTestAccounts = map[string]string{
	"accounts_receivable": "ar", "sales_revenue": "rev", "sales_returns": "ret",
	"sales_tax_payable": "tax", "deferred_revenue": "def",
}

// An annual invoice: 1,150 billed, 1,000 of it revenue (net of 150 tax).
func deferredTestInvoice(extra map[string]any) map[string]any {
	inv := map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1", "invoice_type": "sales",
		"customer_id": "cu", "total": 1150.0, "tax": 150.0, "status": "sent", "invoice_date": "2027-01-01",
		"revenue_recognition": "deferred", "service_period_start": "2027-01-01", "service_period_end": "2027-12-31",
	}
	for k, v := range extra {
		inv[k] = v
	}
	return inv
}

func newRevenueTestService(t *testing.T, accounts map[string]string, invoices ...map[string]any) (*DefaultService, *revenueTestRepo, context.Context) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	for _, inv := range invoices {
		mock.Seed("Invoice", inv)
	}
	stub := &stubFinanceRepo{accountsByType: accounts}
	svc, ctx := newHookTestService(t, mock, stub)
	repo := &revenueTestRepo{stubFinanceRepo: stub}
	svc.financeRepo = repo
	return svc, repo, ctx
}

func ledgerSides(entries []types.TransactionLedger) map[string][2]float64 {
	got := map[string][2]float64{}
	for _, e := range entries {
		v := got[e.AccountID]
		got[e.AccountID] = [2]float64{v[0] + e.Debit, v[1] + e.Credit}
	}
	return got
}

func sumMinor(lines []types.RevenueScheduleLine) int64 {
	var total int64
	for _, l := range lines {
		total += money.ToMinor(l.Amount, 2)
	}
	return total
}

func TestImmediateInvoiceJournalIsUnchanged(t *testing.T) {
	for _, mode := range []any{nil, "immediate"} {
		inv := deferredTestInvoice(map[string]any{"revenue_recognition": mode, "service_period_start": nil, "service_period_end": nil})
		svc, repo, ctx := newRevenueTestService(t, revenueTestAccounts, inv)
		if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-1"}); err != nil {
			t.Fatalf("%v: %v", mode, err)
		}
		got := ledgerSides(repo.createdEntries)
		if len(got) != 3 || got["ar"] != [2]float64{1150, 0} || got["rev"] != [2]float64{0, 1000} || got["tax"] != [2]float64{0, 150} {
			t.Fatalf("%v: invoice lines = %v", mode, got)
		}
		if err := svc.revenueScheduleAfterSave(ctx, "inv-1", map[string]any{"status": "sent"}, false); err != nil {
			t.Fatal(err)
		}
		if len(repo.lines) != 0 {
			t.Fatalf("%v: an immediate invoice got a schedule: %+v", mode, repo.lines)
		}
	}
}

func TestDeferredInvoiceCreditsDeferredRevenueAndSpreadsItsNet(t *testing.T) {
	svc, repo, ctx := newRevenueTestService(t, revenueTestAccounts, deferredTestInvoice(nil))
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-1"}); err != nil {
		t.Fatal(err)
	}
	got := ledgerSides(repo.createdEntries)
	if got["ar"] != [2]float64{1150, 0} || got["def"] != [2]float64{0, 1000} || got["tax"] != [2]float64{0, 150} {
		t.Fatalf("invoice lines = %v", got)
	}
	if _, booked := got["rev"]; booked {
		t.Fatalf("a deferred invoice booked revenue on its date: %v", got)
	}
	for i := 0; i < 2; i++ {
		if err := svc.revenueScheduleAfterSave(ctx, "inv-1", map[string]any{"status": "sent"}, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(repo.lines) != 12 {
		t.Fatalf("schedule has %d lines, want 12 (once)", len(repo.lines))
	}
	if sumMinor(repo.lines) != 100000 {
		t.Fatalf("schedule sums to %d minor units, want 100000", sumMinor(repo.lines))
	}
	first, last := repo.lines[0], repo.lines[11]
	if first.Amount != 83.33 || last.Amount != 83.37 {
		t.Fatalf("first/last month = %v/%v, want 83.33/83.37 (the last takes the remainder)", first.Amount, last.Amount)
	}
	if first.RecognitionDate.Format(time.DateOnly) != "2027-01-31" || last.PeriodEnd.Format(time.DateOnly) != "2027-12-31" {
		t.Fatalf("months = %+v .. %+v", first, last)
	}
	if first.RevenueAccountID != "rev" || first.DeferredAccountID != "def" {
		t.Fatalf("accounts = %s/%s", first.RevenueAccountID, first.DeferredAccountID)
	}
}

func TestDeferredInvoiceWithoutDeferredRevenueAccountIsRefused(t *testing.T) {
	accounts := map[string]string{}
	for k, v := range revenueTestAccounts {
		if k != "deferred_revenue" {
			accounts[k] = v
		}
	}
	svc, repo, ctx := newRevenueTestService(t, accounts, deferredTestInvoice(nil))
	_, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-1"})
	if err == nil || apperr.ToCode(err) != apperr.CodeValidation || !strings.Contains(err.Error(), "Deferred revenue") {
		t.Fatalf("err = %v, want a validation error naming the deferred revenue account", err)
	}
	if repo.createdJournal != nil {
		t.Fatal("the invoice was journaled to revenue")
	}
}

func scheduledTestService(t *testing.T, invoices ...map[string]any) (*DefaultService, *revenueTestRepo, context.Context) {
	t.Helper()
	svc, repo, ctx := newRevenueTestService(t, revenueTestAccounts, append([]map[string]any{deferredTestInvoice(nil)}, invoices...)...)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.revenueScheduleAfterSave(ctx, "inv-1", map[string]any{"status": "sent"}, false); err != nil {
		t.Fatal(err)
	}
	return svc, repo, ctx
}

func TestRecognizeDueRevenuePostsDueMonthsOnce(t *testing.T) {
	svc, repo, ctx := scheduledTestService(t)
	now := time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC)
	n, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", now)
	if err != nil || n != 2 {
		t.Fatalf("recognized %d (%v), want January and February", n, err)
	}
	journals := repo.journalsOfType("revenue_recognition")
	if len(journals) != 2 {
		t.Fatalf("%d recognition journals, want 2", len(journals))
	}
	if !strings.HasPrefix(journals[0].DedupeKey, "revenue_recognition:") || journals[0].JournalDate.Format(time.DateOnly) != "2027-01-31" {
		t.Fatalf("journal = %+v", journals[0])
	}
	if got := ledgerSides(repo.createdEntries); got["def"] != [2]float64{83.33, 0} || got["rev"] != [2]float64{0, 83.33} {
		t.Fatalf("recognition lines = %v", got)
	}
	again, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", now)
	if err != nil || again != 0 || len(repo.journalsOfType("revenue_recognition")) != 2 {
		t.Fatalf("rerun recognized %d (%v); journals %d", again, err, len(repo.journalsOfType("revenue_recognition")))
	}
	if got := len(repo.byStatus(revenueLinePending)); got != 10 {
		t.Fatalf("%d months still pending, want 10 (March on)", got)
	}
}

// brokenRevenueLines cannot lock some lines.
type brokenRevenueLines struct {
	*revenueTestRepo
	broken map[string]bool
}

func (r *brokenRevenueLines) LockRevenueScheduleLine(ctx context.Context, tenantID, companyID, id string) (*types.RevenueScheduleLine, error) {
	if r.broken[id] {
		return nil, errors.New("the line cannot be read")
	}
	return r.revenueTestRepo.LockRevenueScheduleLine(ctx, tenantID, companyID, id)
}

func TestRecognizeDueRevenueGoesPastLinesThatFail(t *testing.T) {
	for name, broken := range map[string]int{"one line": 1, "a whole page": 200} {
		t.Run(name, func(t *testing.T) {
			svc, repo, ctx := scheduledTestService(t)
			line := repo.lines[0]
			repo.lines = nil
			bad := &brokenRevenueLines{revenueTestRepo: repo, broken: map[string]bool{}}
			for i := range 250 {
				line.ID, line.LineNo = fmt.Sprintf("due-%03d", i), i
				repo.lines = append(repo.lines, line)
				bad.broken[line.ID] = i < broken
			}
			svc.financeRepo = bad
			n, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC))
			if err == nil || n != 250-broken {
				t.Fatalf("recognized %d (%v), want %d and the failures reported", n, err, 250-broken)
			}
		})
	}
}

func TestVoidingDeferredInvoiceCancelsAndReversesItsSchedule(t *testing.T) {
	svc, repo, ctx := scheduledTestService(t)
	repo.costCenters = []types.CostCenter{{ID: "cc-sales"}}
	if _, err := svc.Repo().Update(ctx, "Invoice", "inv-1", map[string]any{"cost_center_id": "cc-sales"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	merged := deferredTestInvoice(map[string]any{"status": "voided", "cost_center_id": "cc-sales"})
	for i := 0; i < 2; i++ {
		if err := svc.revenueScheduleBeforeVoid(ctx, "inv-1", merged); err != nil {
			t.Fatal(err)
		}
	}
	if len(repo.byStatus(revenueLineReversed)) != 2 || len(repo.byStatus(revenueLineCancelled)) != 10 || len(repo.byStatus(revenueLinePending)) != 0 {
		t.Fatalf("lines after void: %+v", repo.lines)
	}
	reversals := repo.journalsOfType("reversal")
	if len(reversals) != 1 || reversals[0].DedupeKey != "revenue_schedule_void:inv-1" {
		t.Fatalf("reversals = %+v", reversals)
	}
	if got := ledgerSides(repo.createdEntries); got["rev"] != [2]float64{166.66, 0} || got["def"] != [2]float64{0, 166.66} {
		t.Fatalf("reversal lines = %v", got)
	}
	revLines, err := svc.journalLines(ctx, "t1", "c1", reversals[0].ID)
	if err != nil || len(revLines) != 2 {
		t.Fatalf("reversal ledger lines = %+v, err = %v", revLines, err)
	}
	for _, line := range revLines {
		if line["cost_center_id"] != "cc-sales" {
			t.Fatalf("reversal line missing cost_center_id: %+v", line)
		}
	}
	if n, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", time.Date(2027, 12, 31, 12, 0, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("a voided invoice's months were recognised: %d %v", n, err)
	}
}

func TestCreditNoteTakesItsShareOfDeferredRevenue(t *testing.T) {
	note := map[string]any{
		"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1", "invoice_type": "credit_note",
		"customer_id": "cu", "total": 575.0, "tax": 75.0, "status": "sent", "invoice_date": "2027-03-01", "credited_invoice_id": "inv-1",
	}
	svc, repo, ctx := scheduledTestService(t, note)
	if _, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "cn-1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.revenueScheduleAfterSave(ctx, "cn-1", map[string]any{"status": "sent"}, false); err != nil {
		t.Fatal(err)
	}
	credit := repo.filter(func(l types.RevenueScheduleLine) bool { return l.SourceType == revenueSourceCreditNote })
	// Half the invoice: half of the 833.34 still deferred.
	if len(credit) != 10 || sumMinor(credit) != -41667 {
		t.Fatalf("credit note lines = %d summing %d, want 10 summing -41667", len(credit), sumMinor(credit))
	}
	if got := ledgerSides(repo.createdEntries); got["def"] != [2]float64{416.67, 0} || got["ret"] != [2]float64{0, 416.67} {
		t.Fatalf("deferred revenue credited = %v", got)
	}
	n, err := svc.RecognizeDueRevenue(ctx, "t1", "c1", time.Date(2027, 3, 31, 12, 0, 0, 0, time.UTC))
	if err != nil || n != 2 {
		t.Fatalf("March recognized %d lines (%v), want the invoice's and the note's", n, err)
	}
	if err := svc.revenueScheduleBeforeVoid(ctx, "cn-1", map[string]any{
		"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1", "invoice_type": "credit_note",
		"credited_invoice_id": "inv-1", "status": "voided",
	}); err != nil {
		t.Fatal(err)
	}
	for _, l := range credit {
		if got := repo.line(l.ID).Status; got != revenueLineCancelled && got != revenueLineReversed {
			t.Fatalf("credit note line %s is %s after the void", l.ID, got)
		}
	}
	if j, _ := repo.GetJournalByDedupeKey(ctx, "t1", "c1", "revenue_credit_void:cn-1"); j == nil {
		t.Fatal("the credit note's deferred revenue journal was not reversed")
	}
}

func TestRevenueMonthsAndSpread(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse(time.DateOnly, s); return v }
	cases := []struct {
		start, end string
		months     int
		lastWeight float64
	}{
		{"2027-01-01", "2027-12-31", 12, 1},
		{"2027-01-15", "2027-02-14", 1, 1},
		{"2027-01-31", "2027-02-27", 1, 1},
		{"2027-01-01", "2027-02-14", 2, 0.5},
	}
	for _, c := range cases {
		months := revenueMonths(d(c.start), d(c.end))
		if len(months) != c.months || months[len(months)-1].Weight != c.lastWeight || !months[len(months)-1].End.Equal(d(c.end)) {
			t.Fatalf("%s..%s: %+v", c.start, c.end, months)
		}
	}
	parts := spreadMinor(100, []float64{1, 1, 1})
	if parts[0] != 33 || parts[1] != 33 || parts[2] != 34 {
		t.Fatalf("spread = %v", parts)
	}
}

func TestInvoiceRevenueRecognitionFieldsAreChecked(t *testing.T) {
	bad := []map[string]any{
		{"revenue_recognition": "monthly"},
		{"revenue_recognition": "deferred"},
		{"revenue_recognition": "deferred", "invoice_type": "purchase", "service_period_start": "2027-01-01", "service_period_end": "2027-01-31"},
		{"service_period_start": "2027-01-01"},
		{"service_period_start": "2027-02-01", "service_period_end": "2027-01-31"},
	}
	for _, data := range bad {
		if err := invoiceRevenueRecognitionNormalizeCreate(data); err == nil || apperr.ToCode(err) != apperr.CodeValidation {
			t.Fatalf("%v: err = %v", data, err)
		}
	}
	ok := map[string]any{"revenue_recognition": " Deferred ", "service_period_start": "2027-01-01T00:00:00Z", "service_period_end": "2027-01-31"}
	if err := invoiceRevenueRecognitionNormalizeCreate(ok); err != nil || ok["revenue_recognition"] != "deferred" || ok["service_period_start"] != "2027-01-01" {
		t.Fatalf("normalized = %v (%v)", ok, err)
	}
}

func TestIssuedInvoiceKeepsItsRevenueRecognition(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", deferredTestInvoice(nil))
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	err := svc.invoiceRevenueRecognitionNormalizeUpdate(ctx, "inv-1", map[string]any{"revenue_recognition": "immediate"})
	if err == nil || apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("err = %v, want a validation error", err)
	}
	if err := svc.invoiceRevenueRecognitionNormalizeUpdate(ctx, "inv-1", map[string]any{"service_period_end": "2027-12-31"}); err != nil {
		t.Fatalf("an unchanged value must pass: %v", err)
	}
}
