package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestGetRecentSales_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id":         "s1",
		"tenant_id":  "t1",
		"company_id": "c1",
		"total":      100.0,
	})
	repo.Seed("Sale", map[string]any{
		"id":         "s2",
		"tenant_id":  "t1",
		"company_id": "c1",
		"total":      200.0,
	})
	repo.Seed("Sale", map[string]any{
		"id":         "s3",
		"tenant_id":  "other",
		"company_id": "c1",
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1",
	})

	out, err := svc.GetRecentSales(ctx, types.GetRecentSalesRequest{
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if out.Total != 2 {
		t.Fatalf("expected 2 total sales, got %v", out.Total)
	}
	if len(out.Sales) != 2 {
		t.Fatalf("expected 2 sales, got %d", len(out.Sales))
	}
}

type settleTestRepo struct {
	*testutil.MockEntityRepository
}

type recordingSessionOps struct {
	calls []plugincaps.AdjustRegisterCashOpsRequest
}

var _ plugincaps.POSSessionOpsPort = (*recordingSessionOps)(nil)

func (r *recordingSessionOps) CloseSession(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (r *recordingSessionOps) EndSession(context.Context, plugincaps.EndSessionOpsRequest) (any, error) {
	return nil, nil
}
func (r *recordingSessionOps) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	r.calls = append(r.calls, req)
	return nil, nil
}

// newSettleTestService owes balance on an invoice due far ahead (settled
// last), besides the invoices a test seeds.
func newSettleTestService(t *testing.T, balance float64) (Service, *testutil.MockEntityRepository, *fakeReceivables, *fakeFinancePost, *recordingSessionOps) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	mock.ListFilterFunc = gtAwareFilter
	crudPort := crud.NewCRUDPort(settleTestRepo{mock})
	receivables := newFakeReceivables(crudPort)
	post := &fakeFinancePost{repo: crudPort}
	ops := &recordingSessionOps{}
	r := pluginkit.NewServiceRegistry()
	registerSalesTestCapabilities(r, crudPort)
	r.Register(plugincaps.CapCustomerCredit, crudCustomerCreditPort{crud: crudPort})
	r.Register(plugincaps.CapFinanceReceivables, receivables)
	r.Register(plugincaps.CapFinancePost, post)
	r.Register(plugincaps.CapPOSSessionOps, ops)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, EventBus: events.NewBus(), TxMgr: &stubTxManager{}}), newMockSaleStore(mock))
	for _, acc := range []struct{ id, subtype string }{{"acc-cash", "cash"}, {"acc-bank", "bank"}, {"acc-ar", "accounts_receivable"}} {
		mock.Seed("Account", map[string]any{"id": acc.id, "tenant_id": "t1", "company_id": "c1", "account_subtype": acc.subtype})
	}
	if balance > 0 {
		mock.Seed("Invoice", map[string]any{"id": "inv-open", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
			"due_date": "2099-01-01", "status": "sent", "balance_due": balance, "amount_paid": 0.0})
	}
	if company, _ := mock.Get(context.Background(), "Company", "c1"); company == nil {
		mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	}
	return svc, mock, receivables, post, ops
}

// A settlement pays the customer's open invoices oldest-due first, posts
// Dr bank / Cr receivable, and a retried submit is answered from the first.
func TestSettleCustomerDue_AllocatesPostsAndDedupes(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, post, _ := newSettleTestService(t, 500)
	for _, inv := range []map[string]any{
		{"id": "inv-feb", "due_date": "2026-02-01", "status": "sent", "balance_due": 80.0, "amount_paid": 0.0},
		{"id": "inv-jan", "due_date": "2026-01-01", "status": "partially_paid", "balance_due": 100.0, "amount_paid": 20.0},
		{"id": "inv-draft", "due_date": "2025-12-01", "status": "draft", "balance_due": 999.0},
		{"id": "inv-other", "due_date": "2025-12-01", "status": "sent", "balance_due": 50.0, "customer_id": "someone-else"},
	} {
		inv["tenant_id"], inv["company_id"] = "t1", "c1"
		if _, ok := inv["customer_id"]; !ok {
			inv["customer_id"] = "cust-1"
		}
		mock.Seed("Invoice", inv)
	}

	req := types.SettleCustomerDueRequest{
		CustomerID:     "cust-1",
		Amount:         decimal.NewFromInt(150),
		PaymentMethod:  "card",
		Reference:      "  CHK-902  ",
		IdempotencyKey: "settle-1",
	}
	out, err := svc.SettleCustomerDue(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	storedPay, _ := mock.Get(ctx, "Payment", out.PaymentID)
	if storedPay["reference_number"] != "CHK-902" {
		t.Fatalf("saved reference_number = %v, want CHK-902", storedPay["reference_number"])
	}
	if len(out.Allocations) != 2 || out.Allocations[0].InvoiceID != "inv-jan" || !out.Allocations[0].Amount.Equal(decimal.NewFromInt(100)) ||
		out.Allocations[1].InvoiceID != "inv-feb" || !out.Allocations[1].Amount.Equal(decimal.NewFromInt(50)) || out.Unapplied != 0 {
		t.Fatalf("allocations = %+v unapplied %v", out.Allocations, out.Unapplied)
	}
	jan, _ := mock.Get(ctx, "Invoice", "inv-jan")
	feb, _ := mock.Get(ctx, "Invoice", "inv-feb")
	draft, _ := mock.Get(ctx, "Invoice", "inv-draft")
	if jan["status"] != "paid" || conv.ToFloat64(jan["balance_due"]) != 0 || conv.ToFloat64(jan["amount_paid"]) != 120 {
		t.Errorf("inv-jan = %v", jan)
	}
	if feb["status"] != "partially_paid" || conv.ToFloat64(feb["balance_due"]) != 30 {
		t.Errorf("inv-feb = %v", feb)
	}
	if conv.ToFloat64(draft["balance_due"]) != 999 {
		t.Errorf("draft invoice was allocated: %v", draft)
	}
	if len(post.entries) != 1 {
		t.Fatalf("posted %d journals, want 1", len(post.entries))
	}
	lines := post.entries[0].Lines
	if len(lines) != 2 || lines[0].AccountID != "card_clearing" || lines[0].Debit != 150 || lines[1].AccountID != "accounts_receivable" || lines[1].Credit != 150 {
		t.Fatalf("journal lines = %+v", lines)
	}

	again, err := svc.SettleCustomerDue(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Replayed || again.PaymentID != out.PaymentID {
		t.Fatalf("retry not deduped: %+v", again)
	}
	feb, _ = mock.Get(ctx, "Invoice", "inv-feb")
	if conv.ToFloat64(feb["balance_due"]) != 30 || len(post.entries) != 1 {
		t.Fatalf("retry applied twice: inv-feb %v, journals %d", feb["balance_due"], len(post.entries))
	}
}

func TestSettleCustomerDueReplaysAfterWaitingForCustomerLock(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, post, _ := newSettleTestService(t, 100)
	req := types.SettleCustomerDueRequest{
		CustomerID: "cust-1", Amount: decimal.NewFromInt(100), PaymentMethod: "card", IdempotencyKey: "settle-overlap",
	}
	first, err := svc.SettleCustomerDue(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	firstLookup := true
	mock.ListFilterFunc = func(entity string, filters map[string]any, rows []map[string]any) []map[string]any {
		if entity == "idempotencyrecord" && firstLookup {
			firstLookup = false
			return nil
		}
		return gtAwareFilter(entity, filters, rows)
	}
	replay, err := svc.SettleCustomerDue(ctx, req)
	if err != nil || replay == nil || !replay.Replayed || replay.PaymentID != first.PaymentID || len(post.entries) != 1 {
		t.Fatalf("replay=%+v err=%v journals=%d, want payment %s once", replay, err, len(post.entries), first.PaymentID)
	}
}

func TestSettleCustomerDue_ReplayRejectsDifferentFinancialRequest(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, _, _ := newSettleTestService(t, 500)
	req := types.SettleCustomerDueRequest{
		CustomerID: "cust-1", Amount: decimal.NewFromInt(100), PaymentMethod: "card", IdempotencyKey: "settle-replay",
	}
	first, err := svc.SettleCustomerDue(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		req  types.SettleCustomerDueRequest
	}{
		{"amount", types.SettleCustomerDueRequest{CustomerID: "cust-1", Amount: decimal.NewFromInt(101), PaymentMethod: "card", IdempotencyKey: req.IdempotencyKey}},
		{"customer", types.SettleCustomerDueRequest{CustomerID: "cust-2", Amount: req.Amount, PaymentMethod: "card", IdempotencyKey: req.IdempotencyKey}},
		{"tender", types.SettleCustomerDueRequest{CustomerID: "cust-1", Amount: req.Amount, PaymentMethod: "cash", IdempotencyKey: req.IdempotencyKey}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SettleCustomerDue(ctx, tc.req); !apperr.IsConflict(err) {
				t.Fatalf("changed settlement replay err = %v, want conflict", err)
			}
		})
	}
	replayed, err := svc.SettleCustomerDue(ctx, req)
	if err != nil || !replayed.Replayed || replayed.PaymentID != first.PaymentID {
		t.Fatalf("original replay = %+v, err = %v", replayed, err)
	}
	payments, _, err := mock.List(ctx, "Payment", map[string]any{"payment_type": "customer_settlement"}, 10, 0)
	if err != nil || len(payments) != 1 {
		t.Fatalf("settlement payments = %d, err = %v", len(payments), err)
	}
}

func TestSettleCustomerDue_ReplayRejectsPaymentFromAnotherScope(t *testing.T) {
	for _, tc := range []struct {
		name      string
		tenantID  string
		companyID string
	}{
		{"other tenant", "t2", "c1"},
		{"other company", "t1", "c2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			svc, mock, _, _, _ := newSettleTestService(t, 0)
			mock.Seed("IdempotencyRecord", map[string]any{
				"id": "idem-1", "tenant_id": "t1", "company_id": "c1", "key": "settle:replay-scope", "sale_id": "pay-other",
			})
			mock.Seed("Payment", map[string]any{
				"id": "pay-other", "tenant_id": tc.tenantID, "company_id": tc.companyID, "status": "completed",
				"payment_type": "customer_settlement", "customer_id": "cust-1", "payment_method": "card", "amount": 100.0,
			})
			out, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
				CustomerID: "cust-1", Amount: decimal.NewFromInt(100), PaymentMethod: "card", IdempotencyKey: "replay-scope",
			})
			if !apperr.IsConflict(err) || out != nil {
				t.Fatalf("cross-scope replay = %+v, %v; want conflict", out, err)
			}
		})
	}
}

func TestSettleCustomerDue_ReplayRejectsUncompletedPayment(t *testing.T) {
	for _, status := range []string{"pending", "voided"} {
		t.Run(status, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			svc, mock, _, _, _ := newSettleTestService(t, 0)
			mock.Seed("IdempotencyRecord", map[string]any{
				"id": "idem-1", "tenant_id": "t1", "company_id": "c1", "key": "settle:replay-status", "sale_id": "pay-existing",
			})
			mock.Seed("Payment", map[string]any{
				"id": "pay-existing", "tenant_id": "t1", "company_id": "c1", "status": status,
				"payment_type": "customer_settlement", "customer_id": "cust-1", "payment_method": "card", "amount": 100.0,
			})
			out, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
				CustomerID: "cust-1", Amount: decimal.NewFromInt(100), PaymentMethod: "card", IdempotencyKey: "replay-status",
			})
			if !apperr.IsConflict(err) || out != nil {
				t.Fatalf("%s payment replay = %+v, %v; want conflict", status, out, err)
			}
		})
	}
}

// Every settlement credits receivables with the whole amount it takes off the
// customer's balance: POS on-account sales debit AR in their sale journal.
func TestSettleCustomerDue_JournalsTheWholeAmount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, post, _ := newSettleTestService(t, 0)
	for _, inv := range []map[string]any{
		{"id": "inv-pos", "sale_id": "sale-1", "due_date": "2026-01-01", "status": "sent", "balance_due": 60.0},
		{"id": "inv-ledger", "due_date": "2026-02-01", "status": "sent", "balance_due": 90.0},
	} {
		inv["tenant_id"], inv["company_id"], inv["customer_id"] = "t1", "c1", "cust-1"
		mock.Seed("Invoice", inv)
	}
	if _, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
		IdempotencyKey: "settle-key-2",
		CustomerID:     "cust-1", Amount: decimal.NewFromInt(100), PaymentMethod: "card",
	}); err != nil {
		t.Fatal(err)
	}
	if len(post.entries) != 1 || post.entries[0].Lines[0].Debit != 100 || post.entries[0].Lines[1].Credit != 100 {
		t.Fatalf("journal = %+v, want 100", post.entries)
	}
}

func TestSettleCustomerDue_RefusesMethodsThatBringNoMoney(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	for _, method := range []string{"", "store_credit", "account_credit", "gift_card", "loyalty_points", "exchange_credit", "xyz"} {
		svc, _, _, _, _ := newSettleTestService(t, 100)
		if _, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
			IdempotencyKey: "settle-key-3",
			CustomerID:     "cust-1", Amount: decimal.NewFromInt(10), PaymentMethod: method,
		}); !apperr.IsBadRequest(err) {
			t.Fatalf("method %q: err = %v, want a validation error", method, err)
		}
	}
}

func TestSettleCustomerDue_CashAtRegisterRecordsPayIn(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	for _, tt := range []struct {
		name, method, register string
		wantCalls              int
	}{
		{name: "cash at register", method: "cash", register: "reg-1", wantCalls: 1},
		{name: "card at register", method: "card", register: "reg-1"},
		{name: "cash without register", method: "cash"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, _, _, ops := newSettleTestService(t, 100)
			out, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
				IdempotencyKey: "settle-key-4",
				CustomerID:     "cust-1", Amount: decimal.NewFromInt(40), PaymentMethod: tt.method,
				RegisterID: tt.register, SessionID: "sess-1",
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(ops.calls) != tt.wantCalls {
				t.Fatalf("pay-in calls = %d, want %d", len(ops.calls), tt.wantCalls)
			}
			if tt.wantCalls == 1 {
				c := ops.calls[0]
				if c.Type != "pay_in" || c.Amount != 40 || c.RegisterID != "reg-1" || c.SessionID != "sess-1" || c.ReferenceID != out.PaymentID {
					t.Fatalf("pay-in = %+v", c)
				}
			}
		})
	}
}

// gtAwareFilter is an equality filter that also understands {"$gt": n}.
func gtAwareFilter(_ string, filters map[string]any, items []map[string]any) []map[string]any {
	var out []map[string]any
	for _, item := range items {
		match := true
		for k, v := range filters {
			// Options of the list, not columns.
			if strings.HasPrefix(k, "__") || k == "include_archived" {
				continue
			}
			if op, ok := v.(map[string]any); ok {
				if gt, ok := op["$gt"]; ok && !(conv.ToFloat64(item[k]) > conv.ToFloat64(gt)) {
					match = false
				}
				continue
			}
			if fmt.Sprint(item[k]) != fmt.Sprint(v) {
				match = false
			}
		}
		if match {
			out = append(out, item)
		}
	}
	return out
}

// A settlement or store credit deposit takes money, so a request without an
// idempotency key (a retry could take it twice) is refused.
func TestMoneyInRequiresIdempotencyKey(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
		Registry: salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{})),
		EventBus: events.NewBus(),
		TxMgr:    &stubTxManager{},
	}), nopSaleStore{}).(*DefaultService)
	if _, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
		CustomerID: "cust-1", Amount: decimal.NewFromInt(10), PaymentMethod: "cash",
	}); err == nil || !strings.Contains(err.Error(), "idempotency_key") {
		t.Fatalf("settle without key: %v", err)
	}
	if _, err := svc.DepositStoreCredit(ctx, types.DepositStoreCreditRequest{
		CustomerID: "cust-1", Amount: decimal.NewFromInt(10), PaymentMethod: "cash",
	}); err == nil || !strings.Contains(err.Error(), "idempotency_key") {
		t.Fatalf("deposit without key: %v", err)
	}
}

// A settlement pays no more than the customer owes.
func TestSettleCustomerDue_RejectsAmountExceedingBalance(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, _, _, post, _ := newSettleTestService(t, 50)
	_, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
		IdempotencyKey: "settle-key-5", CustomerID: "cust-1", Amount: decimal.NewFromInt(100), PaymentMethod: "cash",
	})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "amount exceeds customer balance") {
		t.Fatalf("err = %v, want the amount refused", err)
	}
	if len(post.entries) != 0 {
		t.Fatalf("posted %d journals", len(post.entries))
	}
}

func TestSettleCustomerDue_RoundsToCompanyDecimals(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, _, _ := newSettleTestService(t, 200)
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "JPY"})
	out, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
		CustomerID: "cust-1", Amount: decimal.RequireFromString("100.4"), PaymentMethod: "cash", IdempotencyKey: "settle-jpy",
	})
	if err != nil {
		t.Fatal(err)
	}
	pay, _ := mock.Get(ctx, "Payment", out.PaymentID)
	if got := conv.ToFloat64(pay["amount"]); got != 100 {
		t.Fatalf("JPY settlement stored %v, want 100", got)
	}
}

func TestDepositStoreCredit_RoundsToCompanyDecimals(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, _, _ := newSettleTestService(t, 0)
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "KWD"})
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "store_credit_balance": 0.0})
	out, err := svc.(*DefaultService).DepositStoreCredit(ctx, types.DepositStoreCreditRequest{
		CustomerID: "cust-1", Amount: decimal.RequireFromString("1.234"), PaymentMethod: "cash", IdempotencyKey: "dep-kwd",
	})
	if err != nil {
		t.Fatal(err)
	}
	pay, _ := mock.Get(ctx, "Payment", out.PaymentID)
	if got := conv.ToFloat64(pay["amount"]); got != 1.234 {
		t.Fatalf("KWD deposit stored %v, want 1.234", got)
	}
}

// companyScopedCRUD refuses a create whose context names no company, as the
// Postgres repository does for company-scoped entities.
type companyScopedCRUD struct{ plugincaps.CRUDPort }

func (r companyScopedCRUD) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if tenant.FromContext(ctx).CompanyID == "" {
		return nil, tenant.MissingCompanyScopeError(entity)
	}
	return r.CRUDPort.Create(ctx, entity, payload)
}

// A caller whose session names no company deposits into the company the
// request names: the adopted scope reaches the writes.
func TestDepositStoreCredit_AdoptsTheRequestCompany(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
	svc, mock, _, post, _ := newSettleTestService(t, 0)
	post.repo = companyScopedCRUD{post.repo}
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "store_credit_balance": 0.0})
	out, err := svc.(*DefaultService).DepositStoreCredit(ctx, types.DepositStoreCreditRequest{
		CompanyID: "c1", CustomerID: "cust-1", Amount: decimal.NewFromInt(10), PaymentMethod: "bank", IdempotencyKey: "dep-body-company",
	})
	if err != nil || out == nil || out.JournalID == "" {
		t.Fatalf("deposit into the request's company = %+v, %v", out, err)
	}
}

func TestDepositStoreCreditReplayRejectsChangedPayment(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc, mock, _, _, ops := newSettleTestService(t, 0)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "store_credit_balance": 0.0})
	req := types.DepositStoreCreditRequest{
		CustomerID: "cust-1", Amount: decimal.NewFromInt(10), PaymentMethod: "cash", IdempotencyKey: "deposit-replay",
		RegisterID: "reg-1", SessionID: "sess-1",
	}
	first, err := svc.(*DefaultService).DepositStoreCredit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mock.Update(ctx, "Customer", "cust-1", map[string]any{"store_credit_balance": 7.0}); err != nil {
		t.Fatal(err)
	}
	again, err := svc.(*DefaultService).DepositStoreCredit(ctx, req)
	if err != nil || again == nil || !again.Replayed || again.PaymentID != first.PaymentID {
		t.Fatalf("same deposit retry = %+v, %v", again, err)
	}
	if again.StoreCreditBalance != 7 {
		t.Fatalf("replayed balance = %v, want 7", again.StoreCreditBalance)
	}
	if len(ops.calls) != 1 || ops.calls[0].ReferenceType != "store_credit_deposit" ||
		ops.calls[0].Reason != "store_credit_deposit" || ops.calls[0].IdempotencyKey != "store-credit-cash:"+first.PaymentID {
		t.Fatalf("store credit drawer movement = %+v", ops.calls)
	}
	for _, change := range []struct {
		name string
		edit func(*types.DepositStoreCreditRequest)
	}{
		{"amount", func(r *types.DepositStoreCreditRequest) { r.Amount = decimal.NewFromInt(20) }},
		{"customer", func(r *types.DepositStoreCreditRequest) { r.CustomerID = "cust-2" }},
		{"tender", func(r *types.DepositStoreCreditRequest) { r.PaymentMethod = "bank" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			changed := req
			change.edit(&changed)
			if _, err := svc.(*DefaultService).DepositStoreCredit(ctx, changed); !apperr.IsConflict(err) {
				t.Fatalf("changed deposit retry = %v, want conflict", err)
			}
		})
	}
	payments, _, err := mock.List(ctx, "Payment", map[string]any{"payment_type": "store_credit_deposit"}, 10, 0)
	if err != nil || len(payments) != 1 {
		t.Fatalf("deposit payments = %d, %v", len(payments), err)
	}
	deleted, err := mock.Delete(ctx, "Customer", "cust-1")
	if err != nil || !deleted {
		t.Fatalf("delete customer fixture = %v, %v", deleted, err)
	}
	if replay, err := svc.(*DefaultService).DepositStoreCredit(ctx, req); err == nil || replay != nil {
		t.Fatalf("replay with unavailable balance = %+v, %v", replay, err)
	}
}

// Cash recorded with no till lands in no drawer count: a cashier takes it at
// an open till session; a manager or accountant may record it from the office.
func TestCashOutsideATillNeedsTheBooksAuthority(t *testing.T) {
	for _, tc := range []struct {
		role, method, register string
		wantForbidden          bool
	}{
		{"cashier", "cash", "", true},
		{"cashier", "card", "", false},
		{"cashier", "cash", "reg-1", false},
		{"manager", "cash", "", false},
		{"accountant", "cash", "", false},
	} {
		t.Run(tc.role+"/"+tc.method+"/"+tc.register, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: tc.role, BaseRoleType: tc.role})
			svc, mock, _, _, _ := newSettleTestService(t, 0)
			svc.(*DefaultService).auth = authztest.RealAuthorizationPort()
			mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "store_credit_balance": 0.0})
			req := types.DepositStoreCreditRequest{
				CustomerID: "cust-1", Amount: decimal.NewFromInt(300), PaymentMethod: tc.method, IdempotencyKey: "dep-" + tc.role + tc.method + tc.register,
			}
			if tc.register != "" {
				req.RegisterID, req.SessionID = tc.register, "cs-1"
			}
			_, err := svc.(*DefaultService).DepositStoreCredit(ctx, req)
			if forbidden := apperr.HTTPStatus(err) == 403; forbidden != tc.wantForbidden {
				t.Fatalf("err = %v, want forbidden=%t", err, tc.wantForbidden)
			}
			if tc.wantForbidden {
				if rows, _, _ := mock.List(ctx, "Payment", map[string]any{}, 10, 0); len(rows) != 0 {
					t.Fatalf("a refused deposit left payments: %+v", rows)
				}
			}
		})
	}
}
