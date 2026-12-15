package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Charging a sale to a customer's account records a `charge`
// CustomerTransaction stamped with the customer's balance, which finance
// recomputes from their open invoices (the sale's invoice carries the amount
// on account) under the credit limit.
func TestProcessSaleAccountCredit(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	setup := func(limit float64) (*DefaultService, *testutil.MockEntityRepository, *fakeReceivables) {
		mockRepo := testutil.NewMockEntityRepository()
		mockRepo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "credit_limit": limit})
		// An earlier invoice still owes 20; the sale's invoice owes 30.
		mockRepo.Seed("Invoice", map[string]any{"id": "inv-old", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
			"invoice_type": "sales", "status": "sent", "balance_due": 20.0})
		mockRepo.Seed("Invoice", map[string]any{"id": "inv-sale", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
			"invoice_type": "sales", "status": "sent", "balance_due": 30.0, "sale_id": "sale-1"})
		receivables := newFakeReceivables(crud.NewCRUDPort(mockRepo))
		return &DefaultService{receivables: receivables}, mockRepo, receivables
	}
	charge := saleParams{
		TenantID: "t1", CompanyID: "c1", CustomerID: "cust-1", SaleID: "sale-1", InvoiceNumber: "INV-1",
		CashierID: "u1", PaymentMethod: "account_credit", AmountToAcct: decimal.NewFromInt(30), Now: time.Now(),
	}

	t.Run("records the charge with the balance after, under the credit limit", func(t *testing.T) {
		svc, mockRepo, receivables := setup(100)
		if err := svc.createCustomerCharge(ctx, crud.NewCRUDPort(mockRepo), charge); err != nil {
			t.Fatalf("createCustomerCharge: %v", err)
		}
		if len(receivables.refreshes) != 1 || !receivables.refreshes[0] {
			t.Fatalf("refreshes = %v, want one enforcing the credit limit", receivables.refreshes)
		}
		rows, err := mockRepo.ListData(ctx, "CustomerTransaction", map[string]any{"tenant_id": "t1", "company_id": "c1"}, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0]["transaction_type"] != "charge" || rows[0]["amount"] != 30.0 || rows[0]["balance_after"] != 50.0 {
			t.Fatalf("charge rows = %v, want one charge of 30 with balance 50", rows)
		}
		if customer, _ := mockRepo.Get(ctx, "Customer", "cust-1"); customer["account_balance"] != 50.0 {
			t.Fatalf("account_balance = %v, want 50", customer["account_balance"])
		}
	})

	t.Run("over the credit limit the sale is refused", func(t *testing.T) {
		svc, mockRepo, _ := setup(40)
		if err := svc.createCustomerCharge(ctx, crud.NewCRUDPort(mockRepo), charge); !apperr.IsBadRequest(err) {
			t.Fatalf("err = %v, want the credit limit to refuse", err)
		}
	})

	t.Run("no customer or zero amount is a no-op", func(t *testing.T) {
		svc, mockRepo, receivables := setup(100)
		p := charge
		p.CustomerID = ""
		if err := svc.createCustomerCharge(ctx, crud.NewCRUDPort(mockRepo), p); err != nil {
			t.Fatal(err)
		}
		p = charge
		p.AmountToAcct = decimal.Zero
		if err := svc.createCustomerCharge(ctx, crud.NewCRUDPort(mockRepo), p); err != nil {
			t.Fatal(err)
		}
		if rows, _ := mockRepo.ListData(ctx, "CustomerTransaction", nil, 10, 0); len(rows) != 0 || len(receivables.refreshes) != 0 {
			t.Fatalf("expected no-op, got %d transactions, %d refreshes", len(rows), len(receivables.refreshes))
		}
	})
}

type recordingStoreCreditPort struct {
	plugincaps.CustomerCreditPort
	redeemed plugincaps.StoreCreditRequest
}

func (p *recordingStoreCreditPort) RedeemStoreCredit(_ context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	p.redeemed = req
	return &plugincaps.StoreCreditResult{}, nil
}

func TestSaleStoreCreditReferenceDoesNotCollideWithAccountCharge(t *testing.T) {
	port := &recordingStoreCreditPort{}
	svc := &DefaultService{customerCredit: port}
	params := saleParams{TenantID: "t1", CompanyID: "c1", CustomerID: "customer-1", SaleID: "sale-1"}
	if err := svc.applyStoreCreditRedemptions(context.Background(), nil, params, []float64{20}); err != nil {
		t.Fatal(err)
	}
	if port.redeemed.ReferenceType != "store_credit_sale" || port.redeemed.ReferenceID != "sale-1" {
		t.Fatalf("store credit reference = %q/%q", port.redeemed.ReferenceType, port.redeemed.ReferenceID)
	}
}

func TestReturnAccountCreditReferenceDoesNotCollideWithStoreCredit(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1", "account_balance": 30.0})
	repo.Seed("Invoice", map[string]any{
		"id": "credit-note-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"sale_id": "sale-1", "invoice_type": "credit_note", "status": "sent", "balance_due": 5.0,
	})
	repo.Seed("Invoice", map[string]any{
		"id": "invoice-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"sale_id": "sale-1", "invoice_type": "sales", "status": "sent", "balance_due": 30.0,
	})
	repo.Seed("CustomerTransaction", map[string]any{
		"id": "store-credit-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"transaction_type": "return", "reference_type": "return", "reference_id": "return-1", "amount": 5.0,
	})
	port := crud.NewCRUDPort(repo)
	receivables := newFakeReceivables(port)
	svc := &DefaultService{receivables: receivables}
	payout := returnPayout{
		tenantID: "t1", companyID: "c1", returnID: "return-1", returnNumber: "R-1", now: time.Now(),
		sale: map[string]any{"id": "sale-1", "customer_id": "customer-1"},
	}
	if err := svc.creditReturnToAccount(ctx, port, payout, "customer-1", 10); err != nil {
		t.Fatal(err)
	}
	if receivables.returnInvoiceID != "invoice-1" {
		t.Fatalf("return invoice = %q, want sale invoice", receivables.returnInvoiceID)
	}
	rows, err := repo.ListData(ctx, "CustomerTransaction", map[string]any{"reference_id": "return-1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("customer transaction rows = %v", rows)
	}
	for _, row := range rows {
		if row["transaction_type"] == "return_credit" && (row["reference_type"] != "account_return" || row["amount"] != -10.0) {
			t.Fatalf("account return row = %v", row)
		}
	}
}

func TestOriginalPaymentRefundCombinesAccountAliases(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	for _, payment := range []struct {
		id, method string
	}{
		{"payment-1", "credit"},
		{"payment-2", "account_credit"},
	} {
		repo.Seed("Payment", map[string]any{
			"id": payment.id, "tenant_id": "t1", "company_id": "c1", "reference_type": "sale",
			"reference_id": "sale-1", "payment_type": "sale_payment", "status": "completed",
			"payment_method": payment.method, "amount": 5.0,
		})
	}
	var svc DefaultService
	_, refunds, err := svc.allocateReturnRefund(ctx, crud.NewCRUDPort(repo), "t1", "c1",
		map[string]any{"id": "sale-1", "customer_id": "customer-1", "currency": "USD"}, ProcessReturnRequest{RefundMethod: refundOriginalPayment}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(refunds) != 1 || refunds[0].Method != "account_credit" || refunds[0].Amount != 10 {
		t.Fatalf("account refunds = %+v, want one 10-unit credit", refunds)
	}
}

func TestRefundTenderCannotExceedCapturedCardByRoundingSlack(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Payment", map[string]any{
		"id": "payment-1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale",
		"reference_id": "sale-1", "payment_type": "sale_payment", "status": "completed",
		"payment_method": "card", "amount": 10.0,
	})
	var svc DefaultService
	sale := map[string]any{"id": "sale-1", "currency": "USD"}
	for _, method := range []string{"card", refundOriginalPayment} {
		if _, tenders, err := svc.allocateReturnRefund(ctx, crud.NewCRUDPort(repo), "t1", "c1", sale, ProcessReturnRequest{RefundMethod: method}, 10.01); !apperr.IsClientStatus(err) {
			t.Fatalf("%s refund exceeded captured card: tenders=%+v, err=%v", method, tenders, err)
		}
	}
}
