package service

import (
	"context"
	"slices"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// saleTaxes is a sale taxed one way: the tax of each line and what the sale
// comes to, in minor units.
type saleTaxes struct {
	lines           []float64
	computed        []plugincaps.LineTax
	taxMinor, total int64
}

// taxesAsPaid finds the tax an offline till took on a queued sale that does
// not come to the figures of today's settings. The customer has paid and left,
// so the sale is booked as it was rung up when that is what the shop charged:
// at rates in force at the sale or at most offlineTillWindow before it, and
// with the service charge taxed or not. It returns nil when neither accounts
// for the difference.
func (s *DefaultService) taxesAsPaid(
	ctx context.Context,
	p saleParams,
	lines []plugincaps.LineTaxInput,
	charge *saleServiceCharge,
	goodsMinor int64,
	paid func(saleTaxes) bool,
	decimals int,
) (*saleTaxes, error) {
	audit := func(action string, details map[string]any) {
		details["tenant_id"], details["company_id"] = p.TenantID, p.CompanyID
		details["register_id"], details["session_id"], details["queued_at"] = p.RegisterID, p.SessionID, p.QueuedAt
		s.WriteAudit(ctx, action, p.SaleID, details)
	}
	ways := [][]plugincaps.LineTaxInput{lines}
	if charge != nil {
		other := slices.Clone(lines)
		other[len(other)-1].TaxCategory = otherServiceChargeTax(charge.tax.Category)
		ways = append(ways, other)
		taxes, err := s.saleTaxAndTotal(ctx, p, other, goodsMinor, decimals)
		if err != nil {
			return nil, err
		}
		if paid(taxes) {
			audit("offline_service_charge_tax_kept", map[string]any{
				"order_type": p.OrderType, "service_charge": charge.line.gross, "charged_tax": taxes.lines[len(taxes.lines)-1],
			})
			return &taxes, nil
		}
	}
	for _, way := range ways {
		past, err := s.taxCalc.PastLineTaxes(ctx, way, p.QueuedAt.Add(-offlineTillWindow), *p.QueuedAt)
		if err != nil {
			return nil, saleTaxError(ctx, err)
		}
		for _, charged := range past {
			taxes, err := addSaleTaxes(p, charged.Lines, goodsMinor, decimals)
			if err != nil {
				return nil, err
			}
			if paid(taxes) {
				audit("offline_sale_tax_kept", map[string]any{
					"charged_tax": taxes.taxMinor, "rates_from": charged.From, "rates_until": charged.Until,
				})
				return &taxes, nil
			}
		}
	}
	return nil, nil
}
