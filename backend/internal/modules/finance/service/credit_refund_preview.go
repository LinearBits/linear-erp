package service

import (
	"context"
	"fmt"
	"slices"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type paymentCreditReader interface {
	PaymentCreditAllocations(ctx context.Context, tenantID, companyID string, ids []string) ([]types.InvoiceAllocation, []types.CreditRefundAllocation, error)
}

// A preview is local to one unlocked read. Posting still locks each payment
// before reading its current allocations.
type refundPaymentPreview struct {
	payments map[string]map[string]any
	invoices map[string]map[string]any
	applied  map[string][]types.InvoiceAllocation
	refunded map[string]float64
}

func (s *DefaultService) previewPaymentCredits(ctx context.Context, reader paymentCreditReader, tenantID, companyID string, ids []string, base string) (*refundPaymentPreview, error) {
	payments, err := refundRowsByID(ctx, s.payments.Repo(), tenantID, companyID, "Payment", ids)
	if err != nil {
		return nil, err
	}
	p := &refundPaymentPreview{
		payments: payments,
		applied:  make(map[string][]types.InvoiceAllocation),
		refunded: make(map[string]float64),
	}
	var invoiceIDs []string
	seen := make(map[string]bool)
	for batch := range slices.Chunk(ids, pagination.InternalScanBatch) {
		allocs, refunds, err := reader.PaymentCreditAllocations(ctx, tenantID, companyID, batch)
		if err != nil {
			return nil, err
		}
		for _, a := range allocs {
			p.applied[a.SourceID] = append(p.applied[a.SourceID], a)
			payment := payments[a.SourceID]
			if payment != nil && documentCurrency(payment, base) == base && !seen[a.InvoiceID] {
				seen[a.InvoiceID] = true
				invoiceIDs = append(invoiceIDs, a.InvoiceID)
			}
		}
		for _, refund := range refunds {
			p.refunded[refund.SourceID] += refund.Amount
		}
	}
	p.invoices, err = refundRowsByID(ctx, s.Repo(), tenantID, companyID, "Invoice", invoiceIDs)
	if err != nil {
		return nil, fmt.Errorf("load allocated invoices: %w", err)
	}
	return p, nil
}

func refundRowsByID(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, entity string, ids []string) (map[string]map[string]any, error) {
	byID := make(map[string]map[string]any, len(ids))
	for batch := range slices.Chunk(ids, pagination.InternalScanBatch) {
		filters := map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "id": map[string]any{"$in": batch}, "include_archived": true,
		}
		if entity == "Invoice" {
			filters["__fields"] = []string{"id", "tenant_id", "company_id", "invoice_number", "currency", "exchange_rate"}
		} else {
			filters["__full_row"] = true
		}
		rows, err := repo.ListData(ctx, entity, filters, int32(len(batch)), 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			byID[crud.Stringify(row["id"])] = row
		}
	}
	return byID, nil
}

func (p *refundPaymentPreview) open(tenantID, companyID string, payment map[string]any, base string) (float64, error) {
	id := crud.Stringify(payment["id"])
	allocs := p.applied[id]
	applied := allocatedTotal(allocs)
	if len(allocs) > 0 && documentCurrency(payment, base) == base {
		var err error
		applied, err = allocatedBaseFromInvoices(tenantID, companyID, allocs, base, func(id string) map[string]any {
			return p.invoices[id]
		})
		if err != nil {
			return 0, err
		}
	}
	return unappliedPaymentAmount(payment, applied+money.Round(p.refunded[id], money.MaxDecimals))
}
