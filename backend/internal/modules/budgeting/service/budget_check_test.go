package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeBudgetStore struct {
	mode     string
	modeErr  error
	currency string
	defaults defaultBudgetAccounts
	lines    []budgetLine
	linesErr error
	pos      float64
	ledger   map[string]float64 // posted spend by account
	locked   bool
	scopes   []spendScope
}

func (f *fakeBudgetStore) EnforcementSettings(context.Context, string, string) (string, string, error) {
	return f.mode, f.currency, f.modeErr
}

func (f *fakeBudgetStore) DefaultAccounts(context.Context, string, string) (defaultBudgetAccounts, error) {
	return f.defaults, nil
}

func (f *fakeBudgetStore) LinesInForce(_ context.Context, _, _, _ string, _ time.Time, lock bool) ([]budgetLine, error) {
	f.locked = lock
	return f.lines, f.linesErr
}

func (f *fakeBudgetStore) LinesForYear(context.Context, string, string, int) ([]plugincaps.BudgetLineReport, error) {
	return nil, nil
}

func (f *fakeBudgetStore) OpenPurchaseOrders(_ context.Context, s spendScope) (float64, error) {
	f.scopes = append(f.scopes, s)
	return f.pos, nil
}

func (f *fakeBudgetStore) LedgerSpend(_ context.Context, _ spendScope, accountID string) (float64, error) {
	return f.ledger[accountID], nil
}

func noAlerts(budgetAlert) {}

type fakeOutbox struct{ events []events.Event }

func (f *fakeOutbox) Enqueue(_ context.Context, e events.Event) error {
	f.events = append(f.events, e)
	return nil
}

// Service.CheckBudget records the alerts of a document that goes through in
// its transaction's outbox; a refused document records none.
func TestService_CheckBudgetPublishesAlerts(t *testing.T) {
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	line := budgetLine{ID: "bl1", BudgetID: "b1", Name: "Stock", Amount: 1000, PeriodStart: jan, PeriodEnd: dec}
	req := plugincaps.BudgetCheckRequest{
		TenantID: "t1", CompanyID: "c1", DocumentType: plugincaps.BudgetDocPurchaseOrder,
		DocumentID: "po-1", Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: 200,
	}
	for _, tc := range []struct {
		mode      string
		wantErr   bool
		wantEvent bool
	}{
		{mode: "warn", wantEvent: true},
		{mode: "block", wantErr: true},
	} {
		outbox := &fakeOutbox{}
		svc := &Service{deps: depstest.Complete(pluginkit.ServiceDeps{Outbox: outbox}), store: &fakeBudgetStore{
			mode: tc.mode, defaults: defaultBudgetAccounts{Inventory: "inv"}, lines: []budgetLine{line}, pos: 900,
		}}
		_, err := svc.CheckBudget(context.Background(), req)
		if (err != nil) != tc.wantErr {
			t.Fatalf("%s: err = %v", tc.mode, err)
		}
		if !tc.wantEvent {
			if len(outbox.events) != 0 {
				t.Fatalf("%s: events = %+v, want none", tc.mode, outbox.events)
			}
			continue
		}
		if len(outbox.events) != 1 {
			t.Fatalf("%s: events = %+v", tc.mode, outbox.events)
		}
		e := outbox.events[0]
		if e.Type != events.BudgetExceeded || e.EntityID != "b1" || e.Payload["budget_line_id"] != "bl1" || e.TenantID != "t1" || e.CompanyID != "c1" ||
			e.Payload["committed"] != 900.0 || e.Payload["amount"] != 200.0 || e.Payload["document_id"] != "po-1" || e.DedupKey == "" {
			t.Fatalf("event = %+v", e)
		}
	}
}

func TestCheckBudget(t *testing.T) {
	ctx := context.Background()
	defaults := defaultBudgetAccounts{Inventory: "inv", Expense: "exp"}
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	line := budgetLine{ID: "bl1", Name: "Stock 2026", Amount: 1000, PeriodStart: jan, PeriodEnd: dec}
	base := plugincaps.BudgetCheckRequest{
		TenantID: "t1", CompanyID: "c1", DocumentType: plugincaps.BudgetDocPurchaseOrder,
		DocumentID: "po-1", Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	}
	cases := []struct {
		name       string
		store      fakeBudgetStore
		mutate     func(*plugincaps.BudgetCheckRequest)
		amount     float64
		wantErr    bool
		wantOver   bool
		wantWarns  int
		wantLocked bool
		wantAlert  events.Type
	}{
		{name: "within budget, crossing 80% raises a warning", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 300, ledger: map[string]float64{"inv": 200}}, amount: 400, wantAlert: events.BudgetWarning},
		{name: "within budget below 80%", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 300}, amount: 400},
		{name: "already past 80% raises no second warning", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 850}, amount: 100},
		{name: "over budget warns by default", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 300, ledger: map[string]float64{"inv": 500}}, amount: 400, wantOver: true, wantWarns: 1, wantAlert: events.BudgetExceeded},
		{name: "warn mode written in any case", store: fakeBudgetStore{mode: " Warn ", defaults: defaults, lines: []budgetLine{line}, pos: 900}, amount: 200, wantOver: true, wantWarns: 1, wantAlert: events.BudgetExceeded},
		{name: "unknown mode is warn", store: fakeBudgetStore{mode: "strict", defaults: defaults, lines: []budgetLine{line}, pos: 900}, amount: 200, wantOver: true, wantWarns: 1, wantAlert: events.BudgetExceeded},
		{name: "over budget blocks when configured", store: fakeBudgetStore{mode: "block", defaults: defaults, lines: []budgetLine{line}, pos: 900}, amount: 200, wantErr: true, wantOver: true, wantWarns: 1, wantLocked: true, wantAlert: events.BudgetExceeded},
		{name: "block mode written in any case", store: fakeBudgetStore{mode: "BLOCK", defaults: defaults, lines: []budgetLine{line}, pos: 900}, amount: 200, wantErr: true, wantOver: true, wantWarns: 1, wantLocked: true, wantAlert: events.BudgetExceeded},
		{name: "no budget line: nothing checked", store: fakeBudgetStore{mode: "block", defaults: defaults}, amount: 1e9, wantLocked: true},
		{name: "rounding tolerance", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 999.996}, amount: 0.008},
		{name: "one Kuwaiti fils over budget", store: fakeBudgetStore{currency: "KWD", defaults: defaults, lines: []budgetLine{line}, pos: 1000}, amount: 0.001, wantOver: true, wantWarns: 1, wantAlert: events.BudgetExceeded},
		{name: "rounding on a whole-yen budget", store: fakeBudgetStore{currency: "JPY", defaults: defaults, lines: []budgetLine{line}, pos: 1000}, amount: 0.2},
		{name: "an expense account counts its ledger, not purchase orders", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 5000, ledger: map[string]float64{"exp": 950, "inv": 5000}},
			mutate: func(r *plugincaps.BudgetCheckRequest) { r.DocumentType = plugincaps.BudgetDocExpense }, amount: 100, wantOver: true, wantWarns: 1, wantAlert: events.BudgetExceeded},
		{name: "a bill is charged to general expense", store: fakeBudgetStore{defaults: defaults, lines: []budgetLine{line}, pos: 5000, ledger: map[string]float64{"exp": 100}},
			mutate: func(r *plugincaps.BudgetCheckRequest) { r.DocumentType = plugincaps.BudgetDocPurchaseInvoice }, amount: 100},
		{name: "check failure in warn mode lets the document through", store: fakeBudgetStore{defaults: defaults, linesErr: errors.New("db down")}, amount: 100, wantWarns: 1},
		{name: "check failure in block mode fails closed", store: fakeBudgetStore{mode: "block", defaults: defaults, linesErr: errors.New("db down")}, amount: 100, wantErr: true, wantLocked: true},
		{name: "unreadable mode fails closed", store: fakeBudgetStore{modeErr: errors.New("db down"), defaults: defaults}, amount: 100, wantErr: true},
		{name: "zero amount is not checked", store: fakeBudgetStore{mode: "block", defaults: defaults, lines: []budgetLine{line}, pos: 5000}, amount: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			req.Amount = tc.amount
			if tc.mutate != nil {
				tc.mutate(&req)
			}
			store := tc.store
			var alerts []budgetAlert
			res, err := checkBudget(ctx, &store, req, func(a budgetAlert) { alerts = append(alerts, a) })
			if tc.wantAlert == "" && len(alerts) != 0 || tc.wantAlert != "" && (len(alerts) != 1 || alerts[0].Type != tc.wantAlert) {
				t.Fatalf("alerts = %+v, want %q", alerts, tc.wantAlert)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && tc.wantOver && !apperr.IsBadRequest(err) {
				t.Fatalf("over-budget block must be a validation error, got %v", err)
			}
			if res.OverBudget != tc.wantOver || len(res.Warnings) != tc.wantWarns {
				t.Fatalf("result = %+v, want over=%v warnings=%d", res, tc.wantOver, tc.wantWarns)
			}
			if store.locked != tc.wantLocked {
				t.Fatalf("locked = %v, want %v", store.locked, tc.wantLocked)
			}
		})
	}
}

func TestCheckBudgetRejectsNonFiniteSpend(t *testing.T) {
	for _, amount := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, mode := range []string{"warn", "block"} {
			store := &fakeBudgetStore{mode: mode}
			_, err := checkBudget(context.Background(), store, plugincaps.BudgetCheckRequest{
				TenantID: "t1", CompanyID: "c1", Amount: amount,
			}, noAlerts)
			if !apperr.IsBadRequest(err) {
				t.Fatalf("amount=%v mode=%s: expected validation error, got %v", amount, mode, err)
			}
		}
	}
}

func TestCheckBudget_ExcludesTheDocumentAndUsesLinePeriod(t *testing.T) {
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mar := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	store := &fakeBudgetStore{
		defaults: defaultBudgetAccounts{Inventory: "inv"},
		lines:    []budgetLine{{ID: "bl1", Amount: 100, PeriodStart: jan, PeriodEnd: mar}},
		pos:      90,
	}
	res, err := checkBudget(context.Background(), store, plugincaps.BudgetCheckRequest{
		TenantID: "t1", CompanyID: "c1", DocumentType: plugincaps.BudgetDocPurchaseOrder, DocumentID: "po-9",
		Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), Amount: 20,
	}, noAlerts)
	if err != nil || !res.OverBudget {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(store.scopes) != 1 || store.scopes[0].ExcludeID != "po-9" || store.scopes[0].ExcludeType != "purchase_order" ||
		!store.scopes[0].Start.Equal(jan) || !store.scopes[0].End.Equal(mar) {
		t.Fatalf("scope = %+v", store.scopes)
	}
	if !strings.Contains(res.Warnings[0], "committed 90.00 + this document 20.00 = 110.00 exceeds the budget of 100.00 by 10.00") {
		t.Fatalf("warning = %q", res.Warnings[0])
	}
}

// A PO line for a bill-of-materials component is charged to Raw Materials:
// the symbol resolves to the raw materials posting account, and the open
// purchase orders count only their raw-material lines.
func TestCheckBudget_InventorySymbolChargesItsAccountAndClass(t *testing.T) {
	store := &fakeBudgetStore{
		defaults: defaultBudgetAccounts{Inventory: "inv", RawMaterials: "raw"},
		lines:    []budgetLine{{ID: "bl-raw", Amount: 100}},
		pos:      90,
	}
	req := plugincaps.BudgetCheckRequest{
		TenantID: "t1", CompanyID: "c1", DocumentType: plugincaps.BudgetDocPurchaseOrder, DocumentID: "po-1",
		AccountSymbol: plugincaps.RawMaterialsInventoryAccount, Amount: 20,
	}
	res, err := checkBudget(context.Background(), store, req, noAlerts)
	if err != nil || !res.OverBudget {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(store.scopes) != 1 || store.scopes[0].InventoryClass != plugincaps.RawMaterialsInventoryAccount {
		t.Fatalf("scope = %+v", store.scopes)
	}

	// A chart without finished goods has no budget line for it.
	store = &fakeBudgetStore{defaults: defaultBudgetAccounts{Inventory: "inv"}, lines: []budgetLine{{ID: "bl", Amount: 1}}}
	req.AccountSymbol = plugincaps.FinishedGoodsInventoryAccount
	if res, err := checkBudget(context.Background(), store, req, noAlerts); err != nil || res.Checked || len(store.scopes) != 0 {
		t.Fatalf("finished goods without an account: res=%+v err=%v scopes=%+v", res, err, store.scopes)
	}
}

func TestService_CheckBudgetBackfillsScopeAndUsesMinorUnitsForWarning(t *testing.T) {
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	// 7 * 0.8 = 5.6000000000000005 in IEEE 754 float; committed 2.6 + amount 3.0 == 5.60 must trigger warning!
	line := budgetLine{ID: "bl1", BudgetID: "b1", Name: "Small", Amount: 7, PeriodStart: jan, PeriodEnd: dec}
	store := &fakeBudgetStore{
		mode: "warn", currency: "USD",
		defaults: defaultBudgetAccounts{Inventory: "inv"},
		lines:    []budgetLine{line}, pos: 2.6,
	}
	outbox := &fakeOutbox{}
	deps := depstest.Complete(pluginkit.ServiceDeps{Outbox: outbox})
	svc := &Service{deps: deps, store: store}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	// Empty TenantID/CompanyID on req: CheckBudget must backfill from ctx for outbox event!
	res, err := svc.CheckBudget(ctx, plugincaps.BudgetCheckRequest{
		DocumentType: plugincaps.BudgetDocPurchaseOrder, DocumentID: "po-warn",
		Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: 3.0,
	})
	if err != nil || !res.Checked {
		t.Fatalf("CheckBudget failed: res=%+v err=%v", res, err)
	}
	if len(outbox.events) != 1 || outbox.events[0].Type != events.BudgetWarning || outbox.events[0].TenantID != "t1" {
		t.Fatalf("outbox events = %+v, want single budget.warning with backfilled tenant t1", outbox.events)
	}
}
