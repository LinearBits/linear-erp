package service

import (
	"context"
	"math"
	"sort"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fakeReceivables stands in for finance's receivables subledger over the test
// CRUD mock: payments and returns settle the customer's open invoices oldest
// first, and the balance is the open invoices less unapplied settlements.
type fakeReceivables struct {
	crud            plugincaps.CRUDPort
	applied         map[string]float64 // payment id → applied
	refreshes       []bool             // enforceCreditLimit per refresh
	returnInvoiceID string
	statement       *plugincaps.FinanceCustomerStatement
}

func newFakeReceivables(port plugincaps.CRUDPort) *fakeReceivables {
	return &fakeReceivables{crud: port, applied: map[string]float64{}}
}

func (f *fakeReceivables) openInvoices(ctx context.Context, customerID string) ([]map[string]any, error) {
	scope := tenant.FromContext(ctx)
	rows, _, err := f.crud.List(ctx, "Invoice", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "customer_id": customerID, "__skip_total": true,
	}, 1000, 0)
	if err != nil {
		return nil, err
	}
	var open []map[string]any
	for _, r := range rows {
		switch crud.Stringify(r["status"]) {
		case "draft", "voided", "cancelled":
			continue
		}
		if t := crud.Stringify(r["invoice_type"]); t != "" && t != "sales" {
			continue
		}
		if conv.ToFloat64(r["balance_due"]) > 0 {
			open = append(open, r)
		}
	}
	sort.SliceStable(open, func(i, j int) bool {
		a, b := crud.Stringify(open[i]["due_date"])+crud.Stringify(open[i]["created_at"]), crud.Stringify(open[j]["due_date"])+crud.Stringify(open[j]["created_at"])
		if a != b {
			return a < b
		}
		return crud.Stringify(open[i]["id"]) < crud.Stringify(open[j]["id"])
	})
	return open, nil
}

func (f *fakeReceivables) settle(ctx context.Context, inv map[string]any, amount float64) (float64, error) {
	due := conv.ToFloat64(inv["balance_due"])
	apply := math.Min(amount, due)
	status := "partially_paid"
	if due-apply <= 0.00005 {
		status = "paid"
	}
	_, err := f.crud.Update(ctx, "Invoice", crud.Stringify(inv["id"]), map[string]any{
		"amount_paid": conv.ToFloat64(inv["amount_paid"]) + apply, "balance_due": due - apply,
		"status": status, "payment_status": status,
	})
	return apply, err
}

func (f *fakeReceivables) AllocatePaymentToOpenInvoices(ctx context.Context, paymentID string) ([]plugincaps.FinanceInvoiceAllocation, float64, error) {
	payment, err := f.crud.Get(ctx, "Payment", paymentID)
	if err != nil || payment == nil {
		return nil, 0, apperr.NotFound("Payment", paymentID)
	}
	open, err := f.openInvoices(ctx, crud.Stringify(payment["customer_id"]))
	if err != nil {
		return nil, 0, err
	}
	left := conv.ToFloat64(payment["amount"]) - f.applied[paymentID]
	var out []plugincaps.FinanceInvoiceAllocation
	for _, inv := range open {
		if left <= 0 {
			break
		}
		apply, err := f.settle(ctx, inv, left)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, plugincaps.FinanceInvoiceAllocation{InvoiceID: crud.Stringify(inv["id"]), Amount: apply,
			BalanceDue: conv.ToFloat64(inv["balance_due"]) - apply, SaleID: crud.Stringify(inv["sale_id"])})
		f.applied[paymentID] += apply
		left -= apply
	}
	return out, left, nil
}

func (f *fakeReceivables) CustomerStatement(context.Context, string, string, string) (*plugincaps.FinanceCustomerStatement, error) {
	return f.statement, nil
}

func (f *fakeReceivables) CreditReturnToAccount(ctx context.Context, customerID, invoiceID, _, _ string, amount float64) (float64, error) {
	f.returnInvoiceID = invoiceID
	open, err := f.openInvoices(ctx, customerID)
	if err != nil {
		return 0, err
	}
	sort.SliceStable(open, func(i, j int) bool {
		return crud.Stringify(open[i]["id"]) == invoiceID && crud.Stringify(open[j]["id"]) != invoiceID
	})
	left := amount
	for _, inv := range open {
		if left <= 0 {
			break
		}
		apply, err := f.settle(ctx, inv, left)
		if err != nil {
			return 0, err
		}
		left -= apply
	}
	if left > 0.00005 {
		return 0, apperr.Validation("the customer owes less than the amount to credit to their account")
	}
	return f.RefreshCustomerBalance(ctx, customerID, false)
}

func (f *fakeReceivables) RefreshCustomerBalance(ctx context.Context, customerID string, enforceCreditLimit bool) (float64, error) {
	f.refreshes = append(f.refreshes, enforceCreditLimit)
	open, err := f.openInvoices(ctx, customerID)
	if err != nil {
		return 0, err
	}
	var balance float64
	for _, inv := range open {
		balance += conv.ToFloat64(inv["balance_due"])
	}
	scope := tenant.FromContext(ctx)
	payments, _, err := f.crud.List(ctx, "Payment", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "customer_id": customerID,
		"payment_type": "customer_settlement", "__skip_total": true,
	}, 1000, 0)
	if err != nil {
		return 0, err
	}
	for _, p := range payments {
		balance -= conv.ToFloat64(p["amount"]) - f.applied[crud.Stringify(p["id"])]
	}
	if customer, err := f.crud.Get(ctx, "Customer", customerID); err == nil && customer != nil {
		if limit := conv.ToFloat64(customer["credit_limit"]); enforceCreditLimit && limit > 0 && balance > limit+0.005 {
			return 0, apperr.Validation("the customer's balance would exceed their credit limit")
		}
		if _, err := f.crud.Update(ctx, "Customer", customerID, map[string]any{"account_balance": balance}); err != nil {
			return 0, err
		}
	}
	return balance, nil
}

var _ plugincaps.FinanceReceivablesPort = (*fakeReceivables)(nil)
