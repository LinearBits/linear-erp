package repomock

import (
	"context"
	"fmt"
	"sort"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

type mockCreditRefund struct {
	financetypes.CreditRefundAllocation
	voided bool
}

func (r *Repository) CreateCreditRefundAllocation(_ context.Context, a *financetypes.CreditRefundAllocation) error {
	a.ID = fmt.Sprintf("refund-alloc-%d", len(r.refunds)+1)
	r.refunds = append(r.refunds, mockCreditRefund{CreditRefundAllocation: *a})
	return nil
}

func (r *Repository) CreditRefundAllocationsFrom(_ context.Context, _, _, sourceType, sourceID string) ([]financetypes.CreditRefundAllocation, error) {
	var out []financetypes.CreditRefundAllocation
	for _, a := range r.refunds {
		if !a.voided && a.SourceType == sourceType && a.SourceID == sourceID {
			out = append(out, a.CreditRefundAllocation)
		}
	}
	return out, nil
}

func (r *Repository) CreditRefundAllocationsOf(_ context.Context, _, _, refundID string) ([]financetypes.CreditRefundAllocation, error) {
	var out []financetypes.CreditRefundAllocation
	for _, a := range r.refunds {
		if !a.voided && a.RefundID == refundID {
			out = append(out, a.CreditRefundAllocation)
		}
	}
	return out, nil
}

func (r *Repository) VoidCreditRefundAllocations(_ context.Context, _, _, refundID string) ([]financetypes.CreditRefundAllocation, error) {
	var out []financetypes.CreditRefundAllocation
	for i := range r.refunds {
		a := &r.refunds[i]
		if !a.voided && a.RefundID == refundID {
			a.voided = true
			out = append(out, a.CreditRefundAllocation)
		}
	}
	return out, nil
}

// RefundablePaymentIDs lists the party's completed payments of the side's
// types with an unapplied part (amount less allocations and refunds), oldest
// first.
func (r *Repository) RefundablePaymentIDs(ctx context.Context, _, _, side, partyID string) ([]string, error) {
	partyField, types := "customer_id", financetypes.ReceivablePaymentTypes
	if side == financetypes.SidePayable {
		partyField, types = "supplier_id", financetypes.PayablePaymentTypes
	}
	payments, _, err := r.MockEntityRepository.List(ctx, "Payment", map[string]any{}, 10000, 0)
	if err != nil {
		return nil, err
	}
	type candidate struct{ id, at string }
	var found []candidate
	for _, p := range payments {
		id := fmt.Sprint(p["id"])
		if fmt.Sprint(p[partyField]) != partyID || fmt.Sprint(p["status"]) != "completed" || p["voided_at"] != nil {
			continue
		}
		matched := false
		for _, t := range types {
			matched = matched || fmt.Sprint(p["payment_type"]) == t
		}
		if !matched {
			continue
		}
		open := toMockFloat(p["amount"]) - r.refundedFrom(financetypes.AllocationPayment, id)
		for _, a := range r.allocations {
			if !a.voided && a.SourceType == financetypes.AllocationPayment && a.SourceID == id {
				open -= a.Amount
			}
		}
		if open > 0.00005 {
			found = append(found, candidate{id: id, at: fmt.Sprint(p["paid_at"])})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].at != found[j].at {
			return found[i].at < found[j].at
		}
		return found[i].id < found[j].id
	})
	out := make([]string, 0, len(found))
	for _, c := range found {
		out = append(out, c.id)
	}
	return out, nil
}

func (r *Repository) refundedFrom(sourceType, sourceID string) float64 {
	var total float64
	for _, a := range r.refunds {
		if !a.voided && a.SourceType == sourceType && a.SourceID == sourceID {
			total += a.Amount
		}
	}
	return total
}
