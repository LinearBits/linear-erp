package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// fakeReturnsPort answers ValidateReturn with a fixed validation and records
// the requests (the returns engine itself is tested in the returns module).
type fakeReturnsPort struct {
	resp *plugincaps.ValidateReturnResponse
	reqs []plugincaps.ValidateReturnRequest
}

func (f *fakeReturnsPort) ValidateReturn(_ context.Context, req plugincaps.ValidateReturnRequest) (*plugincaps.ValidateReturnResponse, error) {
	f.reqs = append(f.reqs, req)
	out := *f.resp
	out.SaleID = req.SaleID
	return &out, nil
}

type fakeCashOps struct {
	mu    sync.Mutex
	calls []plugincaps.AdjustRegisterCashOpsRequest
}

func (f *fakeCashOps) CloseSession(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (f *fakeCashOps) EndSession(context.Context, plugincaps.EndSessionOpsRequest) (any, error) {
	return nil, nil
}
func (f *fakeCashOps) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, req)
	return map[string]any{"id": "cm-1"}, nil
}

// returnCashierAuth has no refund authority of its own; any approver passes.
type returnCashierAuth struct{ permissiveAuthPort }

func (returnCashierAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, apperr.Forbidden("no return:create")
}

type mutableReturnAuth struct {
	permissiveAuthPort
	canRefund bool
}

func (a *mutableReturnAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanRefund: a.canRefund}, nil
}

type revokeRefundBeforeTx struct {
	db.TxManager
	auth *mutableReturnAuth
}

func (m revokeRefundBeforeTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.auth.canRefund = false
	return m.TxManager.WithTx(ctx, fn)
}

type returnHarness struct {
	svc     *DefaultService
	repo    *testutil.MockEntityRepository
	post    *fakeFinancePost
	returns *fakeReturnsPort
	cash    *fakeCashOps
	outbox  *sliceOutbox
}

func newReturnHarness(t *testing.T, auth plugincaps.AuthorizationPort) *returnHarness {
	t.Helper()
	return newReturnHarnessOn(t, auth, testutil.NewMockEntityRepository(), nil)
}

type countingCRUD struct {
	plugincaps.CRUDPort
	saleLists, productLists int
	priorRefundReads        int
}

type limitedReturnAuth struct{ permissiveAuthPort }

func (limitedReturnAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanRefund: true, MaxRefundAmount: 0.001}, nil
}

func (c *countingCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	switch entity {
	case "Payment":
		if filters["payment_type"] == paymentTypeReturnRefund {
			c.priorRefundReads++
		}
	case "Sale":
		c.saleLists++
	case "Product":
		c.productLists++
		limit = min(limit, pagination.InternalScanBatch)
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func newReturnHarnessOn(t *testing.T, auth plugincaps.AuthorizationPort, repo *testutil.MockEntityRepository, wrapCRUD func(plugincaps.CRUDPort) plugincaps.CRUDPort) *returnHarness {
	t.Helper()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	var crudPort plugincaps.CRUDPort = crud.NewCRUDPort(repo)
	if wrapCRUD != nil {
		crudPort = wrapCRUD(crudPort)
	}
	h := &returnHarness{
		repo:    repo,
		post:    &fakeFinancePost{repo: crudPort},
		returns: &fakeReturnsPort{},
		cash:    &fakeCashOps{},
		outbox:  &sliceOutbox{},
	}
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, auth)
	r.Register(plugincaps.CapPOSLookup, stubPOSLookupPort{})
	r.Register(plugincaps.CapCustomerCredit, crudCustomerCreditPort{crud: crudPort})
	r.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	r.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(crudPort))
	r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(crudPort))
	r.Register(plugincaps.CapInventoryStock, crudInventoryWrite{crud: crudPort})
	r.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(crudPort))
	r.Register(plugincaps.CapGiftCard, crudGiftCardPort{crud: crudPort})
	r.Register(plugincaps.CapLoyaltyPoints, crudLoyaltyPointsPort{crud: crudPort})
	r.Register(plugincaps.CapFinancePost, h.post)
	r.Register(plugincaps.CapJournalRequests, postingRequests{post: h.post})
	r.Register(plugincaps.CapFinanceReceivables, newFakeReceivables(crudPort))
	r.Register(plugincaps.CapReturnsProcess, h.returns)
	r.Register(plugincaps.CapPOSSessionOps, h.cash)
	h.svc = newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, EventBus: events.NewBus(), TxMgr: &stubTxManager{}, Outbox: h.outbox}), newMockSaleStore(repo)).(*DefaultService)

	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "track_inventory": true, "cost_price": 6.0})
	repo.Seed("StockLevel", map[string]any{"id": "sl1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 5.0, "quantity_available": 5.0})
	return h
}

func (h *returnHarness) seedSale(payments ...map[string]any) {
	h.repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "invoice_number": "INV-1",
		"payment_method": "cash", "total": 110.0, "subtotal": 100.0, "tax": 10.0, "customer_id": "cust-1",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 50.0, "line_total": 100.0, "tax_total": 10.0, "warehouse_id": "w1"}},
	})
	for i, p := range payments {
		row := map[string]any{
			"id": "pay-" + string(rune('a'+i)), "tenant_id": "t1", "company_id": "c1", "reference_type": "sale",
			"reference_id": "s1", "payment_type": "sale_payment", "status": "completed",
		}
		for k, v := range p {
			row[k] = v
		}
		h.repo.Seed("Payment", row)
	}
	h.repo.Seed("StockMovement", map[string]any{
		"id": "sm-s1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"product_id": "p1", "movement_type": "sale", "unit_cost": 6.0, "quantity": -2.0,
	})
}

func TestFindIdempotencyRecordRequiresTenantAndCompany(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	for _, companyID := range []string{"c1", "c2"} {
		h.repo.Seed("IdempotencyRecord", map[string]any{
			"id": companyID + "-record", "tenant_id": "t1", "company_id": companyID, "key": "shared",
		})
	}
	for _, tc := range []struct {
		name      string
		tenantID  string
		companyID string
	}{
		{"missing tenant", "", "c2"},
		{"missing company", "t1", ""},
		{"blank company", "t1", " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record, err := h.svc.findIdempotencyRecord(context.Background(), tc.tenantID, tc.companyID, "shared")
			if record != nil || apperr.HTTPStatus(err) != 403 {
				t.Fatalf("unscoped lookup = %v, err = %v; want forbidden", record, err)
			}
		})
	}
	record, err := h.svc.findIdempotencyRecord(context.Background(), "t1", "c2", "shared")
	if err != nil || record == nil || record["id"] != "c2-record" {
		t.Fatalf("c2 lookup = %v, err = %v", record, err)
	}
}

func oneLineValidation(net, tax float64) *plugincaps.ValidateReturnResponse {
	return &plugincaps.ValidateReturnResponse{
		Valid: true, NetRefund: net, TaxRefund: tax, Subtotal: net - tax, TotalRefund: net - tax,
		Items: []plugincaps.ValidatedReturnItem{{ProductID: "p1", Quantity: 1, UnitPrice: net - tax, LineRefund: net - tax, Subtotal: net - tax, Tax: tax, NetRefund: net}},
	}
}

func TestProcessReturn_RespectsThreeDecimalRefundLimit(t *testing.T) {
	h := newReturnHarness(t, limitedReturnAuth{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(0.002, 0)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	if _, err := h.repo.Update(ctx, "Sale", "s1", map[string]any{"currency": "KWD"}); err != nil {
		t.Fatal(err)
	}
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "currency-limit", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	var appErr *apperr.AppError
	if !apperr.IsForbidden(err) || !errors.As(err, &appErr) {
		t.Fatalf("expected approval for refund above 0.001 KWD limit, got %v", err)
	}
	details, _ := appErr.Details.(map[string]any)
	if details["reason"] != "approval_required" {
		t.Fatalf("unexpected refusal: %+v", appErr.Details)
	}
}

func listRows(t *testing.T, h *returnHarness, entity string, filters map[string]any) []map[string]any {
	t.Helper()
	rows, _, err := crud.NewCRUDPort(h.repo).List(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), entity, filters, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// leanReturnListCRUD lists returns as the entity repository does: without
// items, tax and restocking_fee unless the caller asks for the full row or
// names the fields it reads (__fields, plus id).
type leanReturnListCRUD struct{ plugincaps.CRUDPort }

func (p leanReturnListCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	fields, _ := filters["__fields"].([]string)
	rows, total, err := p.CRUDPort.List(ctx, entity, filters, limit, offset)
	if err != nil || entity != "Return" || filters["__full_row"] == true {
		return rows, total, err
	}
	for i, row := range rows {
		projected := make(map[string]any, len(row))
		for key, value := range row {
			switch {
			case len(fields) > 0:
				if key == "id" || slices.Contains(fields, key) {
					projected[key] = value
				}
			case key != "items" && key != "tax" && key != "restocking_fee":
				projected[key] = value
			}
		}
		rows[i] = projected
	}
	return rows, total, nil
}

// A sale's second return reads the first one's lines (for the sale's returned
// quantities), which a Return list only carries when asked for.
func TestProcessReturn_SecondReturnReadsPriorReturnLines(t *testing.T) {
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(port plugincaps.CRUDPort) plugincaps.CRUDPort {
		return leanReturnListCRUD{port}
	})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	for _, key := range []string{"first", "second"} {
		if _, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
			SaleID: "s1", IdempotencyKey: key, RegisterID: "reg-1", SessionID: "sess-1",
			Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
		}); err != nil {
			t.Fatalf("%s return: %v", key, err)
		}
	}
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if sale["status"] != "refunded" || sale["return_status"] != "fully_returned" {
		t.Fatalf("sale after returning both units: status %v, return_status %v", sale["status"], sale["return_status"])
	}
	if lines := conv.ExtractItems(sale["items"]); len(lines) != 1 || conv.ToFloat64(lines[0].(map[string]any)["returned_quantity"]) != 2 {
		t.Fatalf("sale lines after both returns: %+v", sale["items"])
	}
}

func TestProcessReturn_CashRefundRestocksPostsAndIsIdempotent(t *testing.T) {
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(port plugincaps.CRUDPort) plugincaps.CRUDPort {
		return leanReturnListCRUD{port}
	})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	req := ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k1", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1, Reason: "defective"}},
	}
	out, err := h.svc.ProcessReturn(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success || out.Idempotent || out.NetRefund != 55 || len(out.Refunds) != 1 || out.Refunds[0].Method != "cash" || out.Refunds[0].Status != "completed" {
		t.Fatalf("unexpected response %+v", out)
	}
	if !h.returns.reqs[0].SkipRefundAuthority {
		t.Fatal("processReturn must own the refund authority check")
	}
	if len(h.cash.calls) != 1 || h.cash.calls[0].Amount != 55 || h.cash.calls[0].SessionID != "sess-1" || h.cash.calls[0].IdempotencyKey == "" {
		t.Fatalf("drawer payout %+v", h.cash.calls)
	}
	refunds := listRows(t, h, "Payment", map[string]any{"payment_type": paymentTypeReturnRefund})
	if len(refunds) != 1 || conv.ToFloat64(refunds[0]["amount"]) != 55 || refunds[0]["direction"] != "out" {
		t.Fatalf("refund payments %+v", refunds)
	}
	levels := listRows(t, h, "StockLevel", map[string]any{"id": "sl1"})
	if conv.ToFloat64(levels[0]["quantity_on_hand"]) != 6 {
		t.Fatalf("not restocked: %+v", levels[0])
	}
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if sale["status"] != "partially_refunded" {
		t.Fatalf("sale bookkeeping %+v", sale)
	}
	if len(h.post.entries) != 1 {
		t.Fatalf("posted %d journals", len(h.post.entries))
	}
	j := h.post.entries[0]
	if j.DedupeKey != returnJournalKey(out.ReturnID) {
		t.Fatalf("dedupe key %q", j.DedupeKey)
	}
	got := map[string][2]float64{}
	for _, l := range j.Lines {
		v := got[l.AccountID]
		got[l.AccountID] = [2]float64{v[0] + l.Debit, v[1] + l.Credit}
	}
	want := map[string][2]float64{
		saleAcctRevenue:    {50, 0},
		saleAcctTaxPayable: {5, 0},
		saleAcctCash:       {0, 55},
		saleAcctInventory:  {6, 0},
		saleAcctCOGS:       {0, 6},
	}
	for acct, amounts := range want {
		if got[acct] != amounts {
			t.Errorf("%s = %v want %v (lines %+v)", acct, got[acct], amounts, j.Lines)
		}
	}

	again, err := h.svc.ProcessReturn(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Idempotent || again.ReturnID != out.ReturnID || again.TaxRefund != out.TaxRefund || len(conv.ExtractItems(again.Return["items"])) == 0 {
		t.Fatalf("replay %+v", again)
	}
	if len(again.Refunds) != 1 || again.Refunds[0] != out.Refunds[0] {
		t.Fatalf("replay refunds %+v, want %+v", again.Refunds, out.Refunds)
	}
	if n := len(listRows(t, h, "Return", nil)); n != 1 {
		t.Fatalf("replay created %d returns", n)
	}
	if len(h.cash.calls) != 1 || len(h.post.entries) != 1 {
		t.Fatal("replay paid or posted again")
	}
	restock := true
	renewed := req
	renewed.ApprovalToken = "renewed-approval"
	renewed.CorrelationID = "new-trace"
	renewed.Items = []ProcessReturnItem{{ProductID: "p1", Quantity: 1, Reason: "defective", Restock: &restock}}
	if replay, err := h.svc.ProcessReturn(ctx, renewed); err != nil || replay == nil || !replay.Idempotent || replay.ReturnID != out.ReturnID {
		t.Fatalf("renewed approval replay = %+v, err = %v", replay, err)
	}
	changed := req
	changed.Items = []ProcessReturnItem{{ProductID: "p1", Quantity: 2, Reason: "defective"}}
	if _, err := h.svc.ProcessReturn(ctx, changed); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("changed return under the same key: err = %v, want conflict", err)
	}
	changed = req
	changed.RefundMethod = "store_credit"
	if _, err := h.svc.ProcessReturn(ctx, changed); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("changed refund method under the same key: err = %v, want conflict", err)
	}
	var completed []events.Event
	for _, e := range h.outbox.snapshot() {
		if e.Type == events.ReturnCompleted {
			completed = append(completed, e)
		}
	}
	if len(completed) != 1 || completed[0].EntityID != out.ReturnID {
		t.Fatalf("return.completed enqueued %+v", completed)
	}
}

// returns.cashier_id references employees: a caller with no employee record in
// the company (an owner, a back-office user) records none, never its user id.
func TestProcessReturn_RecordsOnlyACompanyEmployeeAsCashier(t *testing.T) {
	for _, tc := range []struct {
		name, employeeID, sessionCashier string
		want, wantName                   any
	}{
		{name: "no employee record", employeeID: "", want: nil, wantName: nil},
		{name: "employee of this company", employeeID: "emp-1", want: "emp-1", wantName: "Mona Ali"},
		{name: "employee of another company", employeeID: "emp-other", want: nil, wantName: nil},
		// A till's PIN token names no employee: the paying session's cashier does.
		{name: "till token, session cashier", employeeID: "", sessionCashier: "emp-1", want: "emp-1", wantName: "Mona (till)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			h.repo.Seed("Employee", map[string]any{"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "first_name": "Mona", "last_name": "Ali"})
			h.repo.Seed("Employee", map[string]any{"id": "emp-other", "tenant_id": "t1", "company_id": "c2"})
			if tc.sessionCashier != "" {
				h.repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "cashier_id": tc.sessionCashier, "cashier_name": "Mona (till)"})
			}
			h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
			h.returns.resp = oneLineValidation(55, 5)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", EmployeeID: tc.employeeID,
			})
			out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
				SaleID: "s1", IdempotencyKey: "k1", RegisterID: "reg-1", SessionID: "sess-1",
				Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.Return["cashier_id"]; got != tc.want {
				t.Fatalf("cashier_id = %v, want %v", got, tc.want)
			}
			if got := out.Return["cashier_name"]; got != tc.wantName {
				t.Fatalf("cashier_name = %v, want %v", got, tc.wantName)
			}
		})
	}
}

func TestProcessReturnChecksRefundAuthorityInsideTransaction(t *testing.T) {
	auth := &mutableReturnAuth{canRefund: true}
	h := newReturnHarness(t, auth)
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	h.svc.txMgr = revokeRefundBeforeTx{TxManager: h.svc.txMgr, auth: auth}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k1", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1, Reason: "defective"}},
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("refund authority revoked before payout: %v", err)
	}
	if rows := listRows(t, h, "Return", nil); len(rows) != 0 {
		t.Fatalf("refund was recorded after authority was revoked: %v", rows)
	}
}

func TestProcessReturn_RejectsInvalidPriorRefundTotal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		total any
	}{
		{"malformed", "unknown"},
		{"negative", -5.0},
		{"nonfinite", math.NaN()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
			h.returns.resp = oneLineValidation(55, 5)
			h.repo.Seed("Return", map[string]any{
				"id": "prior", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "completed", "total": tc.total,
			})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
				SaleID: "s1", IdempotencyKey: "invalid-prior", RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
				Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
			})
			if !isValidationErr(err) || len(h.cash.calls) != 0 || len(listRows(t, h, "Return", nil)) != 1 {
				t.Fatalf("invalid prior total accepted: err=%v payouts=%d", err, len(h.cash.calls))
			}
		})
	}
}

func TestProcessReturnRejectsOverRefundBeyondMinorRange(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(10_000_000_000, 0)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	if _, err := h.svc.Repo().Update(ctx, "Sale", "s1", map[string]any{"total": 100_000_000_000_000_000.0}); err != nil {
		t.Fatal(err)
	}
	h.repo.Seed("Return", map[string]any{
		"id": "prior", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "completed", "total": 100_000_000_000_000_000.0,
	})
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "over-refund", RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err == nil || !strings.Contains(err.Error(), "more than the sale total") {
		t.Fatalf("over-refund missed sale-total gate: %v", err)
	}
}

func TestExceedsLimitBeyondMinorRange(t *testing.T) {
	if !exceedsLimit(100_000_010_000_000_000, 100_000_000_000_000_000, 2) {
		t.Fatal("oversized refund bypassed its role limit")
	}
}

func TestSaleRefundableTendersRejectsMalformedPriorRefund(t *testing.T) {
	for _, tc := range []struct {
		name   string
		amount any
		method string
	}{
		{"invalid amount", "unknown", "cash"},
		{"missing amount", nil, "cash"},
		{"nonfinite amount", math.NaN(), "cash"},
		{"missing method", 10.0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			h.repo.Seed("Payment", map[string]any{
				"id": "prior-refund", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale",
				"reference_id": "s1", "payment_type": paymentTypeReturnRefund, "status": "completed",
				"payment_method": tc.method, "amount": tc.amount,
			})
			sale, err := h.svc.Repo().Get(ctx, "Sale", "s1")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.svc.loadSaleRefundHistory(ctx, h.svc.Repo(), "t1", "c1", sale); !isValidationErr(err) {
				t.Fatalf("malformed refund was accepted: %v", err)
			}
		})
	}
}

func TestReplayProcessedReturnRejectsMalformedAmounts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		field  string
		value  any
		refund bool
	}{
		{"invalid total", "total", "invalid", false},
		{"missing tax", "tax", nil, false},
		{"nonfinite fee", "restocking_fee", math.Inf(1), false},
		{"invalid refund", "amount", "invalid", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			ret := map[string]any{
				"id": "r1", "tenant_id": "t1", "company_id": "c1", "return_number": "R-1",
				"total": 10.0, "tax": 1.0, "restocking_fee": 0.0,
			}
			refund := map[string]any{"method": "cash", "amount": 10.0, "status": "completed"}
			if tc.refund {
				refund[tc.field] = tc.value
			} else {
				ret[tc.field] = tc.value
			}
			h.repo.Seed("Return", ret)
			h.repo.Seed("IdempotencyRecord", map[string]any{
				"id": "i1", "tenant_id": "t1", "company_id": "c1", "key": "process-return:k1",
				"sale_id": "s1", "response_payload": map[string]any{
					"return_id": "r1", "request_hash": "hash", "refunds": []any{refund},
				},
			})
			out, err := h.svc.replayProcessedReturn(ctx, h.svc.Repo(), "t1", "c1", "process-return:k1", "s1", "hash")
			if err == nil || out != nil {
				t.Fatalf("malformed replay returned response %+v, err %v", out, err)
			}
		})
	}
}

func TestProcessReturn_IgnoresCancelledPriorRefund(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	h.repo.Seed("Return", map[string]any{
		"id": "cancelled", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "cancelled", "total": 110.0,
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "after-cancellation", RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil || !out.Success || len(h.cash.calls) != 1 {
		t.Fatalf("cancelled refund blocked payout: result=%+v payouts=%d err=%v", out, len(h.cash.calls), err)
	}
}

func TestProcessReturn_IgnoresVoidedPriorRefund(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	h.repo.Seed("Return", map[string]any{
		"id": "voided", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "completed", "total": 110.0, "voided_at": time.Now(), "voided": true,
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "after-void", RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil || !out.Success || len(h.cash.calls) != 1 {
		t.Fatalf("voided refund blocked payout: result=%+v payouts=%d err=%v", out, len(h.cash.calls), err)
	}
}

// return.completed goes through the outbox with the return's writes, so the
// sales service cannot be built without one.
func TestProcessReturn_RequiresTheEventOutbox(t *testing.T) {
	deps := depstest.Complete(pluginkit.ServiceDeps{})
	deps.Outbox = nil
	defer func() {
		if recover() == nil {
			t.Fatal("the sales service was built without an event outbox")
		}
	}()
	newService(deps, newMockSaleStore(testutil.NewMockEntityRepository()))
}

func TestProcessReturn_NotRestockedLinesStayOutOfStock(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	no := false
	_, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k1", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1, Restock: &no}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if lvl := listRows(t, h, "StockLevel", map[string]any{"id": "sl1"})[0]; conv.ToFloat64(lvl["quantity_on_hand"]) != 5 {
		t.Fatalf("damaged unit restocked: %+v", lvl)
	}
	for _, l := range h.post.entries[0].Lines {
		if l.AccountID == saleAcctInventory || l.AccountID == saleAcctCOGS {
			t.Fatalf("written-off unit reversed COGS: %+v", h.post.entries[0].Lines)
		}
	}
}

// A line returned damaged or defective never goes back into sellable stock,
// with the restock choice left on or not sent at all; an opened one does.
func TestProcessReturn_DamagedOrDefectiveLinesAreNeverRestocked(t *testing.T) {
	yes := true
	for _, tc := range []struct {
		name      string
		item      ProcessReturnItem
		wantStock float64
		wantState string
	}{
		{"damaged, restock on", ProcessReturnItem{ProductID: "p1", Quantity: 1, Condition: "damaged", Restock: &yes}, 5, "not_restocked"},
		{"defective, restock unset", ProcessReturnItem{ProductID: "p1", Quantity: 1, Condition: " Defective "}, 5, "not_restocked"},
		{"opened, restock on", ProcessReturnItem{ProductID: "p1", Quantity: 1, Condition: "opened", Restock: &yes}, 6, "restocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
			h.returns.resp = oneLineValidation(55, 5)
			_, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
				SaleID: "s1", IdempotencyKey: "k1", RegisterID: "reg-1", SessionID: "sess-1",
				Items: []ProcessReturnItem{tc.item},
			})
			if err != nil {
				t.Fatal(err)
			}
			if lvl := listRows(t, h, "StockLevel", map[string]any{"id": "sl1"})[0]; conv.ToFloat64(lvl["quantity_on_hand"]) != tc.wantStock {
				t.Fatalf("stock on hand = %v, want %v", lvl["quantity_on_hand"], tc.wantStock)
			}
			ret := listRows(t, h, "Return", nil)[0]
			line, _ := conv.ExtractItems(ret["items"])[0].(map[string]any)
			if line["restock_status"] != tc.wantState {
				t.Fatalf("restock_status = %v, want %s", line["restock_status"], tc.wantState)
			}
		})
	}
}

// original_payment splits the refund over the sale's tenders, net of earlier
// refunds; a card tender paid with a gateway charge is refunded on the gateway
// after the commit.
func TestProcessReturn_SplitTenderRefundsToOriginalTenders(t *testing.T) {
	var count *countingCRUD
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(port plugincaps.CRUDPort) plugincaps.CRUDPort {
		count = &countingCRUD{CRUDPort: port}
		return count
	})
	h.seedSale(
		map[string]any{"payment_method": "card", "amount": 80.0},
		map[string]any{"payment_method": "cash", "amount": 30.0},
	)
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if _, err := crud.NewCRUDPort(h.repo).Update(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), "Sale", "s1", map[string]any{
		"payment_method": "split",
		"raw_payload":    map[string]any{"payment_details": map[string]any{"split_payments": []any{map[string]any{"method": "card", "amount": 80.0, "transaction_id": "pi_123"}}}},
		"items":          sale["items"],
	}); err != nil {
		t.Fatal(err)
	}
	// An earlier return already refunded 70 to the card.
	h.repo.Seed("Payment", map[string]any{
		"id": "prior", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"payment_type": paymentTypeReturnRefund, "payment_method": "card", "status": "completed", "amount": -70.0,
	})
	h.returns.resp = oneLineValidation(35, 0)
	out, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k2", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if count.priorRefundReads != 1 {
		t.Fatalf("read prior refund pages %d times", count.priorRefundReads)
	}
	byMethod := map[string]ProcessReturnRefund{}
	for _, r := range out.Refunds {
		byMethod[r.Method] = r
	}
	if byMethod["card"].Amount != 10 || byMethod["cash"].Amount != 25 {
		t.Fatalf("allocation %+v", out.Refunds)
	}
	// The card part is owed until a person refunds it and marks it refunded.
	if byMethod["card"].Status != "pending" || byMethod["card"].RefundStatus != refundStatusPending {
		t.Fatalf("card refund status %+v", byMethod["card"])
	}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	list, err := h.svc.ListPendingRefunds(ctx, ListPendingRefundsRequest{})
	if err != nil || len(list.Items) != 1 || list.Items[0].Source != "return" || list.Items[0].Amount != 10 {
		t.Fatalf("pending refunds = %+v, %v", list, err)
	}
	marked, err := h.svc.MarkPendingRefundManual(ctx, PendingRefundActionRequest{PaymentID: byMethod["card"].PaymentID, Reference: "RCPT-1"})
	if err != nil || marked["refund_status"] != refundStatusManual || marked["status"] != "completed" {
		t.Fatalf("mark refunded = %v, %v", marked, err)
	}
}

// A cashier who already refunded the card on the terminal confirms it on the
// return: the card refund is recorded as refunded (manual) with the reference,
// not left pending for a manager.
func TestProcessReturn_ConfirmedCardRefundIsRecordedAsRefunded(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "card", "amount": 110.0})
	h.returns.resp = oneLineValidation(35, 0)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k-card", RegisterID: "reg-1", SessionID: "sess-1",
		Items:               []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
		CardRefundConfirmed: true, CardRefundReference: " TERM-42 ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Refunds) != 1 {
		t.Fatalf("refunds = %+v", out.Refunds)
	}
	card := out.Refunds[0]
	if card.Status != "completed" || card.RefundStatus != refundStatusManual {
		t.Fatalf("card refund status %+v", card)
	}
	list, err := h.svc.ListPendingRefunds(ctx, ListPendingRefundsRequest{})
	if err != nil || len(list.Items) != 0 {
		t.Fatalf("pending refunds = %+v, %v", list, err)
	}
	rows := listRows(t, h, "Payment", map[string]any{"id": card.PaymentID})
	if len(rows) != 1 || !strings.Contains(crud.Stringify(rows[0]["void_reason"]), "TERM-42") {
		t.Fatalf("refund payment = %+v", rows)
	}
}

func TestProcessReturn_CashierNeedsBoundApproval(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	h := newReturnHarness(t, returnCashierAuth{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	req := ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k3", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	}
	_, err := h.svc.ProcessReturn(ctx, req)
	var appErr *apperr.AppError
	if !apperr.IsForbidden(err) || !errors.As(err, &appErr) {
		t.Fatalf("want forbidden, got %v", err)
	}
	details, _ := appErr.Details.(map[string]any)
	if details["reason"] != "approval_required" || details["net_refund"] != 55.0 {
		t.Fatalf("details %+v", appErr.Details)
	}

	amount := 40.0
	wrong, _ := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionProcessReturn, ResourceID: "s1", Amount: &amount}, time.Now())
	req.ApprovalToken = wrong
	if _, err := h.svc.ProcessReturn(ctx, req); !apperr.IsForbidden(err) {
		t.Fatalf("approval for another amount accepted: %v", err)
	}
	amount = 55
	tok, _ := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionProcessReturn, ResourceID: "s1", Amount: &amount}, time.Now())
	req.ApprovalToken = tok
	out, err := h.svc.ProcessReturn(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if out.Return["approved_by"] != "mgr-1" {
		t.Fatalf("approver not recorded: %+v", out.Return)
	}
}

func TestProcessReturn_RefusalsCarryReasons(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = &plugincaps.ValidateReturnResponse{
		Valid: false, ReasonCode: plugincaps.ReturnRefusalWindowExpired, Reason: "return window of 30 days has expired", ReturnWindowDays: 30,
	}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{SaleID: "s1", IdempotencyKey: "k4", Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}}})
	var appErr *apperr.AppError
	if !isValidationErr(err) || !errors.As(err, &appErr) {
		t.Fatalf("want validation error, got %v", err)
	}
	if d, _ := appErr.Details.(map[string]any); d["reason"] != plugincaps.ReturnRefusalWindowExpired || d["approval_action"] != approval.ActionReturnWindowOverride {
		t.Fatalf("details %+v", appErr.Details)
	}

	h.returns.resp = oneLineValidation(55, 5)
	h.repo.Seed("Sale", map[string]any{"id": "s2", "tenant_id": "t1", "company_id": "c1", "status": "completed", "total": 110.0})
	if _, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s2", IdempotencyKey: "k5", RefundMethod: "store_credit", Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	}); !isValidationErr(err) {
		t.Fatalf("store credit without a customer: %v", err)
	}
	if _, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k6", RefundMethod: "cash", Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	}); !isValidationErr(err) {
		t.Fatalf("cash refund without a session: %v", err)
	}
	if n := len(listRows(t, h, "Return", nil)); n != 0 {
		t.Fatalf("refused returns were written: %d", n)
	}
}

func isValidationErr(err error) bool { return apperr.ToCode(err) == apperr.CodeValidation }

// S3-SAL-16: a card sale is refunded to the card unless a manager approves
// paying it out in cash.
func TestProcessReturn_CashRefundOfCardSaleNeedsApproval(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "card", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	req := ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "cash-card", RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	}
	_, err := h.svc.ProcessReturn(ctx, req)
	var appErr *apperr.AppError
	if !apperr.IsForbidden(err) || !errors.As(err, &appErr) {
		t.Fatalf("cash refund of a card sale: want forbidden, got %v", err)
	}
	if d, _ := appErr.Details.(map[string]any); d["reason"] != "approval_required" || d["approval_action"] != approval.ActionCashRefund || d["amount"] != 55.0 {
		t.Fatalf("details %+v", appErr.Details)
	}
	amount := 55.0
	self, _ := approval.Issue("u1", "t1", "c1", approval.Binding{Action: approval.ActionCashRefund, ResourceID: "s1", Amount: &amount}, time.Now())
	req.CashRefundApprovalToken = self
	if _, err := h.svc.ProcessReturn(ctx, req); !apperr.IsForbidden(err) {
		t.Fatalf("self-approved cash refund accepted: %v", err)
	}
	tok, _ := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionCashRefund, ResourceID: "s1", Amount: &amount}, time.Now())
	req.CashRefundApprovalToken = tok
	out, err := h.svc.ProcessReturn(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Refunds) != 1 || out.Refunds[0].Method != "cash" || out.Refunds[0].Amount != 55 {
		t.Fatalf("refunds %+v", out.Refunds)
	}
}

// S1-SAL-1: an exchange holds only the replacement goods' value as exchange
// credit; the rest of the refund goes back through the refund method.
func TestProcessReturn_ExchangeCreditIsTheReplacementValue(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	out, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "exch", ExchangeCredit: 40, RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	byMethod := map[string]float64{}
	for _, r := range out.Refunds {
		byMethod[r.Method] += r.Amount
	}
	if byMethod[exchangeCreditTender] != 40 || byMethod["cash"] != 15 || len(byMethod) != 2 {
		t.Fatalf("refunds %+v, want 40 exchange credit and 15 cash", out.Refunds)
	}
}

func TestReturnRestockCosts_FailsWhenSaleMovementCostIsMissing(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	_, err := h.svc.returnRestockCosts(ctx, crud.NewCRUDPort(h.repo), "t1", "c1", "missing-sale", []returnCostLine{
		{ProductID: "p1", Quantity: 1},
	})
	if err == nil || !strings.Contains(err.Error(), "no cost") {
		t.Fatalf("err = %v, want missing sale cost", err)
	}
}

func TestProcessReturn_ZeroCostStockStillRestocks(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	if _, err := h.repo.Update(ctx, "StockMovement", "sm-s1", map[string]any{"unit_cost": 0.0}); err != nil {
		t.Fatal(err)
	}
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "zero-cost-return", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil || out == nil || !out.Success {
		t.Fatalf("zero-cost return = %+v, err %v", out, err)
	}
	if got := conv.ToFloat64(listRows(t, h, "StockLevel", map[string]any{"id": "sl1"})[0]["quantity_on_hand"]); got != 6 {
		t.Fatalf("restocked quantity = %v, want 6", got)
	}
	for _, line := range h.post.entries[0].Lines {
		if line.AccountID == saleAcctInventory || line.AccountID == saleAcctCOGS {
			t.Fatalf("zero-cost return posted stock value: %+v", h.post.entries[0].Lines)
		}
	}
}

func TestProcessReturn_StockSoldWithoutACostStillComesBack(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	if _, err := h.repo.Update(ctx, "StockMovement", "sm-s1", map[string]any{"unit_cost": nil}); err != nil {
		t.Fatal(err)
	}
	costs, err := h.svc.returnRestockCosts(ctx, crud.NewCRUDPort(h.repo), "t1", "c1", "s1", []returnCostLine{{ProductID: "p1", Quantity: 1}})
	if err != nil || len(costs) != 1 || costs[0].UnitCost != 0 || costs[0].CostKnown {
		t.Fatalf("costs = %+v, err %v; want an unknown cost", costs, err)
	}
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "no-cost-return", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil || out == nil || !out.Success {
		t.Fatalf("return = %+v, err %v", out, err)
	}
	if got := conv.ToFloat64(listRows(t, h, "StockLevel", map[string]any{"id": "sl1"})[0]["quantity_on_hand"]); got != 6 {
		t.Fatalf("restocked quantity = %v, want 6", got)
	}
}

func TestReturnRestockCosts_WeightsSplitSaleMovements(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale()
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	if _, err := h.repo.Update(ctx, "StockMovement", "sm-s1", map[string]any{"quantity": -1.0}); err != nil {
		t.Fatal(err)
	}
	h.repo.Seed("StockMovement", map[string]any{
		"id": "sm-s2", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"product_id": "p1", "movement_type": "sale", "unit_cost": 10.0, "quantity": -1.0,
	})
	lines, err := h.svc.returnRestockCosts(ctx, crud.NewCRUDPort(h.repo), "t1", "c1", "s1", []returnCostLine{{ProductID: "p1", Quantity: 1}})
	if err != nil || len(lines) != 1 || lines[0].UnitCost != 8 {
		t.Fatalf("weighted return cost = %+v, err %v; want 8", lines, err)
	}
}

func TestReturnRestockCosts_FailsWhenMovementListFails(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	failing := failingListCRUD{CRUDPort: crud.NewCRUDPort(h.repo), entity: "StockMovement", err: errors.New("db down")}
	_, err := h.svc.returnRestockCosts(ctx, failing, "t1", "c1", "s1", []returnCostLine{
		{ProductID: "p1", Quantity: 1},
	})
	if err == nil || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("err = %v, want list error", err)
	}
}

type failingListCRUD struct {
	plugincaps.CRUDPort
	entity string
	err    error
}

func (f failingListCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == f.entity {
		return nil, 0, f.err
	}
	return f.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestListPendingRefunds_BatchesSaleNumbers(t *testing.T) {
	counting := &countingCRUD{}
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(inner plugincaps.CRUDPort) plugincaps.CRUDPort {
		counting.CRUDPort = inner
		return counting
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	for i := 0; i < 8; i++ {
		id := "s-batch-" + string(rune('a'+i))
		h.repo.Seed("Sale", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-" + id,
		})
		h.repo.Seed("Payment", map[string]any{
			"id": "pay-" + id, "tenant_id": "t1", "company_id": "c1",
			"payment_type": paymentTypeVoidReversal, "status": "pending",
			"reference_id": id, "amount": 10.0, "currency": "USD", "payment_method": "card",
		})
	}
	list, err := h.svc.ListPendingRefunds(ctx, ListPendingRefundsRequest{Page: 1, Size: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 8 {
		t.Fatalf("pending refunds = %d, want 8", len(list.Items))
	}
	if counting.saleLists != 1 {
		t.Fatalf("Sale List calls = %d, want 1", counting.saleLists)
	}
}

func TestTrackedReturnLines_BatchesProductLookup(t *testing.T) {
	counting := &countingCRUD{}
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(inner plugincaps.CRUDPort) plugincaps.CRUDPort {
		counting.CRUDPort = inner
		return counting
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	lines := make([]returnCostLine, pagination.InternalScanBatch+1)
	for i := range lines {
		id := "px" + strconv.Itoa(i)
		h.repo.Seed("Product", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "track_inventory": true, "product_type": "goods",
		})
		lines[i] = returnCostLine{ProductID: id, Quantity: 1}
	}
	out, err := h.svc.trackedReturnLines(ctx, lines)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(lines) {
		t.Fatalf("tracked lines = %d, want %d", len(out), len(lines))
	}
	if counting.productLists != 2 {
		t.Fatalf("Product List calls = %d, want 2", counting.productLists)
	}
}

// Goods sold before their product was archived can still be returned to stock.
func TestTrackedReturnLines_AcceptsAnArchivedProduct(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	h.repo.Seed("Product", map[string]any{
		"id": "p-archived", "tenant_id": "t1", "company_id": "c1", "track_inventory": true, "product_type": "goods", "archived": true,
	})
	out, err := h.svc.trackedReturnLines(ctx, []returnCostLine{{ProductID: "p-archived", Quantity: 1}})
	if err != nil || len(out) != 1 {
		t.Fatalf("out = %v, err = %v", out, err)
	}
}

func TestTrackedReturnLines_MissingProductFailsClosed(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	_, err := h.svc.trackedReturnLines(ctx, []returnCostLine{{ProductID: "missing-p", Quantity: 1}})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want missing product", err)
	}
}

type sixtyRefundAuth struct{ permissiveAuthPort }

func (sixtyRefundAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanRefund: true, MaxRefundAmount: 60}, nil
}

// The role limit holds per sale: a refund split into returns that each fit it
// still needs a manager once their total passes it. A return a manager
// approved does not count toward the cashier's limit.
func TestProcessReturn_RefundLimitCountsEarlierUnapprovedReturns(t *testing.T) {
	for _, tc := range []struct {
		name          string
		priorApprover string
		wantApproval  bool
	}{
		{"earlier return on the cashier's own limit", "", true},
		{"earlier return a manager approved", "mgr-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, sixtyRefundAuth{})
			h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
			h.repo.Seed("Return", map[string]any{
				"id": "r-prior", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "completed",
				"total": 55.0, "approved_by": tc.priorApprover,
				"items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}},
			})
			h.returns.resp = oneLineValidation(55, 5)
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
			_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
				SaleID: "s1", IdempotencyKey: "split-" + tc.priorApprover, RegisterID: "reg-1", SessionID: "sess-1",
				Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
			})
			var appErr *apperr.AppError
			gotApproval := apperr.IsForbidden(err) && errors.As(err, &appErr) &&
				appErr.Details.(map[string]any)["reason"] == "approval_required"
			if gotApproval != tc.wantApproval {
				t.Fatalf("err = %v, want approval required = %t", err, tc.wantApproval)
			}
		})
	}
}
