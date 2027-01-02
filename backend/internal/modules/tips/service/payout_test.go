package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	tipstypes "github.com/LinearBits/linear-erp/internal/modules/tips/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func validPayout() tipstypes.PayoutTipsRequest {
	return tipstypes.PayoutTipsRequest{EmployeeID: "emp-1", UpTo: "2026-09-20", Method: "cash", RegisterID: "reg-1", SessionID: "sess-1", IdempotencyKey: "k-1"}
}

func TestNormalizePayoutRequest(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*tipstypes.PayoutTipsRequest)
		wantErr bool
	}{
		{"valid", func(*tipstypes.PayoutTipsRequest) {}, false},
		{"bank method in any case", func(r *tipstypes.PayoutTipsRequest) { r.Method = " Bank " }, false},
		{"missing employee", func(r *tipstypes.PayoutTipsRequest) { r.EmployeeID = "  " }, true},
		{"missing date", func(r *tipstypes.PayoutTipsRequest) { r.UpTo = "" }, true},
		{"not a date", func(r *tipstypes.PayoutTipsRequest) { r.UpTo = "20/09/2026" }, true},
		{"unknown method", func(r *tipstypes.PayoutTipsRequest) { r.Method = "card" }, true},
		{"missing key", func(r *tipstypes.PayoutTipsRequest) { r.IdempotencyKey = "" }, true},
		{"cash without a session", func(r *tipstypes.PayoutTipsRequest) { r.SessionID = "" }, true},
		{"notes too long", func(r *tipstypes.PayoutTipsRequest) { r.Notes = string(make([]byte, 501)) }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validPayout()
			tc.mutate(&req)
			in, err := normalizePayoutRequest(req)
			if tc.wantErr {
				if !apperr.IsBadRequest(err) {
					t.Fatalf("err = %v, want a validation error", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if in.Method != "cash" && in.Method != "bank" {
				t.Fatalf("method = %q", in.Method)
			}
		})
	}
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestSumTips(t *testing.T) {
	cases := []struct {
		name    string
		rows    []tipRow
		want    string
		wantErr bool
	}{
		{"single", []tipRow{{Amount: dec("3.00"), Currency: "USD"}}, "3", false},
		{"sums at cents as the sale journal booked them", []tipRow{
			{Amount: dec("1.0049"), Currency: "USD"}, {Amount: dec("1.0049"), Currency: "usd"}, {Amount: dec("0.335"), Currency: "USD"},
		}, "2.34", false},
		{"mixed currencies", []tipRow{{Amount: dec("1"), Currency: "USD"}, {Amount: dec("1"), Currency: "EUR"}}, "", true},
		{"blank leading currency mixed with JPY", []tipRow{{Amount: dec("1"), Currency: ""}, {Amount: dec("100"), Currency: "JPY"}}, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, cur, err := sumTips(tc.rows)
			if tc.wantErr {
				if !apperr.IsBadRequest(err) {
					t.Fatalf("err = %v, want a validation error", err)
				}
				return
			}
			if err != nil || !got.Equal(dec(tc.want)) || cur != "USD" {
				t.Fatalf("sumTips = %s %s %v, want %s USD", got, cur, err, tc.want)
			}
		})
	}
}

// A three-decimal currency books its tips at fils: paying them at cents left
// the difference in tips payable.
func TestSumTipsKeepsTheCurrencyMinorUnits(t *testing.T) {
	got, cur, err := sumTips([]tipRow{{Amount: dec("0.125"), Currency: "KWD"}, {Amount: dec("1.2504"), Currency: "kwd"}})
	if err != nil || !got.Equal(dec("1.375")) || cur != "KWD" {
		t.Fatalf("sumTips = %s %s %v, want 1.375 KWD", got, cur, err)
	}
	got, _, err = sumTips([]tipRow{{Amount: dec("120.4"), Currency: "JPY"}})
	if err != nil || !got.Equal(dec("120")) {
		t.Fatalf("sumTips = %s %v, want 120", got, err)
	}
}

func TestPayoutJournalLines(t *testing.T) {
	for method, credit := range map[string]string{"cash": acctCash, "bank": acctBank} {
		lines := payoutJournalLines(method, 12.5, "d")
		if len(lines) != 2 ||
			lines[0].AccountID != acctTipsPayable || lines[0].Debit != 12.5 || lines[0].Credit != 0 ||
			lines[1].AccountID != credit || lines[1].Credit != 12.5 || lines[1].Debit != 0 {
			t.Fatalf("%s lines = %+v", method, lines)
		}
	}
}

type fakeStore struct {
	unpaid   []tipRow
	payouts  map[string]payoutSummary
	marked   []paidMark
	journals []string // payout/journal pairs setPayoutJournal linked
	// pendingJournal are the paid entries that still lack a journal, per payout.
	pendingJournal map[string][]map[string]any
}

func (f *fakeStore) setPayoutJournal(_ context.Context, tenantID, companyID, payoutID, journalID string) ([]map[string]any, error) {
	f.journals = append(f.journals, tenantID+"/"+companyID+"/"+payoutID+"="+journalID)
	linked := f.pendingJournal[payoutID]
	delete(f.pendingJournal, payoutID)
	for _, tip := range linked {
		tip["payout_journal_id"] = journalID
	}
	return linked, nil
}

func (f *fakeStore) lockUnpaid(context.Context, string, string, string, time.Time) ([]tipRow, error) {
	return f.unpaid, nil
}

func (f *fakeStore) lockPayout(_ context.Context, _, _, id string) (payoutSummary, bool, error) {
	p, ok := f.payouts[id]
	return p, ok, nil
}

func (f *fakeStore) markPaid(_ context.Context, m paidMark) ([]map[string]any, error) {
	f.marked = append(f.marked, m)
	paid := make([]map[string]any, 0, len(f.unpaid))
	for _, tip := range f.unpaid {
		paid = append(paid, map[string]any{
			"id": tip.ID, "tenant_id": m.TenantID, "company_id": m.CompanyID, "amount": tip.Amount.InexactFloat64(),
			"tip_date": "2026-09-19", "status": tipstypes.StatusPaid, "payout_id": m.PayoutID, "payout_method": m.Method,
		})
	}
	return paid, nil
}

type fakeFinance struct {
	plugincaps.FinancePostPort
	reqs         []plugincaps.JournalEntryRequest
	refuse       bool
	emptyJournal bool
}

func (f *fakeFinance) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	f.reqs = append(f.reqs, req)
	if f.refuse {
		return plugincaps.JournalPostResult{ValidationErrors: []string{"closed period"}}, nil
	}
	if f.emptyJournal {
		return plugincaps.JournalPostResult{Posted: true}, nil
	}
	return plugincaps.JournalPostResult{Posted: true, EntryID: "jr-1"}, nil
}

func (f *fakeFinance) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

// fakeDrawer records the cash movements a cash payout makes.
type fakeDrawer struct {
	reqs []plugincaps.AdjustRegisterCashOpsRequest
}

func (d *fakeDrawer) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	d.reqs = append(d.reqs, req)
	return nil, nil
}

func payoutService(store *fakeStore, fin *fakeFinance) *Service {
	return payoutServiceWithDrawer(store, fin, &fakeDrawer{})
}

func payoutServiceWithDrawer(store *fakeStore, fin *fakeFinance, drawer *fakeDrawer) *Service {
	return &Service{
		store:   store,
		finance: fin,
		posOps:  drawer,
		txMgr:   testutil.NoOpTxManager{},
		now:     func() time.Time { return time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC) },
		crud:    crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		authz:   authztest.RealAuthorizationPort(),
	}
}

func payoutCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: "u-1"})
}

func TestPayoutTips(t *testing.T) {
	t.Run("replay refuses a change in payout method", func(t *testing.T) {
		req := validPayout()
		req.Method = "bank"
		ctx := payoutCtx()
		scope := tenant.FromContext(ctx)
		id := payoutID(scope.TenantID, scope.CompanyID, req.IdempotencyKey)
		store := &fakeStore{payouts: map[string]payoutSummary{id: {EmployeeID: req.EmployeeID, Method: "cash"}}}
		finance := &fakeFinance{}
		if _, err := payoutService(store, finance).PayoutTips(ctx, req); apperr.ToCode(err) != apperr.CodeConflict || len(finance.reqs) != 0 {
			t.Fatalf("changed method replay: error=%v journal attempts=%d", err, len(finance.reqs))
		}
	})
	t.Run("pays the locked entries and posts the journal", func(t *testing.T) {
		store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("2.50"), Currency: "USD"}, {ID: "b", Amount: dec("1.25"), Currency: "USD"}}}
		fin := &fakeFinance{}
		req := validPayout()
		req.Method = "bank"
		out, err := payoutService(store, fin).PayoutTips(payoutCtx(), req)
		if err != nil {
			t.Fatal(err)
		}
		if out.Count != 2 || out.Total != 3.75 || out.Currency != "USD" || out.JournalID != "jr-1" || out.Idempotent {
			t.Fatalf("out = %+v", out)
		}
		if out.PayoutID != payoutID("t-1", "c-1", "k-1") {
			t.Fatalf("payout id = %q", out.PayoutID)
		}
		if len(fin.reqs) != 1 || fin.reqs[0].DedupeKey != "tip_payout:"+out.PayoutID || fin.reqs[0].Lines[1].AccountID != acctBank {
			t.Fatalf("journal = %+v", fin.reqs)
		}
		if len(store.marked) != 1 || len(store.marked[0].IDs) != 2 || store.marked[0].PaidBy != "u-1" || store.marked[0].Method != "bank" {
			t.Fatalf("marked = %+v", store.marked)
		}
	})

	t.Run("a cash payout takes the cash out of the paying session's drawer", func(t *testing.T) {
		store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("4"), Currency: "USD"}}}
		drawer := &fakeDrawer{}
		out, err := payoutServiceWithDrawer(store, &fakeFinance{}, drawer).PayoutTips(payoutCtx(), validPayout())
		if err != nil {
			t.Fatal(err)
		}
		if len(drawer.reqs) != 1 || drawer.reqs[0].Type != "tip_payout" || drawer.reqs[0].Amount != 4 ||
			drawer.reqs[0].SessionID != "sess-1" || drawer.reqs[0].ReferenceID != out.PayoutID {
			t.Fatalf("drawer movements = %+v", drawer.reqs)
		}
	})

	t.Run("no unpaid tips is a validation error", func(t *testing.T) {
		fin := &fakeFinance{}
		_, err := payoutService(&fakeStore{}, fin).PayoutTips(payoutCtx(), validPayout())
		if !apperr.IsBadRequest(err) || len(fin.reqs) != 0 {
			t.Fatalf("err = %v, journals = %d", err, len(fin.reqs))
		}
	})

	t.Run("a retry returns the first payout", func(t *testing.T) {
		id := payoutID("t-1", "c-1", "k-1")
		store := &fakeStore{payouts: map[string]payoutSummary{id: {EmployeeID: "emp-1", Count: 3, Total: dec("9"), Currency: "USD", JournalID: "jr-0"}}}
		fin := &fakeFinance{}
		out, err := payoutService(store, fin).PayoutTips(payoutCtx(), validPayout())
		if err != nil {
			t.Fatal(err)
		}
		if !out.Idempotent || out.Count != 3 || out.Total != 9 || out.JournalID != "jr-0" || len(fin.reqs) != 0 || len(store.marked) != 0 {
			t.Fatalf("out = %+v journals=%d marked=%d", out, len(fin.reqs), len(store.marked))
		}
	})

	t.Run("a retry reports the first payout at the currency's minor units", func(t *testing.T) {
		id := payoutID("t-1", "c-1", "k-1")
		store := &fakeStore{payouts: map[string]payoutSummary{id: {EmployeeID: "emp-1", Count: 2, Total: dec("1.3750"), Currency: "KWD"}}}
		out, err := payoutService(store, &fakeFinance{}).PayoutTips(payoutCtx(), validPayout())
		if err != nil {
			t.Fatal(err)
		}
		if !out.Idempotent || out.Total != 1.375 {
			t.Fatalf("out = %+v", out)
		}
	})

	t.Run("a key reused for another employee conflicts", func(t *testing.T) {
		id := payoutID("t-1", "c-1", "k-1")
		store := &fakeStore{payouts: map[string]payoutSummary{id: {EmployeeID: "emp-2", Count: 1, Total: dec("1")}}}
		_, err := payoutService(store, &fakeFinance{}).PayoutTips(payoutCtx(), validPayout())
		if !apperr.IsConflict(err) {
			t.Fatalf("err = %v, want conflict", err)
		}
	})

	t.Run("a refused journal marks nothing paid", func(t *testing.T) {
		store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("2"), Currency: "USD"}}}
		_, err := payoutService(store, &fakeFinance{refuse: true}).PayoutTips(payoutCtx(), validPayout())
		if !apperr.IsBadRequest(err) || len(store.marked) != 0 {
			t.Fatalf("err = %v, marked = %d", err, len(store.marked))
		}
	})

	t.Run("a posted journal without an id marks nothing paid", func(t *testing.T) {
		store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("2"), Currency: "USD"}}}
		_, err := payoutService(store, &fakeFinance{emptyJournal: true}).PayoutTips(payoutCtx(), validPayout())
		if !apperr.IsBadRequest(err) || len(store.marked) != 0 {
			t.Fatalf("err = %v, marked = %d", err, len(store.marked))
		}
	})

	t.Run("requires company scope", func(t *testing.T) {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1"})
		_, err := payoutService(&fakeStore{}, &fakeFinance{}).PayoutTips(ctx, validPayout())
		if err == nil {
			t.Fatal("expected an error without a company")
		}
	})
}

type companyZone string

func (z companyZone) Get(context.Context, string, string) (map[string]any, error) {
	return map[string]any{"timezone": string(z)}, nil
}

// 23:30 UTC on Sep 30 is already Oct 1 in Cairo: the payout journal is dated
// on the company's day (and so in its period), like the sale that booked the tips.
func TestPayoutJournalIsDatedOnTheCompanyDay(t *testing.T) {
	store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("2"), Currency: "USD"}}}
	fin := &fakeFinance{}
	svc := payoutService(store, fin)
	svc.now = func() time.Time { return time.Date(2026, 9, 30, 23, 30, 0, 0, time.UTC) }
	svc.companies = companyZone("Africa/Cairo")
	req := validPayout()
	req.Method = "bank"
	if _, err := svc.PayoutTips(payoutCtx(), req); err != nil {
		t.Fatal(err)
	}
	if len(fin.reqs) != 1 || fin.reqs[0].Date.Format(time.DateOnly) != "2026-10-01" {
		t.Fatalf("journal requests = %+v, want one dated 2026-10-01", fin.reqs)
	}
}

type recordingOutbox struct{ events []events.Event }

func (o *recordingOutbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}

// deferringService is the tips service as New wires it, over a registry
// without finance: the payout journal goes on the outbox.
func deferringService(store *fakeStore, drawer *fakeDrawer, outbox *recordingOutbox) *Service {
	svc := payoutServiceWithDrawer(store, &fakeFinance{}, drawer)
	svc.finance = journalpost.DeferringPost(pluginkit.NewServiceRegistry(), outbox)
	return svc
}

func TestPayoutTipsDefersTheJournalWithoutFinance(t *testing.T) {
	store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("2.50"), Currency: "USD"}, {ID: "b", Amount: dec("1.25"), Currency: "USD"}}}
	drawer := &fakeDrawer{}
	outbox := &recordingOutbox{}
	out, err := deferringService(store, drawer, outbox).PayoutTips(payoutCtx(), validPayout())
	if err != nil {
		t.Fatal(err)
	}
	if !out.JournalPending || out.JournalID != "" || out.Count != 2 || out.Total != 3.75 || out.Idempotent {
		t.Fatalf("out = %+v, want a paid payout whose journal is pending", out)
	}
	if len(store.marked) != 1 || store.marked[0].JournalID != "" || len(store.marked[0].IDs) != 2 || store.marked[0].PayoutID != out.PayoutID {
		t.Fatalf("marked = %+v, want both entries paid without a journal", store.marked)
	}
	// The cash still leaves the drawer at once.
	if len(drawer.reqs) != 1 || drawer.reqs[0].Amount != 3.75 || drawer.reqs[0].IdempotencyKey != "tip-payout-cash:"+out.PayoutID {
		t.Fatalf("drawer movements = %+v", drawer.reqs)
	}
	if len(outbox.events) != 1 {
		t.Fatalf("outbox = %+v, want the deferred journal request", outbox.events)
	}
	req, err := journalpost.DecodeRequest(outbox.events[0])
	if err != nil || req.SourceType != "tip_payout" || req.SourceID != out.PayoutID || req.Entry.DedupeKey != "tip_payout:"+out.PayoutID ||
		req.Entry.CompanyID != "c-1" || len(req.Entry.Lines) != 2 || req.Entry.Lines[0].Debit != 3.75 {
		t.Fatalf("deferred request = %+v %v", req, err)
	}
	if ev := outbox.events[0]; ev.TenantID != "t-1" || ev.CompanyID != "c-1" {
		t.Fatalf("deferred request scope = %s/%s", ev.TenantID, ev.CompanyID)
	}
}

func TestPayoutTipsReplayOfADeferredPayoutReportsTheJournalPending(t *testing.T) {
	id := payoutID("t-1", "c-1", "k-1")
	store := &fakeStore{payouts: map[string]payoutSummary{id: {EmployeeID: "emp-1", Count: 2, Total: dec("3.75"), Currency: "USD"}}}
	outbox := &recordingOutbox{}
	out, err := deferringService(store, &fakeDrawer{}, outbox).PayoutTips(payoutCtx(), validPayout())
	if err != nil {
		t.Fatal(err)
	}
	if !out.Idempotent || !out.JournalPending || out.JournalID != "" || len(outbox.events) != 0 || len(store.marked) != 0 {
		t.Fatalf("replay = %+v, outbox %d, marked %d", out, len(outbox.events), len(store.marked))
	}

	store.payouts[id] = payoutSummary{EmployeeID: "emp-1", Count: 2, Total: dec("3.75"), Currency: "USD", JournalID: "jr-9"}
	if out, err = deferringService(store, &fakeDrawer{}, outbox).PayoutTips(payoutCtx(), validPayout()); err != nil || out.JournalPending || out.JournalID != "jr-9" {
		t.Fatalf("replay once linked = %+v %v", out, err)
	}
}

// A refusal by finance still fails the payout: deferral is only for finance
// being unavailable.
func TestPayoutTipsStillFailsOnARefusalWhileFinanceResolves(t *testing.T) {
	store := &fakeStore{unpaid: []tipRow{{ID: "a", Amount: dec("2"), Currency: "USD"}}}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinancePost, &fakeFinance{refuse: true})
	outbox := &recordingOutbox{}
	svc := payoutService(store, &fakeFinance{})
	svc.finance = journalpost.DeferringPost(reg, outbox)
	if _, err := svc.PayoutTips(payoutCtx(), validPayout()); !apperr.IsBadRequest(err) || len(store.marked) != 0 || len(outbox.events) != 0 {
		t.Fatalf("err = %v, marked %d, outbox %d", err, len(store.marked), len(outbox.events))
	}
}

func TestRecordPayoutJournal(t *testing.T) {
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	linked := func(id string) map[string]any {
		return map[string]any{"id": id, "status": "paid", "payout_journal_id": "jr-7"}
	}
	store := &fakeStore{pendingJournal: map[string][]map[string]any{"p-1": {linked("a"), linked("b")}}}
	svc := payoutService(store, &fakeFinance{})
	n, err := svc.RecordPayoutJournal(payoutCtx(), " p-1 ", "jr-7")
	if err != nil || n != 2 || len(store.journals) != 1 || store.journals[0] != "t-1/c-1/p-1=jr-7" {
		t.Fatalf("RecordPayoutJournal = %d %v, linked %v", n, err, store.journals)
	}
	// A redelivery finds nothing left to link.
	if n, err = svc.RecordPayoutJournal(payoutCtx(), "p-1", "jr-7"); err != nil || n != 0 {
		t.Fatalf("redelivery = %d %v", n, err)
	}
	told := recorder.Events()
	if len(told) != 2 {
		t.Fatalf("told %d changes, want one for each tip", len(told))
	}
	for _, event := range told {
		if change, status := events.RecordChangeOf(event); change != events.RecordUpdated || status != "" || event.Payload["payout_journal_id"] != "jr-7" {
			t.Fatalf("told %s %q of %v", change, status, event.Payload)
		}
	}
	for _, bad := range [][2]string{{"", "jr-7"}, {"p-1", " "}} {
		if _, err := svc.RecordPayoutJournal(payoutCtx(), bad[0], bad[1]); !apperr.IsBadRequest(err) {
			t.Fatalf("RecordPayoutJournal(%q, %q) = %v, want a validation error", bad[0], bad[1], err)
		}
	}
	if _, err := svc.RecordPayoutJournal(context.Background(), "p-1", "jr-7"); err == nil {
		t.Fatal("expected an error without a company scope")
	}
}
