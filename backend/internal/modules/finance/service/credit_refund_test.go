package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// refundStubRepo is the finance stub with refunds of credit balances kept in
// memory.
type refundStubRepo struct {
	*stubFinanceRepo
	refunds []types.CreditRefundAllocation
	voided  map[string]bool
}

func (r *refundStubRepo) CreateCreditRefundAllocation(_ context.Context, a *types.CreditRefundAllocation) error {
	a.ID = fmt.Sprintf("refund-alloc-%d", len(r.refunds)+1)
	r.refunds = append(r.refunds, *a)
	return nil
}

func (r *refundStubRepo) live(match func(types.CreditRefundAllocation) bool) []types.CreditRefundAllocation {
	var out []types.CreditRefundAllocation
	for _, a := range r.refunds {
		if !r.voided[a.ID] && match(a) {
			out = append(out, a)
		}
	}
	return out
}

func (r *refundStubRepo) CreditRefundAllocationsFrom(_ context.Context, _, _, sourceType, sourceID string) ([]types.CreditRefundAllocation, error) {
	return r.live(func(a types.CreditRefundAllocation) bool { return a.SourceType == sourceType && a.SourceID == sourceID }), nil
}

func (r *refundStubRepo) CreditRefundAllocationsOf(_ context.Context, _, _, refundID string) ([]types.CreditRefundAllocation, error) {
	return r.live(func(a types.CreditRefundAllocation) bool { return a.RefundID == refundID }), nil
}

func (r *refundStubRepo) VoidCreditRefundAllocations(_ context.Context, _, _, refundID string) ([]types.CreditRefundAllocation, error) {
	out := r.live(func(a types.CreditRefundAllocation) bool { return a.RefundID == refundID })
	if r.voided == nil {
		r.voided = map[string]bool{}
	}
	for _, a := range out {
		r.voided[a.ID] = true
	}
	return out, nil
}

// RefundablePaymentIDs lists the party's completed payments of the side's
// types; refundSources measures what is open of each.
func (r *refundStubRepo) RefundablePaymentIDs(ctx context.Context, _, _, side, partyID string) ([]string, error) {
	field, kinds := "customer_id", types.ReceivablePaymentTypes
	if side == types.SidePayable {
		field, kinds = "supplier_id", types.PayablePaymentTypes
	}
	rows, _, err := r.entityRepo.List(ctx, "Payment", map[string]any{field: partyID}, 100, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, row := range rows {
		for _, k := range kinds {
			if crud.Stringify(row["payment_type"]) == k && crud.Stringify(row["status"]) == "completed" {
				out = append(out, crud.Stringify(row["id"]))
			}
		}
	}
	return out, nil
}

func newRefundTestService(t *testing.T, mock *testutil.MockEntityRepository) (*DefaultService, context.Context, *refundStubRepo) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	if company, _ := mock.Get(ctx, "Company", "c1"); company == nil {
		mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	}
	mock.Seed("Account", map[string]any{"id": "bank-1", "tenant_id": "t1", "company_id": "c1", "account_code": "1010",
		"account_name": "Bank", "account_type": "asset", "account_subtype": "bank", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "rev-1", "tenant_id": "t1", "company_id": "c1", "account_code": "4000",
		"account_type": "revenue", "is_active": true})
	finance := &refundStubRepo{stubFinanceRepo: &stubFinanceRepo{accountsByType: map[string]string{
		"accounts_receivable": "ar", "accounts_payable": "ap", "exchange_gain_loss": "fx",
	}, journalsByKey: journaledInvoices("cn-1", "inv-1", "cn-usd", "pcn-1")}}
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	finance.entityRepo = entityRepo.CRUDPort
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: entityRepo, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{},
	}), finance).(*DefaultService)
	return svc, ctx, finance
}

// A customer with a 100 credit note (January) and a 80 receipt (February)
// that settled 30 of an invoice: 150 of credit, the note first.
func seedCustomerCredit(mock *testutil.MockEntityRepository) {
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Mona Adel"})
	mock.Seed("Invoice", map[string]any{
		"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1", "invoice_type": "credit_note",
		"status": "sent", "customer_id": "cust-1", "invoice_date": "2026-01-05", "currency": "USD", "exchange_rate": 1.0,
		"total": 100.0, "balance_due": 100.0, "amount_paid": 0.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1", "invoice_type": "sales",
		"status": "paid", "customer_id": "cust-1", "invoice_date": "2026-01-20", "currency": "USD", "exchange_rate": 1.0,
		"total": 30.0, "balance_due": 0.0, "amount_paid": 30.0,
	})
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "payment_type": "receipt",
		"status": "completed", "customer_id": "cust-1", "amount": 80.0, "currency": "USD", "exchange_rate": 1.0,
		"paid_at": "2026-02-01T00:00:00Z", "payment_method": "cash",
	})
}

func refundRequest(amount float64, key string) types.RefundCreditRequest {
	return types.RefundCreditRequest{
		Side: types.SideReceivable, PartyID: "cust-1", Amount: amount, PaymentAccountID: "bank-1",
		Date: "2026-03-01", Reference: "TRF-77", Notes: "Closing the account", IdempotencyKey: key,
	}
}

func TestRefundCredit_CustomerConsumesCreditsOldestFirst(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	finance.allocations = []types.InvoiceAllocation{{ID: "a-1", InvoiceID: "inv-1", SourceType: types.AllocationPayment, SourceID: "pay-1", Amount: 30}}

	credit, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: "receivable", PartyID: "cust-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(credit.Currencies) != 1 || credit.Currencies[0].Currency != "USD" || credit.Currencies[0].Available != 150 ||
		len(credit.Currencies[0].Sources) != 2 || credit.Currencies[0].Sources[0].ID != "cn-1" || credit.Currencies[0].Sources[1].Available != 50 {
		t.Fatalf("refundable credit = %+v", credit)
	}

	out, err := svc.RefundCredit(ctx, refundRequest(120, "key-1"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Amount != 120 || out.Remaining != 30 || len(out.Credits) != 2 ||
		out.Credits[0] != (types.RefundedCredit{Kind: "credit_note", ID: "cn-1", Number: "CN-1", Amount: 100}) ||
		out.Credits[1] != (types.RefundedCredit{Kind: "payment", ID: "pay-1", Number: "PAY-1", Amount: 20}) {
		t.Fatalf("refund = %+v", out)
	}
	note, _ := mock.Get(ctx, "Invoice", "cn-1")
	if note["balance_due"] != 0.0 || note["amount_paid"] != 100.0 || note["status"] != "paid" {
		t.Fatalf("credit note after refund = %+v", note)
	}
	payment, _ := mock.Get(ctx, "Payment", out.PaymentID)
	if payment["payment_type"] != types.PaymentTypeCustomerRefund || payment["direction"] != "out" || payment["status"] != "completed" ||
		payment["customer_id"] != "cust-1" || payment["customer_name"] != "Mona Adel" || payment["bank_account"] != "bank-1" ||
		payment["payment_method"] != "bank_transfer" || payment["reference_number"] != "TRF-77" || payment["amount"] != 120.0 {
		t.Fatalf("refund payment = %+v", payment)
	}
	j := finance.createdJournal
	if j == nil || j.DedupeKey != "payment:"+out.PaymentID || j.JournalDate == nil || !j.JournalDate.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("refund journal = %+v", j)
	}
	if got := entriesByAccount(finance.createdEntries); len(got) != 2 || got["ar"] != 120 || got["bank-1"] != -120 {
		t.Fatalf("refund lines = %+v", finance.createdEntries)
	}
	for _, e := range finance.createdEntries {
		if e.AccountID == "ar" && e.CustomerID != "cust-1" {
			t.Fatalf("the AR line names no customer: %+v", e)
		}
	}
	after, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: "receivable", PartyID: "cust-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Currencies) != 1 || after.Currencies[0].Available != 30 || after.Currencies[0].Sources[0].ID != "pay-1" {
		t.Fatalf("credit after refund = %+v", after)
	}
}

func TestRefundCredit_RefusesMoreThanTheCredit(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)

	_, err := svc.RefundCredit(ctx, refundRequest(180.5, "key-over"))
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Refund 180.00 or less") {
		t.Fatalf("over-refund err = %v", err)
	}
	if finance.createdJournal != nil || len(finance.refunds) != 0 {
		t.Fatalf("a refused refund posted: %+v %+v", finance.createdJournal, finance.refunds)
	}
	for name, req := range map[string]types.RefundCreditRequest{
		"no account":     {Side: "receivable", PartyID: "cust-1", Amount: 10, IdempotencyKey: "k"},
		"no key":         {Side: "receivable", PartyID: "cust-1", Amount: 10, PaymentAccountID: "bank-1"},
		"bad side":       {Side: "sideways", PartyID: "cust-1", Amount: 10, PaymentAccountID: "bank-1", IdempotencyKey: "k"},
		"part cents":     {Side: "receivable", PartyID: "cust-1", Amount: 10.555, PaymentAccountID: "bank-1", IdempotencyKey: "k"},
		"future":         {Side: "receivable", PartyID: "cust-1", Amount: 10, PaymentAccountID: "bank-1", IdempotencyKey: "k", Date: time.Now().AddDate(0, 0, 3).Format(time.DateOnly)},
		"revenue acct":   {Side: "receivable", PartyID: "cust-1", Amount: 10, PaymentAccountID: "rev-1", IdempotencyKey: "k"},
		"no such note":   {Side: "receivable", PartyID: "cust-1", Amount: 10, PaymentAccountID: "bank-1", IdempotencyKey: "k", SourceIDs: []string{"inv-1"}},
		"other currency": {Side: "receivable", PartyID: "cust-1", Amount: 10, PaymentAccountID: "bank-1", IdempotencyKey: "k", Currency: "EUR"},
	} {
		if _, err := svc.RefundCredit(ctx, req); !apperr.IsBadRequest(err) {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

func TestRefundCredit_RetryReturnsTheFirstRefund(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)

	first, err := svc.RefundCredit(ctx, refundRequest(50, "key-retry"))
	if err != nil {
		t.Fatal(err)
	}
	journals := len(finance.journals)
	again, err := svc.RefundCredit(ctx, refundRequest(50, "key-retry"))
	if err != nil {
		t.Fatal(err)
	}
	if !again.AlreadyRecorded || again.PaymentID != first.PaymentID || again.JournalID != first.JournalID ||
		len(again.Credits) != 1 || again.Credits[0].Amount != 50 || len(finance.journals) != journals || len(finance.refunds) != 1 {
		t.Fatalf("retry = %+v (journals %d -> %d)", again, journals, len(finance.journals))
	}
	if _, err := svc.RefundCredit(ctx, refundRequest(60, "key-retry")); !apperr.IsConflict(err) {
		t.Fatalf("same key, other amount: err = %v", err)
	}
}

func TestRefundCredit_VoidRestoresTheCredit(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)

	out, err := svc.RefundCredit(ctx, refundRequest(120, "key-void"))
	if err != nil {
		t.Fatal(err)
	}
	// The receipt a refund paid part of cannot be voided under it.
	if _, err := svc.VoidPaymentAccounting(ctx, types.VoidPaymentAccountingRequest{PaymentID: "pay-1"}); !apperr.IsBadRequest(err) ||
		!strings.Contains(err.Error(), "Void the refund first") {
		t.Fatalf("voiding the refunded receipt: err = %v", err)
	}
	for _, e := range finance.createdEntries {
		mock.Seed("TransactionLedger", map[string]any{"id": "l-" + e.AccountID, "tenant_id": "t1", "company_id": "c1",
			"journal_id": out.JournalID, "account_id": e.AccountID, "debit": e.Debit, "credit": e.Credit, "customer_id": e.CustomerID})
	}
	if _, err := svc.VoidPaymentAccounting(ctx, types.VoidPaymentAccountingRequest{PaymentID: out.PaymentID, Reason: "Bank returned it"}); err != nil {
		t.Fatal(err)
	}
	if j := finance.createdJournal; j.DedupeKey != "payment_void:"+out.PaymentID {
		t.Fatalf("void journal = %+v", j)
	}
	if got := entriesByAccount(finance.createdEntries); got["ar"] != -120 || got["bank-1"] != 120 {
		t.Fatalf("void lines = %+v", finance.createdEntries)
	}
	note, _ := mock.Get(ctx, "Invoice", "cn-1")
	if note["balance_due"] != 100.0 || note["amount_paid"] != 0.0 || note["status"] != "sent" {
		t.Fatalf("credit note after void = %+v", note)
	}
	credit, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: "receivable", PartyID: "cust-1"})
	if err != nil {
		t.Fatal(err)
	}
	if credit.Currencies[0].Available != 180 {
		t.Fatalf("credit after void = %+v", credit)
	}
}

func TestRefundCredit_CreditNoteVoidWaitsForItsRefund(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, _ := newRefundTestService(t, mock)
	if _, err := svc.RefundCredit(ctx, refundRequest(40, "key-note")); err != nil {
		t.Fatal(err)
	}
	note, _ := mock.Get(ctx, "Invoice", "cn-1")
	err := svc.reverseIssuedInvoice(ctx, "cn-1", note, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Part of this credit note was refunded") {
		t.Fatalf("voiding a refunded credit note: err = %v", err)
	}
}

// A supplier's overpayment comes back into the bank: Dr bank / Cr AP.
func TestRefundCredit_SupplierPaysBack(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("vendor", map[string]any{"id": "sup-1", "tenant_id": "t1", "company_id": "c1", "name": "Nile Paper"})
	mock.Seed("Payment", map[string]any{
		"id": "dis-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-9", "payment_type": "disbursement",
		"status": "completed", "supplier_id": "sup-1", "amount": 75.0, "currency": "USD", "exchange_rate": 1.0,
		"paid_at": "2026-02-10T00:00:00Z", "payment_method": "bank_transfer",
	})
	svc, ctx, finance := newRefundTestService(t, mock)
	out, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 75, PaymentAccountID: "1010", IdempotencyKey: "key-sup",
	})
	if err != nil {
		t.Fatal(err)
	}
	payment, _ := mock.Get(ctx, "Payment", out.PaymentID)
	if payment["payment_type"] != types.PaymentTypeSupplierRefund || payment["direction"] != "in" || payment["supplier_name"] != "Nile Paper" {
		t.Fatalf("supplier refund payment = %+v", payment)
	}
	if got := entriesByAccount(finance.createdEntries); got["bank-1"] != 75 || got["ap"] != -75 {
		t.Fatalf("supplier refund lines = %+v", finance.createdEntries)
	}
	for _, e := range finance.createdEntries {
		if e.AccountID == "ap" && e.SupplierID != "sup-1" {
			t.Fatalf("the AP line names no supplier: %+v", e)
		}
	}
	if out.Remaining != 0 || len(out.Credits) != 1 || out.Credits[0].ID != "dis-1" {
		t.Fatalf("supplier refund = %+v", out)
	}
}

// A dollar credit note booked at 48 refunded when the dollar is at 55: AR is
// relieved at 48, the bank pays at 55 and the difference is an exchange loss.
func TestRefundCredit_ForeignCreditPostsTheExchangeDifference(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Mona Adel"})
	mock.Seed("Invoice", map[string]any{
		"id": "cn-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-USD", "invoice_type": "credit_note",
		"status": "sent", "customer_id": "cust-1", "invoice_date": "2026-08-05", "currency": "USD", "exchange_rate": 48.0,
		"total": 100.0, "balance_due": 100.0, "amount_paid": 0.0,
	})
	svc, ctx, finance := newRefundTestService(t, mock)

	credit, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: "receivable", PartyID: "cust-1"})
	if err != nil {
		t.Fatal(err)
	}
	if credit.BaseCurrency != "EGP" || len(credit.Currencies) != 1 || credit.Currencies[0].Currency != "USD" || credit.Currencies[0].Available != 100 {
		t.Fatalf("refundable credit = %+v", credit)
	}
	if _, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "receivable", PartyID: "cust-1", Amount: 100, PaymentAccountID: "bank-1", Date: "2026-09-15", IdempotencyKey: "key-egp",
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("an EGP refund of USD credit: err = %v", err)
	}
	out, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "receivable", PartyID: "cust-1", Amount: 100, Currency: "usd", PaymentAccountID: "bank-1", Date: "2026-09-15", IdempotencyKey: "key-usd",
	})
	if err != nil {
		t.Fatal(err)
	}
	payment, _ := mock.Get(ctx, "Payment", out.PaymentID)
	if payment["currency"] != "USD" || payment["exchange_rate"] != 55.0 {
		t.Fatalf("refund payment = %+v", payment)
	}
	if got := entriesByAccount(finance.createdEntries); got["ar"] != 4800 || got["bank-1"] != -5500 || got["fx"] != 700 {
		t.Fatalf("foreign refund lines = %+v", finance.createdEntries)
	}
}

// A refund pays back only credit that existed on its day: dated between the
// credit note (5 Jan) and the receipt (1 Feb), it may use the note but not the
// receipt, and before either it has nothing to pay back.
func TestRefundCredit_UsesOnlyCreditDatedOnOrBeforeIt(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	finance.allocations = []types.InvoiceAllocation{{ID: "a-1", InvoiceID: "inv-1", SourceType: types.AllocationPayment, SourceID: "pay-1", Amount: 30}}

	mid := refundRequest(120, "key-mid")
	mid.Date = "2026-01-15"
	if _, err := svc.RefundCredit(ctx, mid); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("a refund of 120 on 15 Jan, with only the 100 note there, err = %v", err)
	}

	named := refundRequest(20, "key-named")
	named.Date = "2026-01-15"
	named.SourceIDs = []string{"pay-1"}
	if _, err := svc.RefundCredit(ctx, named); err == nil || !strings.Contains(err.Error(), "Date the refund on or after 2026-02-01") {
		t.Fatalf("a refund on 15 Jan of the 1 Feb receipt, err = %v", err)
	}

	early := refundRequest(10, "key-early")
	early.Date = "2026-01-01"
	if _, err := svc.RefundCredit(ctx, early); err == nil || !strings.Contains(err.Error(), "Date the refund on or after 2026-01-05") {
		t.Fatalf("a refund before any credit, err = %v", err)
	}

	mid.Amount, mid.IdempotencyKey = 100, "key-mid-100"
	out, err := svc.RefundCredit(ctx, mid)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Credits) != 1 || out.Credits[0].ID != "cn-1" || out.Credits[0].Amount != 100 {
		t.Fatalf("the 15 Jan refund used %+v, want only the note", out.Credits)
	}
}

func seedSupplierPaymentApprovalChain(mock *testutil.MockEntityRepository, minAmount float64) {
	mock.Seed(approvalchain.Entity, map[string]any{
		"id": "chain-sp-1", "tenant_id": "t1", "company_id": "c1",
		"name": "Supplier payment sign-off", "record_type": approvalchain.RecordSupplierPayment,
		"min_amount": minAmount, "is_active": true,
		"stages": []map[string]any{{
			"name": "Manager", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 1,
		}},
	})
}

func seedSupplierCredit(mock *testutil.MockEntityRepository) {
	mock.Seed("vendor", map[string]any{"id": "sup-1", "tenant_id": "t1", "company_id": "c1", "name": "Nile Paper"})
	mock.Seed("Invoice", map[string]any{
		"id": "pcn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "PCN-1",
		"invoice_type": "purchase_credit_note", "status": "sent", "supplier_id": "sup-1",
		"invoice_date": "2026-01-10", "currency": "USD", "exchange_rate": 1.0,
		"total": 60.0, "balance_due": 60.0, "amount_paid": 0.0,
	})
	mock.Seed("Payment", map[string]any{
		"id": "dis-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-9", "payment_type": "disbursement",
		"status": "completed", "supplier_id": "sup-1", "amount": 40.0, "currency": "USD", "exchange_rate": 1.0,
		"paid_at": "2026-02-10T00:00:00Z", "payment_method": "bank_transfer",
	})
}

func TestRefundCredit_SupplierRefundRoutesThroughPaymentApprovalChain(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedSupplierCredit(mock)
	seedCustomerCredit(mock)
	seedSupplierPaymentApprovalChain(mock, 50)
	svc, ctx, finance := newRefundTestService(t, mock)

	// Below the chain's lower bound: posts immediately.
	small, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 20, PaymentAccountID: "1010", Date: "2026-03-01", IdempotencyKey: "key-sup-small",
	})
	if err != nil {
		t.Fatal(err)
	}
	if small.Status != "completed" || small.ApprovalID != "" || small.JournalID == "" || small.Remaining != 80 {
		t.Fatalf("below-threshold supplier refund = %+v, want completed immediately", small)
	}
	finance.createdJournal = nil
	finance.createdEntries = nil

	// Customer refunds never use the supplier_payment chain.
	custOut, err := svc.RefundCredit(ctx, refundRequest(80, "key-cust-direct"))
	if err != nil {
		t.Fatal(err)
	}
	if custOut.Status != "completed" || custOut.ApprovalID != "" || custOut.JournalID == "" {
		t.Fatalf("customer refund = %+v, want completed immediately", custOut)
	}
	finance.createdJournal = nil
	finance.createdEntries = nil

	// At/above the chain threshold: held pending, routed to supplier_payment, nothing posted yet.
	req := types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 80, PaymentAccountID: "1010",
		Date: "2026-03-01", Reference: "WIRE-88", Notes: "Q1 credit return", IdempotencyKey: "key-sup-ap",
	}
	pending, err := svc.RefundCredit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Status != "pending" || pending.ApprovalID == "" || pending.JournalID != "" ||
		len(pending.Credits) != 0 || pending.Remaining != 80 {
		t.Fatalf("routed supplier refund = %+v, want pending approval with nothing consumed", pending)
	}
	if finance.createdJournal != nil {
		t.Fatalf("pending supplier refund must not post a journal: %+v", finance.createdJournal)
	}
	payment, _ := mock.Get(ctx, "Payment", pending.PaymentID)
	if payment["status"] != "pending" || payment["payment_type"] != types.PaymentTypeSupplierRefund {
		t.Fatalf("pending refund payment = %+v", payment)
	}
	note, _ := mock.Get(ctx, "Invoice", "pcn-1")
	if note["balance_due"] != 40.0 {
		t.Fatalf("credit note balance changed while pending approval: %+v", note)
	}
	apReq, err := mock.Get(ctx, approvalchain.RequestEntity, pending.ApprovalID)
	if err != nil || apReq == nil || apReq["entity_type"] != approvalchain.RecordSupplierPayment || apReq["entity_id"] != pending.PaymentID {
		t.Fatalf("approval request = %+v, err=%v", apReq, err)
	}

	// Retry with the same key returns the existing pending request without opening a second one.
	retryOut, err := svc.RefundCredit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !retryOut.AlreadyRecorded || retryOut.PaymentID != pending.PaymentID || retryOut.Status != "pending" || retryOut.ApprovalID != pending.ApprovalID {
		t.Fatalf("retry of pending supplier refund = %+v", retryOut)
	}
	reqs, _, _ := mock.List(ctx, approvalchain.RequestEntity, map[string]any{"entity_id": pending.PaymentID}, 10, 0)
	if len(reqs) != 1 {
		t.Fatalf("retry opened duplicate approval requests: %d", len(reqs))
	}

	// Approving the chain request consumes the credits and posts Dr Bank / Cr AP.
	approverCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-mgr", Role: "manager"})
	if err := approvalchain.ApplyOutcome(approverCtx, apReq, approvalchain.StatusApproved); err != nil {
		t.Fatalf("apply approved outcome: %v", err)
	}
	payment, _ = mock.Get(ctx, "Payment", pending.PaymentID)
	if payment["status"] != "completed" {
		t.Fatalf("approved supplier refund status = %v, want completed", payment["status"])
	}
	note, _ = mock.Get(ctx, "Invoice", "pcn-1")
	if note["balance_due"] != 0.0 || note["status"] != "paid" {
		t.Fatalf("credit note after approval = %+v", note)
	}
	if got := entriesByAccount(finance.createdEntries); got["bank-1"] != 80 || got["ap"] != -80 {
		t.Fatalf("approved supplier refund lines = %+v", finance.createdEntries)
	}
	after, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: "payable", PartyID: "sup-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Currencies) != 0 {
		t.Fatalf("supplier credit left after approved full refund = %+v", after)
	}
}

func TestRefundCredit_SupplierRefundRejectedAndCreditSpentMeanwhile(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedSupplierCredit(mock)
	seedSupplierPaymentApprovalChain(mock, 50)
	svc, ctx, finance := newRefundTestService(t, mock)

	// Rejected approval cancels the pending refund and leaves the credit untouched.
	rej, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 60, PaymentAccountID: "1010", Date: "2026-03-01", IdempotencyKey: "key-sup-rej",
	})
	if err != nil {
		t.Fatal(err)
	}
	apRej, _ := mock.Get(ctx, approvalchain.RequestEntity, rej.ApprovalID)
	approverCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-mgr", Role: "manager"})
	if err := approvalchain.ApplyOutcome(approverCtx, apRej, approvalchain.StatusRejected); err != nil {
		t.Fatalf("apply rejected outcome: %v", err)
	}
	payment, _ := mock.Get(ctx, "Payment", rej.PaymentID)
	if payment["status"] != "cancelled" || finance.createdJournal != nil {
		t.Fatalf("rejected supplier refund = %+v, journal = %+v", payment, finance.createdJournal)
	}

	// If two pending supplier refunds race for the same credit, approving the second fails cleanly.
	first, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 80, PaymentAccountID: "1010", Date: "2026-03-01", IdempotencyKey: "key-sup-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 80, PaymentAccountID: "1010", Date: "2026-03-01", IdempotencyKey: "key-sup-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	ap1, _ := mock.Get(ctx, approvalchain.RequestEntity, first.ApprovalID)
	ap2, _ := mock.Get(ctx, approvalchain.RequestEntity, second.ApprovalID)
	if err := approvalchain.ApplyOutcome(approverCtx, ap1, approvalchain.StatusApproved); err != nil {
		t.Fatalf("first approval: %v", err)
	}
	if err := approvalchain.ApplyOutcome(approverCtx, ap2, approvalchain.StatusApproved); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("second approval after credit spent = %v, want validation error", err)
	}
}

func TestPendingSupplierRefund_GuardUpdateCancelAndDelete(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedSupplierCredit(mock)
	seedSupplierPaymentApprovalChain(mock, 50)
	svc, ctx, _ := newRefundTestService(t, mock)

	pending, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 70, PaymentAccountID: "1010", Date: "2026-03-01", IdempotencyKey: "key-sup-guard",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Editing posting fields or completing directly while pending approval is refused.
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{"amount": 90.0}); !apperr.IsConflict(err) {
		t.Fatalf("changing pending refund amount: got %v, want conflict", err)
	}
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{
		"raw_payload": map[string]any{"refund_date": "2026-03-02"},
	}); !apperr.IsConflict(err) {
		t.Fatalf("changing pending refund data: got %v, want conflict", err)
	}
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{"status": "completed"}); !apperr.IsConflict(err) {
		t.Fatalf("completing pending refund directly: got %v, want conflict", err)
	}
	// Cancelling closes the pending approval request.
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancelling pending supplier refund: %v", err)
	}
	apReq, _ := mock.Get(ctx, approvalchain.RequestEntity, pending.ApprovalID)
	if apReq["status"] == approvalchain.StatusPending {
		t.Fatalf("cancelling pending refund left approval open: %+v", apReq)
	}
	// Deleting the unposted cancelled refund succeeds.
	if err := svc.Payments().Delete(ctx, pending.PaymentID); err != nil {
		t.Fatalf("deleting cancelled supplier refund: %v", err)
	}
}

func seedCustomerRefundApprovalChain(mock *testutil.MockEntityRepository, minAmount float64) {
	mock.Seed(approvalchain.Entity, map[string]any{
		"id": "chain-cr-1", "tenant_id": "t1", "company_id": "c1",
		"name": "Customer refund sign-off", "record_type": approvalchain.RecordCustomerRefund,
		"min_amount": minAmount, "is_active": true,
		"stages": []map[string]any{{
			"name": "Manager", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 1,
		}},
	})
}

func TestRefundCredit_CustomerRefundRoutesThroughItsApprovalChain(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	seedSupplierCredit(mock)
	seedCustomerRefundApprovalChain(mock, 50)
	svc, ctx, finance := newRefundTestService(t, mock)

	small, err := svc.RefundCredit(ctx, refundRequest(20, "key-cust-small"))
	if err != nil {
		t.Fatal(err)
	}
	if small.Status != "completed" || small.ApprovalID != "" || small.JournalID == "" {
		t.Fatalf("below-threshold customer refund = %+v, want completed immediately", small)
	}
	finance.createdJournal = nil
	finance.createdEntries = nil

	// A supplier's refund never goes to the customer_refund chain.
	sup, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "payable", PartyID: "sup-1", Amount: 80, PaymentAccountID: "1010", Date: "2026-03-01", IdempotencyKey: "key-sup-direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sup.Status != "completed" || sup.ApprovalID != "" {
		t.Fatalf("supplier refund = %+v, want completed immediately", sup)
	}
	finance.createdJournal = nil
	finance.createdEntries = nil

	before, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	if err != nil || len(before.Currencies) != 1 {
		t.Fatalf("refundable before = %+v, err=%v", before, err)
	}
	req := refundRequest(60, "key-cust-ap")
	pending, err := svc.RefundCredit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Status != "pending" || pending.ApprovalID == "" || pending.JournalID != "" ||
		len(pending.Credits) != 0 || pending.Remaining != before.Currencies[0].Available {
		t.Fatalf("routed customer refund = %+v, want pending approval with nothing consumed", pending)
	}
	if finance.createdJournal != nil {
		t.Fatalf("pending customer refund must not post a journal: %+v", finance.createdJournal)
	}
	waiting, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	if err != nil || len(waiting.Currencies) != 1 || waiting.Currencies[0].AwaitingApproval != 60 ||
		waiting.Currencies[0].Available != before.Currencies[0].Available {
		t.Fatalf("refundable while the refund waits = %+v, err=%v", waiting, err)
	}
	payment, _ := mock.Get(ctx, "Payment", pending.PaymentID)
	if payment["status"] != "pending" || payment["payment_type"] != types.PaymentTypeCustomerRefund {
		t.Fatalf("pending refund payment = %+v", payment)
	}
	apReq, err := mock.Get(ctx, approvalchain.RequestEntity, pending.ApprovalID)
	if err != nil || apReq == nil || apReq["entity_type"] != approvalchain.RecordCustomerRefund || apReq["entity_id"] != pending.PaymentID {
		t.Fatalf("approval request = %+v, err=%v", apReq, err)
	}
	retry, err := svc.RefundCredit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !retry.AlreadyRecorded || retry.PaymentID != pending.PaymentID || retry.Status != "pending" || retry.ApprovalID != pending.ApprovalID {
		t.Fatalf("retry of pending customer refund = %+v", retry)
	}

	// Approving consumes the credit and posts Dr AR / Cr bank.
	approverCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-mgr", Role: "manager"})
	if err := approvalchain.ApplyOutcome(approverCtx, apReq, approvalchain.StatusApproved); err != nil {
		t.Fatalf("apply approved outcome: %v", err)
	}
	payment, _ = mock.Get(ctx, "Payment", pending.PaymentID)
	if payment["status"] != "completed" {
		t.Fatalf("approved customer refund status = %v, want completed", payment["status"])
	}
	if got := entriesByAccount(finance.createdEntries); got["ar"] != 60 || got["bank-1"] != -60 {
		t.Fatalf("approved customer refund lines = %+v", finance.createdEntries)
	}
	after, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	if err != nil || len(after.Currencies) != 1 || after.Currencies[0].Available != before.Currencies[0].Available-60 ||
		after.Currencies[0].AwaitingApproval != 0 {
		t.Fatalf("refundable after approval = %+v, err=%v", after, err)
	}
	finance.createdJournal = nil

	// Rejecting cancels the refund and leaves the credit.
	rej, err := svc.RefundCredit(ctx, refundRequest(55, "key-cust-rej"))
	if err != nil {
		t.Fatal(err)
	}
	apRej, _ := mock.Get(ctx, approvalchain.RequestEntity, rej.ApprovalID)
	if err := approvalchain.ApplyOutcome(approverCtx, apRej, approvalchain.StatusRejected); err != nil {
		t.Fatalf("apply rejected outcome: %v", err)
	}
	payment, _ = mock.Get(ctx, "Payment", rej.PaymentID)
	if payment["status"] != "cancelled" || finance.createdJournal != nil {
		t.Fatalf("rejected customer refund = %+v, journal = %+v", payment, finance.createdJournal)
	}
}

func TestPendingCustomerRefund_GuardUpdateCancelAndDelete(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	seedCustomerRefundApprovalChain(mock, 50)
	svc, ctx, _ := newRefundTestService(t, mock)

	pending, err := svc.RefundCredit(ctx, refundRequest(70, "key-cust-guard"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{"amount": 90.0}); !apperr.IsConflict(err) {
		t.Fatalf("changing pending refund amount: got %v, want conflict", err)
	}
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{"status": "completed"}); !apperr.IsConflict(err) {
		t.Fatalf("completing pending refund directly: got %v, want conflict", err)
	}
	if _, err := svc.Payments().Update(ctx, pending.PaymentID, map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancelling pending customer refund: %v", err)
	}
	apReq, _ := mock.Get(ctx, approvalchain.RequestEntity, pending.ApprovalID)
	if apReq["status"] == approvalchain.StatusPending {
		t.Fatalf("cancelling pending refund left approval open: %+v", apReq)
	}
	if err := svc.Payments().Delete(ctx, pending.PaymentID); err != nil {
		t.Fatalf("deleting cancelled customer refund: %v", err)
	}

	// Deleting a refund still waiting takes its request with it.
	waiting, err := svc.RefundCredit(ctx, refundRequest(65, "key-cust-delete"))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Payments().Delete(ctx, waiting.PaymentID); err != nil {
		t.Fatalf("deleting pending customer refund: %v", err)
	}
	apReq, _ = mock.Get(ctx, approvalchain.RequestEntity, waiting.ApprovalID)
	if apReq["status"] == approvalchain.StatusPending {
		t.Fatalf("deleting pending refund left approval open: %+v", apReq)
	}
}

func TestRefundCredit_MethodFollowsTheAccount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	// The standard charts file the bank account under the cash subtype.
	mock.Seed("Account", map[string]any{"id": "bank-std", "tenant_id": "t1", "company_id": "c1", "account_code": "1011",
		"account_name": "Bank Account", "account_type": "asset", "account_subtype": "cash", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "petty", "tenant_id": "t1", "company_id": "c1", "account_code": "1020",
		"account_name": "Petty Cash", "account_type": "asset", "account_subtype": "cash", "is_active": true})
	finance.accountsByType["bank"] = "bank-std"

	for account, want := range map[string]string{"bank-std": "bank_transfer", "petty": "cash", "bank-1": "bank_transfer"} {
		req := refundRequest(10, "key-method-"+account)
		req.PaymentAccountID = account
		out, err := svc.RefundCredit(ctx, req)
		if err != nil {
			t.Fatalf("refund from %s: %v", account, err)
		}
		payment, _ := mock.Get(ctx, "Payment", out.PaymentID)
		if payment["payment_method"] != want {
			t.Fatalf("refund from %s recorded as %v, want %s", account, payment["payment_method"], want)
		}
	}
}

// A foreign-currency refund is matched on its amount in the company's base
// currency at the refund day's rate: USD 100 at 55 is EGP 5,500, which a
// customer refund chain starting at 5,000 covers. Its request carries 5,500.
func TestRefundCredit_ChainMatchesTheBaseCurrencyAmount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Mona Adel"})
	mock.Seed("Invoice", map[string]any{
		"id": "cn-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-USD", "invoice_type": "credit_note",
		"status": "sent", "customer_id": "cust-1", "invoice_date": "2026-08-05", "currency": "USD", "exchange_rate": 48.0,
		"total": 100.0, "balance_due": 100.0, "amount_paid": 0.0,
	})
	seedCustomerRefundApprovalChain(mock, 5000)
	svc, ctx, finance := newRefundTestService(t, mock)

	out, err := svc.RefundCredit(ctx, types.RefundCreditRequest{
		Side: "receivable", PartyID: "cust-1", Amount: 100, Currency: "USD", PaymentAccountID: "bank-1", Date: "2026-09-15", IdempotencyKey: "key-usd",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "pending" || out.ApprovalID == "" || finance.createdJournal != nil {
		t.Fatalf("USD 100 refund (EGP 5,500) = %+v, want held for the 5,000 chain", out)
	}
	request, err := mock.Get(ctx, approvalchain.RequestEntity, out.ApprovalID)
	if err != nil || request == nil || requestPayload(t, request)["amount"] != 5500.0 {
		t.Fatalf("refund request = %+v, %v; want EGP 5,500", request, err)
	}
}

// A refund dated in a closed period is refused when it is recorded, with the
// message it gets without a chain, instead of being held for an approval that
// could never post it.
func TestRefundCredit_InAClosedPeriodIsRefusedNotHeld(t *testing.T) {
	refund := func(chain bool) (*testutil.MockEntityRepository, error) {
		mock := testutil.NewMockEntityRepository()
		seedCustomerCredit(mock)
		mock.Seed("FiscalPeriod", map[string]any{"id": "mar", "tenant_id": "t1", "company_id": "c1", "name": "Mar",
			"start_date": "2026-03-01", "end_date": "2026-03-31", "status": "closed"})
		if chain {
			seedCustomerRefundApprovalChain(mock, 0)
		}
		svc, ctx, _ := newRefundTestService(t, mock)
		_, err := svc.RefundCredit(ctx, refundRequest(50, "key-closed"))
		return mock, err
	}
	_, withoutChain := refund(false)
	mock, withChain := refund(true)
	var want, got *apperr.AppError
	if !errors.As(withoutChain, &want) || !errors.As(withChain, &got) || got.Message != want.Message ||
		!strings.Contains(got.Message, "only a finance administrator can post into it") {
		t.Fatalf("refund dated in a closed period with a chain: err = %v; want the message without one: %v", withChain, withoutChain)
	}
	if rows, _, _ := mock.List(context.Background(), "Payment", map[string]any{"payment_type": types.PaymentTypeCustomerRefund}, 10, 0); len(rows) != 0 {
		t.Fatalf("a refund was recorded: %+v", rows)
	}
	if rows, _, _ := mock.List(context.Background(), approvalchain.RequestEntity, nil, 10, 0); len(rows) != 0 {
		t.Fatalf("a request was opened: %+v", rows)
	}
}
