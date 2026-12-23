package finance

import (
	"context"

	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type receivablesPort struct {
	svc financeservice.Service
}

// NewFinanceReceivablesPort adapts the finance subledger to
// plugincaps.FinanceReceivablesPort.
func NewFinanceReceivablesPort(svc financeservice.Service) plugincaps.FinanceReceivablesPort {
	return &receivablesPort{svc: svc}
}

func (p *receivablesPort) AllocatePaymentToOpenInvoices(ctx context.Context, paymentID string) ([]plugincaps.FinanceInvoiceAllocation, float64, error) {
	allocs, unapplied, err := p.svc.AllocatePaymentToOpenInvoices(ctx, paymentID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]plugincaps.FinanceInvoiceAllocation, 0, len(allocs))
	for _, a := range allocs {
		out = append(out, plugincaps.FinanceInvoiceAllocation(a))
	}
	return out, unapplied, nil
}

func (p *receivablesPort) CreditReturnToAccount(ctx context.Context, customerID, invoiceID, returnID, currency string, amount float64) (float64, error) {
	return p.svc.CreditReturnToAccount(ctx, customerID, invoiceID, returnID, currency, amount)
}

func (p *receivablesPort) RefreshCustomerBalance(ctx context.Context, customerID string, enforceCreditLimit bool) (float64, error) {
	return p.svc.RefreshCustomerBalance(ctx, customerID, enforceCreditLimit)
}

func (p *receivablesPort) CustomerStatement(ctx context.Context, customerID, from, to string) (*plugincaps.FinanceCustomerStatement, error) {
	return p.svc.CustomerStatement(ctx, customerID, from, to)
}

func (p *receivablesPort) RefundCustomerCredit(ctx context.Context, req plugincaps.CustomerRefundRequest) (*plugincaps.CustomerRefundResult, error) {
	refund, err := p.svc.RefundCredit(ctx, financetypes.RefundCreditRequest{
		Side: financetypes.SideReceivable, PartyID: req.CustomerID, Amount: req.Amount, Currency: req.Currency,
		PaymentAccountID: req.PaymentAccountID, Reference: req.Reference, Notes: req.Notes,
		SourceIDs: []string{req.CreditNoteID}, IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		return nil, err
	}
	return &plugincaps.CustomerRefundResult{
		PaymentID: refund.PaymentID, PaymentNumber: refund.PaymentNumber, Pending: refund.Status == "pending",
	}, nil
}

var (
	_ plugincaps.FinanceReceivablesPort = (*receivablesPort)(nil)
	_ plugincaps.CustomerRefundPort     = (*receivablesPort)(nil)
)
