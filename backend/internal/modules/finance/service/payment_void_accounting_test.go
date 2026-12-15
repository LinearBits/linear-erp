package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type recordingVoidCredit struct {
	plugincaps.CustomerCreditPort
	reqs []plugincaps.StoreCreditRequest
}

func (r *recordingVoidCredit) RedeemStoreCredit(_ context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	r.reqs = append(r.reqs, req)
	return &plugincaps.StoreCreditResult{}, nil
}

func TestPostedPaymentJournalRejectsUnpostedDedupe(t *testing.T) {
	repo := &stubFinanceRepo{journalsByKey: map[string]*financetypes.Journal{
		"payment:pay-1": {Status: "draft"},
	}}
	svc := &DefaultService{financeRepo: repo}
	if _, err := svc.postedPaymentJournal(context.Background(), "t1", "c1", "pay-1"); !apperr.IsConflict(err) {
		t.Fatalf("draft payment journal was treated as posted: %v", err)
	}
}

func TestVoidPaymentAccountingUsesLockedPaymentData(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	mock := newCompanyMock()
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-OLD",
		"amount": 10.0, "status": "completed", "payment_type": "receipt",
	})
	port := crud.NewCRUDPort(mock)
	finance := &stubFinanceRepo{entityRepo: port}
	txMgr := &paymentEditOnTx{edit: func() error {
		_, err := port.Update(ctx, "Payment", "pay-1", map[string]any{"payment_number": "PAY-NEW"})
		return err
	}}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: &stubEntityRepo{CRUDPort: port, finance: finance}, Registry: pluginkit.NewServiceRegistry(),
		EventBus: events.NewBus(), TxMgr: txMgr,
	}), finance)
	out, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Message, "PAY-NEW") {
		t.Fatalf("void response used the unlocked payment: %+v", out)
	}
}

func TestVoidPaymentAccounting_Validation(t *testing.T) {
	repo := &stubFinanceRepo{}
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(testutil.NewMockEntityRepository()), finance: repo}
	reg := pluginkit.NewServiceRegistry()

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo,
		EventBus: events.NewBus(),
		Registry: reg,
	}), repo)

	// Missing PaymentID
	_, err := svc.VoidPaymentAccounting(context.Background(), financetypes.VoidPaymentAccountingRequest{})
	if err == nil {
		t.Fatal("expected error for missing payment_id, got nil")
	}

	// Unresolved scope
	_, err = svc.VoidPaymentAccounting(context.Background(), financetypes.VoidPaymentAccountingRequest{
		PaymentID: "pay-123",
	})
	if err == nil {
		t.Fatal("expected error for missing scope, got nil")
	}
}

func TestVoidPaymentAccounting_ReversalFlow(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "usr-admin",
	})

	repo := &stubFinanceRepo{
		accountsByType: map[string]string{
			"cash":                "acc-cash",
			"accounts_receivable": "acc-ar",
			"accounts_payable":    "acc-ap",
		},
	}
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(testutil.NewMockEntityRepository()), finance: repo}
	reg := pluginkit.NewServiceRegistry()

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo,
		EventBus: events.NewBus(),
		Registry: reg,
	}), repo)

	// Unseeded payment returns not found
	_, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{
		PaymentID: "pay-nonexistent",
		Reason:    "Customer returned item",
	})
	if err == nil {
		t.Fatal("expected not found error, got nil")
	}
}

// Repair 109: voiding a payment must give the amount back to the invoice --
// balance_due goes back up, amount_paid goes back down, and a "paid" invoice
// stops claiming to be paid once money is owed on it again.
func TestVoidPaymentAccounting_RestoresInvoiceBalance(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "usr-admin",
	})

	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-void-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"amount": 100.0, "payment_method": "cash", "payment_number": "PAY-VOID-1", "payment_type": "receipt",
		"reference_type": "invoice", "reference_id": "inv-void-1", "status": "completed",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-void-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"invoice_number": "INV-VOID-1", "customer_id": "cust-1", "total": 100.0,
		"amount_paid": 100.0, "balance_due": 0.0, "status": "paid", "payment_status": "paid",
	})

	// The original posting (Dr cash / Cr AR) and its lines.
	mock.Seed("TransactionLedger", map[string]any{"id": "l1", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-orig", "account_id": "acc-cash-old", "debit": 100.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l2", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-orig", "account_id": "acc-ar", "debit": 0.0, "credit": 100.0, "customer_id": "cust-1"})

	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	origPayDate := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	repo := &stubFinanceRepo{
		entityRepo: entityRepo.CRUDPort,
		accountsByType: map[string]string{
			"cash":                "acc-cash",
			"accounts_receivable": "acc-ar",
			"accounts_payable":    "acc-ap",
		},
		journalsByKey: map[string]*financetypes.Journal{
			"payment:pay-void-1": {BaseModel: store.BaseModel{ID: "j-orig"}, Status: "posted", JournalDate: &origPayDate},
			"invoice:inv-void-1": {BaseModel: store.BaseModel{ID: "j-inv"}, Status: "posted"},
		},
		allocations: []financetypes.InvoiceAllocation{{InvoiceID: "inv-void-1", SourceType: financetypes.AllocationPayment, SourceID: "pay-void-1", Amount: 100}},
	}
	entityRepo.finance = repo

	reg := pluginkit.NewServiceRegistry()

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo,
		EventBus: events.NewBus(),
		Registry: reg,
		TxMgr:    &stubFinanceTxManager{},
	}), repo)

	out, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{
		PaymentID: "pay-void-1",
		Reason:    "Customer returned item",
	})
	if err != nil {
		t.Fatalf("VoidPaymentAccounting: %v", err)
	}
	if !out.Success {
		t.Fatalf("expected success, got %+v", out)
	}

	updated, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-void-1")
	if err != nil {
		t.Fatalf("get invoice: %v", err)
	}
	if updated["amount_paid"] != 0.0 {
		t.Fatalf("expected amount_paid reset to 0, got %#v", updated["amount_paid"])
	}
	if updated["balance_due"] != 100.0 {
		t.Fatalf("expected balance_due restored to 100, got %#v", updated["balance_due"])
	}
	if updated["status"] == "paid" {
		t.Fatalf("expected status to no longer be paid after void, got %#v", updated["status"])
	}
	if updated["payment_status"] == "paid" {
		t.Fatalf("expected payment_status to no longer be paid after void, got %#v", updated["payment_status"])
	}
	// The reversal mirrors the original lines, including an account the
	// current cash mapping no longer points at.
	if len(repo.createdEntries) != 2 {
		t.Fatalf("reversal lines = %+v", repo.createdEntries)
	}
	for _, e := range repo.createdEntries {
		switch e.AccountID {
		case "acc-cash-old":
			if e.Credit != 100 || e.Debit != 0 {
				t.Fatalf("cash reversal line = %+v", e)
			}
		case "acc-ar":
			if e.Debit != 100 || e.Credit != 0 {
				t.Fatalf("AR reversal line = %+v", e)
			}
		default:
			t.Fatalf("unexpected reversal account %q", e.AccountID)
		}
	}
	if repo.createdJournal.DedupeKey != "payment_void:pay-void-1" {
		t.Fatalf("reversal dedupe key = %q", repo.createdJournal.DedupeKey)
	}
	// Dated the day it was voided, as statements and open items count it.
	if d, today := repo.createdJournal.JournalDate, localAccountingDay(time.Now(), time.UTC); d == nil || !d.Equal(today) {
		t.Fatalf("reversal dated %v, want the day it was voided %v", d, today)
	}
}

// A sale tender, refund or gift-card load belongs to its sale, return or card:
// voiding it here would leave that document standing without its payment.
func TestVoidPaymentAccounting_RefusesModulePayments(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "usr-admin"})
	for _, seed := range []map[string]any{
		{"id": "pay-sale", "payment_type": "sale_payment", "reference_type": "sale", "reference_id": "sale-1"},
		{"id": "pay-gift", "payment_type": "gift_card_load", "reference_type": "gift_card", "reference_id": "gc-1"},
		{"id": "pay-on-sale", "payment_type": "receipt", "reference_type": "sale", "reference_id": "sale-1"},
	} {
		mock := testutil.NewMockEntityRepository()
		seed["tenant_id"], seed["company_id"], seed["amount"], seed["status"] = "tenant-1", "company-1", 50.0, "completed"
		mock.Seed("Payment", seed)
		entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
		repo := &stubFinanceRepo{entityRepo: entityRepo.CRUDPort}
		entityRepo.finance = repo
		svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, EventBus: events.NewBus(),
			Registry: pluginkit.NewServiceRegistry(), TxMgr: &stubFinanceTxManager{}}), repo)

		id := seed["id"].(string)
		if _, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: id}); !apperr.IsConflict(err) {
			t.Fatalf("%s: got %v, want forbidden", id, err)
		}
		if stored, _ := crud.NewCRUDPort(mock).Get(ctx, "Payment", id); stored["status"] != "completed" {
			t.Fatalf("%s was voided: %+v", id, stored)
		}
	}
}

// A payment that was never posted is voided without a reversal and without
// touching its invoice (it was never applied).
func TestVoidPaymentAccounting_UnpostedPaymentHasNoReversal(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "usr-admin"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-np", "tenant_id": "tenant-1", "company_id": "company-1", "amount": 50.0, "payment_type": "receipt",
		"payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-np", "status": "completed",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-np", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_number": "INV-NP",
		"customer_id": "cust-1", "total": 100.0, "amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	repo := &stubFinanceRepo{entityRepo: entityRepo.CRUDPort}
	entityRepo.finance = repo
	reg := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, EventBus: events.NewBus(), Registry: reg, TxMgr: &stubFinanceTxManager{}}), repo)

	out, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-np"})
	if err != nil {
		t.Fatalf("VoidPaymentAccounting: %v", err)
	}
	if out.JournalID != "" || repo.createdJournal != nil {
		t.Fatalf("unposted payment got a reversal: %+v", out)
	}
	inv, _ := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-np")
	if inv["balance_due"] != 100.0 || inv["amount_paid"] != 0.0 {
		t.Fatalf("invoice changed by voiding an unposted payment: %#v", inv)
	}
}

func TestVoidPaymentAccounting_ReversesAllocationFX(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "usr-admin",
	})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-fx", "tenant_id": "tenant-1", "company_id": "company-1",
		"amount": 110.0, "payment_method": "cash", "payment_number": "PAY-FX", "payment_type": "receipt",
		"reference_type": "invoice", "reference_id": "inv-fx", "status": "completed", "customer_id": "cust-1",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-fx", "tenant_id": "tenant-1", "company_id": "company-1",
		"invoice_number": "INV-FX", "customer_id": "cust-1", "total": 100.0,
		"amount_paid": 100.0, "balance_due": 0.0, "status": "paid", "payment_status": "paid",
	})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-pay-dr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-pay", "account_id": "acc-cash", "debit": 110.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-pay-cr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-pay", "account_id": "acc-ar", "debit": 0.0, "credit": 110.0, "customer_id": "cust-1"})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-fx-cr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-fx", "account_id": "acc-ar", "debit": 0.0, "credit": 10.0, "customer_id": "cust-1"})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-fx-dr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-fx", "account_id": "acc-fx", "debit": 10.0, "credit": 0.0})
	orig := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	repo := &stubFinanceRepo{
		entityRepo: entityRepo.CRUDPort,
		accountsByType: map[string]string{
			"cash": "acc-cash", "accounts_receivable": "acc-ar", "exchange_gain_loss": "acc-fx",
		},
		journalsByKey: map[string]*financetypes.Journal{
			"payment:pay-fx":         {BaseModel: store.BaseModel{ID: "j-pay"}, Status: "posted", JournalDate: &orig},
			"invoice:inv-fx":         {BaseModel: store.BaseModel{ID: "j-inv"}, Status: "posted"},
			"allocation_fx:alloc-fx": {BaseModel: store.BaseModel{ID: "j-fx"}, JournalDate: &orig, ReferenceType: "invoice", ReferenceID: "inv-fx"},
		},
		allocations: []financetypes.InvoiceAllocation{{
			ID: "alloc-fx", InvoiceID: "inv-fx",
			SourceType: financetypes.AllocationPayment, SourceID: "pay-fx", Amount: 100,
		}},
	}
	entityRepo.finance = repo
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: entityRepo, EventBus: events.NewBus(), Registry: pluginkit.NewServiceRegistry(), TxMgr: &stubFinanceTxManager{},
	}), repo)
	if _, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-fx", Reason: "undo"}); err != nil {
		t.Fatal(err)
	}
	var fxVoid *financetypes.Journal
	for _, j := range repo.journals {
		if j != nil && j.DedupeKey == "allocation_fx_void:alloc-fx" {
			fxVoid = j
		}
	}
	if fxVoid == nil || fxVoid.JournalType != "reversal" || fxVoid.TotalDebit != 10 || fxVoid.TotalCredit != 10 {
		t.Fatalf("fx reversal = %+v", fxVoid)
	}
	if repo.createdJournal == nil || repo.createdJournal.DedupeKey != "allocation_fx_void:alloc-fx" {
		t.Fatalf("last journal = %+v", repo.createdJournal)
	}
	got := map[string]float64{}
	for _, e := range repo.createdEntries {
		got[e.AccountID] += e.Debit - e.Credit
	}
	if got["acc-ar"] != 10 || got["acc-fx"] != -10 {
		t.Fatalf("fx reversal lines = %+v", repo.createdEntries)
	}
}

func TestVoidPaymentAccounting_ReversesCustomerSettlement(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "usr-admin",
	})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-set", "tenant_id": "tenant-1", "company_id": "company-1",
		"amount": 50.0, "payment_method": "cash", "payment_number": "SET-1",
		"payment_type": "customer_settlement", "status": "completed", "customer_id": "cust-1",
	})
	mock.Seed("CustomerTransaction", map[string]any{
		"id": "ctx-set", "tenant_id": "tenant-1", "company_id": "company-1",
		"customer_id": "cust-1", "transaction_type": "payment", "reference_type": "payment",
		"reference_id": "pay-set", "amount": -50.0,
	})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-set-dr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-set", "account_id": "acc-cash", "debit": 50.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-set-cr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-set", "account_id": "acc-ar", "debit": 0.0, "credit": 50.0, "customer_id": "cust-1"})
	orig := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	repo := &stubFinanceRepo{
		entityRepo: entityRepo.CRUDPort,
		accountsByType: map[string]string{
			"cash": "acc-cash", "accounts_receivable": "acc-ar",
		},
		journalsByKey: map[string]*financetypes.Journal{
			"customer-settlement:pay-set": {BaseModel: store.BaseModel{ID: "j-set"}, Status: "posted", JournalDate: &orig},
		},
	}
	entityRepo.finance = repo
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: entityRepo, EventBus: events.NewBus(), Registry: pluginkit.NewServiceRegistry(), TxMgr: &stubFinanceTxManager{},
	}), repo).(*DefaultService)
	if err := svc.Payments().Delete(ctx, "pay-set"); err == nil {
		t.Fatal("deleted a posted settlement")
	}
	if _, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-set", Reason: "undo"}); err != nil {
		t.Fatal(err)
	}
	var reversal *financetypes.Journal
	for _, j := range repo.journals {
		if j != nil && j.DedupeKey == "payment_void:pay-set" {
			reversal = j
		}
	}
	if reversal == nil || reversal.TotalDebit != 50 || reversal.TotalCredit != 50 {
		t.Fatalf("settlement reversal = %+v", reversal)
	}
	rows, _, err := crud.NewCRUDPort(mock).List(ctx, "CustomerTransaction", map[string]any{
		"reference_id": "pay-set", "transaction_type": "void_reversal",
	}, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["amount"] != 50.0 {
		t.Fatalf("statement reversal = %#v", rows)
	}
}

func TestVoidPaymentAccounting_ReversesSettlementDrawer(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "usr-admin",
	})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-set", "tenant_id": "tenant-1", "company_id": "company-1",
		"amount": 50.0, "payment_method": "cash", "payment_number": "SET-1",
		"payment_type": "customer_settlement", "status": "completed", "customer_id": "cust-1",
	})
	mock.Seed("CashMovement", map[string]any{
		"id": "cm-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"register_id": "reg-1", "session_id": "sess-1", "movement_type": "pay_in",
		"amount": 50.0, "reference_type": "customer_settlement", "reference_id": "pay-set",
	})
	orig := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	repo := &stubFinanceRepo{
		entityRepo:     entityRepo.CRUDPort,
		journalsByKey:  map[string]*financetypes.Journal{"customer-settlement:pay-set": {BaseModel: store.BaseModel{ID: "j-set"}, Status: "posted", JournalDate: &orig}},
		accountsByType: map[string]string{"cash": "acc-cash", "accounts_receivable": "acc-ar"},
	}
	entityRepo.finance = repo
	mock.Seed("TransactionLedger", map[string]any{"id": "l-set-dr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-set", "account_id": "acc-cash", "debit": 50.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-set-cr", "tenant_id": "tenant-1", "company_id": "company-1",
		"journal_id": "j-set", "account_id": "acc-ar", "debit": 0.0, "credit": 50.0})
	reg := pluginkit.NewServiceRegistry()
	drawer := &fakeDrawer{}
	reg.Register(plugincaps.CapPOSSessionOps, plugincaps.POSSessionOpsPort(drawer))
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: entityRepo, EventBus: events.NewBus(), Registry: reg, TxMgr: &stubFinanceTxManager{},
	}), repo).(*DefaultService)
	if _, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-set", Reason: "undo"}); err != nil {
		t.Fatal(err)
	}
	if len(drawer.reqs) != 1 || drawer.reqs[0].Type != "refund" || drawer.reqs[0].Amount != 50 || drawer.reqs[0].RegisterID != "reg-1" || drawer.reqs[0].IdempotencyKey != "settle-cash-void:pay-set" {
		t.Fatalf("drawer reversal = %+v", drawer.reqs)
	}

	drawer.err = apperr.Conflict("cash adjustments require an open session").WithDetails(map[string]any{"reason": "session_not_open"})
	mock.Seed("Payment", map[string]any{
		"id": "pay-closed", "tenant_id": "tenant-1", "company_id": "company-1",
		"amount": 20.0, "payment_method": "cash", "payment_type": "customer_settlement",
		"status": "completed", "customer_id": "cust-1",
	})
	mock.Seed("CashMovement", map[string]any{
		"id": "cm-2", "tenant_id": "tenant-1", "company_id": "company-1",
		"register_id": "reg-1", "session_id": "sess-old", "movement_type": "pay_in",
		"amount": 20.0, "reference_type": "customer_settlement", "reference_id": "pay-closed",
	})
	if _, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-closed"}); err != nil {
		t.Fatalf("a closed drawer must not block the void: %v", err)
	}
	drawer.err = apperr.Conflict("the register has an open session; adjust cash through that session").WithDetails(map[string]any{"reason": "register_has_open_session"})
	if err := svc.reversePaymentDrawer(ctx, "tenant-1", "company-1", &financetypes.Payment{BaseModel: store.BaseModel{ID: "pay-set"}}); !apperr.IsConflict(err) {
		t.Fatalf("a register with a different open session was ignored: %v", err)
	}
}

func TestReverseSettlementDrawerRequiresOneValidMovementAndPOS(t *testing.T) {
	for _, tc := range []struct {
		name      string
		amounts   []any
		register  bool
		wantError bool
		deferred  bool
	}{
		{name: "no original drawer movement", register: false},
		// The refund waits on the outbox for POS (stockpost), as the void
		// goes through without it.
		{name: "POS unavailable", amounts: []any{50.0}, deferred: true},
		{name: "invalid drawer amount", amounts: []any{"invalid"}, register: true, wantError: true},
		{name: "multiple drawer movements", amounts: []any{20.0, 30.0}, register: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			ids := []string{"cash-1", "cash-2"}
			for i, amount := range tc.amounts {
				mock.Seed("CashMovement", map[string]any{
					"id": ids[i], "tenant_id": "t1", "company_id": "c1",
					"register_id": "reg-1", "session_id": "sess-1", "movement_type": "pay_in",
					"amount": amount, "reference_type": "customer_settlement", "reference_id": "pay-1",
				})
			}
			reg := pluginkit.NewServiceRegistry()
			drawer := &fakeDrawer{}
			if tc.register {
				reg.Register(plugincaps.CapPOSSessionOps, plugincaps.POSSessionOpsPort(drawer))
			}
			crudPort := crud.NewCRUDPort(mock)
			outbox := &recordingDrawerOutbox{}
			svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
				CRUD: crudPort, Registry: reg, EventBus: events.NewBus(), Outbox: outbox,
			}), &stubFinanceRepo{entityRepo: crudPort}).(*DefaultService)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			err := svc.reversePaymentDrawer(ctx, "t1", "c1", &financetypes.Payment{
				BaseModel: store.BaseModel{ID: "pay-1"}, Amount: 50,
			})
			if (err != nil) != tc.wantError || len(drawer.reqs) != 0 {
				t.Fatalf("drawer reversal error = %v, calls = %+v", err, drawer.reqs)
			}
			if deferred := len(outbox.events) == 1 && outbox.events[0].Type == stockpost.EventRegisterCashRequested; deferred != tc.deferred {
				t.Fatalf("deferred refund = %v (%+v), want %v", deferred, outbox.events, tc.deferred)
			}
		})
	}
}

type recordingDrawerOutbox struct{ events []events.Event }

func (o *recordingDrawerOutbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}

func TestVoidPaymentAccountingReversesStoreCreditDeposit(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-deposit", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"payment_type": "store_credit_deposit", "payment_method": "cash", "customer_id": "cust-1", "amount": 30.0,
	})
	mock.Seed("CashMovement", map[string]any{
		"id": "cash-deposit", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "session_id": "sess-1", "movement_type": "pay_in", "amount": 30.0,
		"reference_type": "store_credit_deposit", "reference_id": "pay-deposit",
	})
	mock.Seed("TransactionLedger", map[string]any{
		"id": "ledger-cash", "tenant_id": "t1", "company_id": "c1", "journal_id": "journal-deposit",
		"account_id": "acc-cash", "debit": 30.0, "credit": 0.0,
	})
	mock.Seed("TransactionLedger", map[string]any{
		"id": "ledger-credit", "tenant_id": "t1", "company_id": "c1", "journal_id": "journal-deposit",
		"account_id": "acc-credit", "debit": 0.0, "credit": 30.0,
	})
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	financeRepo := &stubFinanceRepo{
		entityRepo: entityRepo.CRUDPort,
		journalsByKey: map[string]*financetypes.Journal{
			"store-credit-deposit:pay-deposit": {BaseModel: store.BaseModel{ID: "journal-deposit"}, Status: "posted"},
		},
		accountsByType: map[string]string{"cash": "acc-cash", "customer_credit_liability": "acc-credit"},
	}
	entityRepo.finance = financeRepo
	reg := pluginkit.NewServiceRegistry()
	drawer := &fakeDrawer{}
	credit := &recordingVoidCredit{}
	reg.Register(plugincaps.CapPOSSessionOps, plugincaps.POSSessionOpsPort(drawer))
	reg.Register(plugincaps.CapCustomerCredit, plugincaps.CustomerCreditPort(credit))
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: entityRepo, EventBus: events.NewBus(), Registry: reg, TxMgr: &stubFinanceTxManager{},
	}), financeRepo).(*DefaultService)
	out, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-deposit"})
	if err != nil {
		t.Fatal(err)
	}
	if out.JournalID == "" || len(credit.reqs) != 1 || credit.reqs[0].Amount != 30 ||
		credit.reqs[0].ReferenceType != "payment_void" || credit.reqs[0].ReferenceID != "pay-deposit" {
		t.Fatalf("deposit journal and credit reversal = %+v, %+v", out, credit.reqs)
	}
	if len(drawer.reqs) != 1 || drawer.reqs[0].Type != "refund" || drawer.reqs[0].Amount != 30 ||
		drawer.reqs[0].Reason != "store_credit_deposit_void" || drawer.reqs[0].IdempotencyKey != "store-credit-cash-void:pay-deposit" {
		t.Fatalf("deposit drawer reversal = %+v", drawer.reqs)
	}
	mock.Seed("CashMovement", map[string]any{
		"id": "cash-legacy", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "session_id": "sess-1", "movement_type": "pay_in", "amount": 10.0,
		"reference_type": "customer_settlement", "reference_id": "pay-legacy",
	})
	if err := svc.reversePaymentDrawer(ctx, "t1", "c1", &financetypes.Payment{
		BaseModel: store.BaseModel{ID: "pay-legacy"}, PaymentType: "store_credit_deposit",
	}); err != nil || len(drawer.reqs) != 2 || drawer.reqs[1].Amount != 10 {
		t.Fatalf("legacy deposit drawer reversal = %+v, %v", drawer.reqs, err)
	}
}

// A disbursement voided while it waits for its approval chain closes the
// request, so the approvers' inbox does not keep one nobody can decide.
func TestVoidPaymentAccounting_ClosesAPendingSupplierPaymentApproval(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "usr-admin"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-held", "tenant_id": "tenant-1", "company_id": "company-1", "supplier_id": "sup-1",
		"amount": 500.0, "payment_method": "bank_transfer", "payment_number": "PAY-HELD", "payment_type": "disbursement",
		"direction": "out", "status": "pending",
	})
	mock.Seed("ApprovalWorkflow", map[string]any{
		"id": "aw-held", "tenant_id": "tenant-1", "company_id": "company-1",
		"entity_type": approvalchain.RecordSupplierPayment, "entity_id": "pay-held", "status": "pending",
	})
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock)}
	repo := &stubFinanceRepo{entityRepo: entityRepo.CRUDPort, accountsByType: map[string]string{"cash": "acc-cash", "accounts_payable": "acc-ap"}}
	entityRepo.finance = repo
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, EventBus: events.NewBus(),
		Registry: pluginkit.NewServiceRegistry(), TxMgr: &stubFinanceTxManager{}}), repo)

	if _, err := svc.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: "pay-held", Reason: "Duplicate"}); err != nil {
		t.Fatalf("VoidPaymentAccounting: %v", err)
	}
	request, err := crud.NewCRUDPort(mock).Get(ctx, "ApprovalWorkflow", "aw-held")
	if err != nil {
		t.Fatal(err)
	}
	if request["status"] == "pending" {
		t.Fatalf("approval request = %#v, want it closed", request)
	}
}
