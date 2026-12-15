package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type paymentEditOnTx struct {
	edit func() error
}

func (m *paymentEditOnTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	if m.edit != nil {
		edit := m.edit
		m.edit = nil
		if err := edit(); err != nil {
			return err
		}
	}
	return fn(ctx, nil)
}

func (m *paymentEditOnTx) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

func TestProcessPaymentAccountingUsesLockedPaymentAmount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1", "customer_id": "cust-1", "total": 100.0, "amount_paid": 0.0, "balance_due": 100.0, "status": "sent"})
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "amount": 40.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-1", "status": "completed", "payment_type": "receipt"})
	port := crud.NewCRUDPort(mock)
	base := &financeRepoForAccountingTests{issuedInvoicesJournaled: true, accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"}, entityRepo: port}
	finance := &trackingFinanceRepo{financeRepoForAccountingTests: base}
	txMgr := &paymentEditOnTx{edit: func() error {
		_, err := port.Update(ctx, "Payment", "pay-1", map[string]any{"amount": 20.0})
		return err
	}}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &stubEntityRepo{CRUDPort: port, finance: finance}, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: txMgr}), finance)
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	invoice, err := port.Get(ctx, "Invoice", "inv-1")
	if err != nil {
		t.Fatal(err)
	}
	if finance.journal == nil || finance.journal.TotalDebit != 20 || invoice["amount_paid"] != 20.0 {
		t.Fatalf("posted stale payment amount: journal=%+v invoice=%+v", finance.journal, invoice)
	}
	if _, err := port.Update(ctx, "Payment", "pay-1", map[string]any{"amount": 0.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err == nil {
		t.Fatal("an existing journal hid an invalid payment amount")
	}
}

func TestProcessPaymentAccountingRecognizesInvoiceReference(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1", "customer_id": "cust-1", "total": 100.0, "amount_paid": 0.0, "balance_due": 100.0, "status": "sent"})
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "amount": 40.0, "payment_method": "cash", "reference_type": " Invoice ", "reference_id": " inv-1 ", "status": "completed", "payment_type": "receipt"})
	port := crud.NewCRUDPort(mock)
	finance := &financeRepoForAccountingTests{issuedInvoicesJournaled: true, accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"}, entityRepo: port}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &stubEntityRepo{CRUDPort: port, finance: finance}, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: &paymentEditOnTx{}}), finance)
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	invoice, err := port.Get(ctx, "Invoice", "inv-1")
	if err != nil {
		t.Fatal(err)
	}
	if invoice["amount_paid"] != 40.0 || invoice["balance_due"] != 60.0 {
		t.Fatalf("invoice reference was not settled: %+v", invoice)
	}
}

// A payment posted without a paid date was paid the day it is journaled:
// open items and the payments list date it by paid_at, and fell back to the
// day a pending payment was created. A date it already has is kept.
func TestProcessPaymentAccountingStampsPaidAt(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "amount": 40.0, "payment_method": "cash", "status": "completed", "payment_type": "receipt", "customer_id": "cust-1"})
	mock.Seed("Payment", map[string]any{"id": "pay-2", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-2", "amount": 40.0, "payment_method": "cash", "status": "completed", "payment_type": "receipt", "customer_id": "cust-1", "paid_at": "2026-09-20T10:00:00Z"})
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	port := crud.NewCRUDPort(mock)
	finance := &financeRepoForAccountingTests{accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"}, entityRepo: port}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &stubEntityRepo{CRUDPort: port, finance: finance}, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: &paymentEditOnTx{}}), finance)
	for _, id := range []string{"pay-1", "pay-2"} {
		if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if stored, _ := port.Get(ctx, "Payment", "pay-1"); stored["paid_at"] == nil {
		t.Fatalf("posted payment has no paid date: %+v", stored)
	}
	if stored, _ := port.Get(ctx, "Payment", "pay-2"); stored["paid_at"] != "2026-09-20T10:00:00Z" {
		t.Fatalf("posting changed the paid date: %+v", stored)
	}
}

func TestProcessPaymentAccountingRequiresInvoiceReferenceID(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "amount": 40.0, "payment_method": "cash", "reference_type": " Invoice ", "reference_id": "", "status": "completed", "payment_type": "receipt"})
	port := crud.NewCRUDPort(mock)
	base := &financeRepoForAccountingTests{accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"}, entityRepo: port}
	finance := &trackingFinanceRepo{financeRepoForAccountingTests: base}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &stubEntityRepo{CRUDPort: port, finance: finance}, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: &paymentEditOnTx{}}), finance)
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); !apperr.IsBadRequest(err) {
		t.Fatalf("invoice payment without reference_id: got %v, want validation", err)
	}
	if finance.journal != nil {
		t.Fatalf("invalid invoice payment posted a journal: %+v", finance.journal)
	}
}

// A completed payment saved through the generic entity path is posted and
// applied to its invoice in the save transaction; a posting the ledger
// refuses refuses the save.
func TestPaymentSave_CompletedPaymentIsPostedInTheSave(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"customer_id": "cust-1", "total": 100.0, "amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})
	base := &financeRepoForAccountingTests{issuedInvoicesJournaled: true,
		accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}
	finance := &trackingFinanceRepo{financeRepoForAccountingTests: base}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance)

	payment := map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "amount": 40.0,
		"payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-1", "status": "completed",
		"payment_type": "receipt",
	}
	if _, err := svc.Payments().Create(ctx, payment); err != nil {
		t.Fatal(err)
	}
	if finance.createCalls != 1 || finance.journal == nil || finance.journal.ReferenceID != "pay-1" {
		t.Fatalf("payment journal not posted in the save: calls=%d journal=%+v", finance.createCalls, finance.journal)
	}
	inv, _ := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-1")
	if inv["amount_paid"] != 40.0 || inv["status"] != "partially_paid" {
		t.Fatalf("payment not applied to its invoice: %+v", inv)
	}

	// Re-saving the posted payment posts nothing more.
	if _, err := svc.Payments().Update(ctx, "pay-1", map[string]any{"notes": "receipt filed"}); err != nil {
		t.Fatal(err)
	}
	if finance.createCalls != 1 {
		t.Fatalf("re-save posted again: %d journals", finance.createCalls)
	}
	for _, tc := range []struct {
		name  string
		patch map[string]any
	}{
		{"amount", map[string]any{"amount": 50.0}},
		{"currency", map[string]any{"currency": "EUR"}},
		{"payment method", map[string]any{"payment_method": "bank_transfer"}},
		{"payment date", map[string]any{"paid_at": "2026-03-01T00:00:00Z"}},
		{"payment number", map[string]any{"payment_number": "PAY-OTHER"}},
		{"invoice reference", map[string]any{"reference_id": "inv-2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Payments().Update(ctx, "pay-1", tc.patch); err == nil {
				t.Fatal("posted payment's accounting fields changed")
			}
		})
	}

	// Overpaying the invoice is refused, and so is the save.
	over := map[string]any{
		"id": "pay-2", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-2", "amount": 500.0,
		"payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-1", "status": "completed",
	}
	if _, err := svc.Payments().Create(ctx, over); err == nil {
		t.Fatal("an overpayment must refuse the save")
	}
}

// A payment saved without a number gets one, and one on an invoice carries
// that invoice's number and customer for the payments list.
func TestPaymentSave_StampsNumberAndInvoiceReference(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-7",
		"customer_id": "cust-1", "customer_name": "Amal", "total": 100.0, "amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})
	base := &financeRepoForAccountingTests{issuedInvoicesJournaled: true,
		accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}
	finance := &trackingFinanceRepo{financeRepoForAccountingTests: base}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance)

	if _, err := svc.Payments().Create(ctx, map[string]any{
		"id": "pay-9", "tenant_id": "t1", "company_id": "c1", "amount": 40.0,
		"payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-1", "status": "completed",
		"payment_type": "receipt",
	}); err != nil {
		t.Fatal(err)
	}
	stored, _ := crud.NewCRUDPort(mock).Get(ctx, "Payment", "pay-9")
	if n, _ := stored["payment_number"].(string); !strings.HasPrefix(n, "PAY-") {
		t.Fatalf("payment number not defaulted: %+v", stored)
	}
	if stored["reference_number"] != "INV-7" || stored["customer_id"] != "cust-1" || stored["customer_name"] != "Amal" {
		t.Fatalf("invoice reference not stamped: %+v", stored)
	}
}

func TestStampPaymentFromInvoice_IgnoresAnotherCompanysInvoice(t *testing.T) {
	data := map[string]any{"company_id": "c1", "payment_type": "receipt"}
	stampPaymentFromInvoice(data, map[string]any{"company_id": "c2", "invoice_number": "INV-1", "customer_name": "X"}, "c1")
	if _, ok := data["reference_number"]; ok {
		t.Fatalf("a foreign invoice must not be copied: %+v", data)
	}
	// A payment that names no company is judged by the caller's active company.
	noCompany := map[string]any{"payment_type": "receipt"}
	stampPaymentFromInvoice(noCompany, map[string]any{"company_id": "c2", "invoice_number": "INV-1", "customer_name": "X"}, "c1")
	if _, ok := noCompany["reference_number"]; ok {
		t.Fatalf("a foreign invoice must not be copied when the payment names no company: %+v", noCompany)
	}
}
