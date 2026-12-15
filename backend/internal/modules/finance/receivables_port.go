package finance

import (
	"context"

	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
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

var _ plugincaps.FinanceReceivablesPort = (*receivablesPort)(nil)
