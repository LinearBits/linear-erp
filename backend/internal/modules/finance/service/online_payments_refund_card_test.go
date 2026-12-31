package service

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCardRefund_PendingWaitKeepsBalanceMatchedToLedgerUntilFinished(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{
		"id": "card-clr", "tenant_id": "t1", "company_id": "c1",
		"account_code": "1050", "account_name": "Card clearing", "account_type": "asset", "is_active": true,
	})
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	_, err := mock.Update(ctx, "Customer", "cust-1", map[string]any{"account_balance": -150.0})
	require.NoError(t, err)
	finance.accountsByType["card_clearing"] = "card-clr"
	finance.journalsByKey[documentJournalKey("payment", "pay-1")] = &types.Journal{BaseModel: types.BaseModel{ID: "j-pay-1"}, Status: "posted"}
	finance.allocations = []types.InvoiceAllocation{
		{ID: "a-1", InvoiceID: "inv-1", SourceType: types.AllocationPayment, SourceID: "pay-1", Amount: 30},
	}

	refund, err := svc.startCardRefund(ctx, startCardRefundInput{
		tenantID: "t1", companyID: "c1", base: "USD", paymentID: "card-ref-1",
		customerID: "cust-1", customerName: "Mona Adel",
		invoice: map[string]any{
			"id": "inv-1", "tenant_id": "t1", "company_id": "c1",
			"invoice_number": "INV-1", "customer_id": "cust-1", "currency": "USD",
		},
		attempts: []onlinepay.Attempt{{
			PaymentID: "pay-1", Status: onlinepay.StatusPaid, Currency: "USD", Amount: decimal.NewFromInt(150),
		}},
		req: refundInvoiceCardRequest{
			InvoiceID: "inv-1", Amount: 120, Reason: "Damaged goods", IdempotencyKey: "k-pending-1",
		},
	})
	require.NoError(t, err)

	// While waiting for Finish refund:
	// 1. No allocations committed yet, credit note balance_due unchanged, customer balance still -150 (matches ledger!).
	require.Empty(t, finance.refunds)
	cn, err := mock.Get(ctx, "Invoice", "cn-1")
	require.NoError(t, err)
	require.InDelta(t, 100.0, conv.ToFloat64(cn["balance_due"]), 1e-9)
	cust, err := mock.Get(ctx, "Customer", "cust-1")
	require.NoError(t, err)
	require.InDelta(t, -150.0, conv.ToFloat64(cust["account_balance"]), 1e-9)

	// 2. Remaining refundable credit shows only 30 (150 - 120 held), and voiding the credit note or allocating the held receipt fails.
	partyCredits, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	require.NoError(t, err)
	require.Len(t, partyCredits.Currencies, 1)
	require.InDelta(t, 30.0, partyCredits.Currencies[0].Available, 1e-9)

	err = svc.refusePaidBackCredit(ctx, "t1", "c1", types.AllocationCreditNote, "cn-1", "credit note")
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "held by card refund"))

	// AllocatePayment on pay-1 (80 total, 30 allocated, 20 held by card refund) may only apply at most 30, not 50.
	mock.Seed("Invoice", map[string]any{
		"id": "inv-2", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-2", "invoice_type": "sales",
		"status": "sent", "customer_id": "cust-1", "invoice_date": "2026-02-05", "currency": "USD", "exchange_rate": 1.0,
		"total": 40.0, "balance_due": 40.0, "amount_paid": 0.0,
	})
	_, err = svc.AllocatePayment(ctx, types.AllocatePaymentRequest{
		PaymentID: "pay-1", InvoiceID: "inv-2", Amount: 40, Date: "2026-02-10",
	})
	require.ErrorContains(t, err, "exceeds the payment's unapplied")

	// 3. Complete (Finish refund) consumes held credits, posts the journal, and updates customer balance together.
	refund.providerRefundID = "re_test_123"
	require.NoError(t, svc.completeCardRefund(ctx, refund))

	require.Len(t, finance.refunds, 2) // 50 from pay-1 (inv-1's receipt) + 70 from cn-1
	cnAfter, err := mock.Get(ctx, "Invoice", "cn-1")
	require.NoError(t, err)
	require.InDelta(t, 30.0, conv.ToFloat64(cnAfter["balance_due"]), 1e-9)
	require.InDelta(t, 70.0, conv.ToFloat64(cnAfter["amount_paid"]), 1e-9)
	partyAfter, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	require.NoError(t, err)
	require.Len(t, partyAfter.Currencies, 1)
	require.InDelta(t, 30.0, partyAfter.Currencies[0].Available, 1e-9)
	require.Equal(t, 120.0, finance.journals[len(finance.journals)-1].TotalDebit)
}

func TestCardRefund_ReleaseOpensHeldCreditAgain(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{
		"id": "card-clr", "tenant_id": "t1", "company_id": "c1",
		"account_code": "1050", "account_name": "Card clearing", "account_type": "asset", "is_active": true,
	})
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	finance.accountsByType["card_clearing"] = "card-clr"
	finance.journalsByKey[documentJournalKey("payment", "pay-1")] = &types.Journal{BaseModel: types.BaseModel{ID: "j-pay-1"}, Status: "posted"}
	finance.allocations = []types.InvoiceAllocation{
		{ID: "a-1", InvoiceID: "inv-1", SourceType: types.AllocationPayment, SourceID: "pay-1", Amount: 30},
	}

	refund, err := svc.startCardRefund(tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"}), startCardRefundInput{
		tenantID: "t1", companyID: "c1", base: "USD", paymentID: "card-ref-2",
		customerID: "cust-1", customerName: "Mona Adel",
		invoice: map[string]any{
			"id": "inv-1", "tenant_id": "t1", "company_id": "c1",
			"invoice_number": "INV-1", "customer_id": "cust-1", "currency": "USD",
		},
		attempts: []onlinepay.Attempt{{
			PaymentID: "pay-1", Status: onlinepay.StatusPaid, Currency: "USD", Amount: decimal.NewFromInt(80),
		}},
		req: refundInvoiceCardRequest{
			InvoiceID: "inv-1", Amount: 80, Reason: "Declined", IdempotencyKey: "k-rel-1",
		},
	})
	require.NoError(t, err)

	partyCredits, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	require.NoError(t, err)
	require.InDelta(t, 70.0, partyCredits.Currencies[0].Available, 1e-9)

	require.NoError(t, svc.releaseCardRefund(ctx, refund.paymentID, "insufficient balance"))
	partyCreditsAfter, err := svc.GetRefundableCredit(ctx, types.GetRefundableCreditRequest{Side: types.SideReceivable, PartyID: "cust-1"})
	require.NoError(t, err)
	require.InDelta(t, 150.0, partyCreditsAfter.Currencies[0].Available, 1e-9)
	require.Empty(t, finance.refunds)
}

func TestCardRefund_ReservedCreditsBlockAutoAllocAndCreditNoteApplication(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{
		"id": "card-clr", "tenant_id": "t1", "company_id": "c1",
		"account_code": "1050", "account_name": "Card clearing", "account_type": "asset", "is_active": true,
	})
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	finance.accountsByType["card_clearing"] = "card-clr"
	finance.journalsByKey[documentJournalKey("payment", "pay-1")] = &types.Journal{BaseModel: types.BaseModel{ID: "j-pay-1"}, Status: "posted"}
	finance.allocations = []types.InvoiceAllocation{
		{ID: "a-1", InvoiceID: "inv-1", SourceType: types.AllocationPayment, SourceID: "pay-1", Amount: 30},
	}

	// Start a pending card refund reserving 50 from pay-1 (80 total, 30 applied) and 70 from cn-1 (100 total).
	_, err := svc.startCardRefund(ctx, startCardRefundInput{
		tenantID: "t1", companyID: "c1", base: "USD", paymentID: "card-ref-auto",
		customerID: "cust-1", customerName: "Mona Adel",
		invoice: map[string]any{
			"id": "inv-1", "tenant_id": "t1", "company_id": "c1",
			"invoice_number": "INV-1", "customer_id": "cust-1", "currency": "USD",
		},
		attempts: []onlinepay.Attempt{{
			PaymentID: "pay-1", Status: onlinepay.StatusPaid, Currency: "USD", Amount: decimal.NewFromInt(150),
		}},
		req: refundInvoiceCardRequest{
			InvoiceID: "inv-1", Amount: 120, Reason: "Hold", IdempotencyKey: "k-auto-1",
		},
	})
	require.NoError(t, err)

	mock.Seed("Invoice", map[string]any{
		"id": "inv-new", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-NEW", "invoice_type": "sales",
		"status": "sent", "customer_id": "cust-1", "invoice_date": "2026-02-05", "currency": "USD", "exchange_rate": 1.0,
		"total": 100.0, "balance_due": 100.0, "amount_paid": 0.0,
	})
	finance.journalsByKey[documentJournalKey("invoice", "inv-new")] = &types.Journal{BaseModel: types.BaseModel{ID: "j-inv-new"}, Status: "posted"}

	// 1. Base-currency AllocatePaymentToOpenInvoices leaves reserved 50 untouched.
	settled, unapplied, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1")
	require.NoError(t, err)
	require.Empty(t, settled)
	require.InDelta(t, 0.0, unapplied, 1e-9)

	// 2. Direct allocate() refuses AllocationPayment exceeding open minus reserved.
	invNew, err := svc.lockInvoiceRow(ctx, "t1", "c1", "inv-new")
	require.NoError(t, err)
	_, err = svc.allocate(ctx, "t1", "c1", invNew, types.AllocationPayment, "pay-1", 10, parseJournalDate("2026-02-10"), "")
	require.ErrorContains(t, err, "exceeds the payment's unapplied")

	// 3. applyCreditNoteToOpenInvoices subtracts reserved 70 from cn-1's 100, applying only 30.
	note, err := svc.lockInvoiceRow(ctx, "t1", "c1", "cn-1")
	require.NoError(t, err)
	require.NoError(t, svc.applyCreditNoteToOpenInvoices(ctx, "t1", "c1", "customer_id", "cust-1", "sales", note, "USD"))
	invAfter, err := mock.Get(ctx, "Invoice", "inv-new")
	require.NoError(t, err)
	require.InDelta(t, 30.0, conv.ToFloat64(invAfter["amount_paid"]), 1e-9)
	require.InDelta(t, 70.0, conv.ToFloat64(invAfter["balance_due"]), 1e-9)

	// Calling applyCreditNoteToOpenInvoices again skips cn-1 since left == 30 - 30 == 0 after reserving 70.
	note, err = svc.lockInvoiceRow(ctx, "t1", "c1", "cn-1")
	require.NoError(t, err)
	require.NoError(t, svc.applyCreditNoteToOpenInvoices(ctx, "t1", "c1", "customer_id", "cust-1", "sales", note, "USD"))
	invAfter2, err := mock.Get(ctx, "Invoice", "inv-new")
	require.NoError(t, err)
	require.InDelta(t, 30.0, conv.ToFloat64(invAfter2["amount_paid"]), 1e-9)
}

func TestCardRefund_AllocatePaymentFXSubtractsReservedCredits(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Mona"})
	mock.Seed("Payment", map[string]any{
		"id": "pay-eur", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt",
		"payment_number": "PAY-EUR", "customer_id": "cust-1", "currency": "EUR", "exchange_rate": 1.1,
		"amount": 100.0, "status": "completed", "paid_at": "2026-02-01",
	})
	mock.Seed("Payment", map[string]any{
		"id": "card-ref-eur", "tenant_id": "t1", "company_id": "c1", "payment_type": types.PaymentTypeCustomerRefund,
		"payment_number": "REF-EUR", "customer_id": "cust-1", "currency": "EUR", "exchange_rate": 1.1,
		"amount": 60.0, "status": "pending",
		"raw_payload": map[string]any{
			"source":           cardRefundSource,
			"reserved_credits": []any{map[string]any{"kind": types.AllocationPayment, "id": "pay-eur", "amount": 60.0}},
		},
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-eur", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-EUR", "invoice_type": "sales",
		"status": "sent", "customer_id": "cust-1", "invoice_date": "2026-02-02", "currency": "EUR", "exchange_rate": 1.1,
		"total": 100.0, "balance_due": 100.0, "amount_paid": 0.0,
	})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{journalsByKey: journaledInvoices("inv-eur")})
	settled, unapplied, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-eur")
	require.NoError(t, err)
	require.Len(t, settled, 1)
	require.InDelta(t, 40.0, settled[0].Amount, 1e-9)
	require.InDelta(t, 0.0, unapplied, 1e-9)
}

func TestCardRefund_LockReservedCardSourcesFailsWhenShort(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	svc, ctx, finance := newRefundTestService(t, mock)
	finance.journalsByKey[documentJournalKey("payment", "pay-1")] = &types.Journal{BaseModel: types.BaseModel{ID: "j-pay-1"}, Status: "posted"}

	// Credit note open is 100, reserved asks for 120 -> explicit conflict error.
	_, err := svc.lockReservedCardSources(ctx, "t1", "c1", "USD", "ref-1", []reservedCardCredit{
		{Kind: types.AllocationCreditNote, ID: "cn-1", Amount: 120},
	})
	require.ErrorContains(t, err, "manual review")

	// Payment open is 80, reserved asks for 90 -> explicit conflict error.
	_, err = svc.lockReservedCardSources(ctx, "t1", "c1", "USD", "ref-1", []reservedCardCredit{
		{Kind: types.AllocationPayment, ID: "pay-1", Amount: 90},
	})
	require.ErrorContains(t, err, "manual review")
}
