package service

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// systemServiceChargeSKU identifies the company's system "Service charge"
// product, which the charge's sale line is recorded against (sale_items.product_id
// is a FK), so it is receipted, taxed, returned and reported like any line.
const systemServiceChargeSKU = "SYS-SERVICE-CHARGE"

// saleServiceCharge is the service charge line of a sale.
type saleServiceCharge struct {
	line saleReconcileLine
	item types.ProcessSaleItem
	tax  docpricing.TaxSettings
}

// serviceChargeFor works out the company's service charge on the sale's order
// type: a percentage of the goods after every discount (gift card value is not
// goods), or nil when none applies. The till shows and takes the same figure
// (cart.ts cartTotals), so a different one is refused. An offline sale was
// paid with what the till knew, so it keeps the charge it took.
func (s *DefaultService) serviceChargeFor(ctx context.Context, repo plugincaps.CRUDPort, p saleParams, lines []saleReconcileLine, lineDiscounts []float64) (*saleServiceCharge, error) {
	claimed := saleRound(p, p.ServiceCharge.InexactFloat64())
	if p.OrderType == "" {
		if claimed != 0 {
			return nil, apperr.Validation("a service charge needs the sale's order_type")
		}
		return nil, nil
	}
	rules, err := s.companyPosSettings(ctx, p.TenantID, p.CompanyID)
	if err != nil {
		return nil, err
	}
	rule := rules.ServiceCharge
	var goods float64
	for i, line := range lines {
		if !isGiftCardProduct(line.product) {
			goods += math.Max(0, saleRound(p, line.gross-lineDiscounts[i]))
		}
	}
	goods = saleRound(p, goods)
	amount := serviceChargeOn(p, rule, p.OrderType, goods)
	if saleMinor(p, claimed) != saleMinor(p, amount) {
		if p.QueuedAt == nil {
			decimals := int32(money.Decimals(p.Currency))
			return nil, apperr.Validation(fmt.Sprintf("The service charge on this order is %s, not %s",
				decimal.NewFromFloat(amount).StringFixed(decimals), decimal.NewFromFloat(claimed).StringFixed(decimals))).
				WithDetails(map[string]any{"reason": "service_charge_changed", "service_charge": amount})
		}
		if claimed < 0 || claimed > goods {
			return nil, apperr.Validation("the service charge is more than the goods it is charged on")
		}
		s.WriteAudit(ctx, "offline_service_charge_kept", p.SaleID, map[string]any{
			"tenant_id": p.TenantID, "company_id": p.CompanyID, "register_id": p.RegisterID, "session_id": p.SessionID,
			"queued_at": p.QueuedAt, "order_type": p.OrderType, "charged": claimed, "current": amount,
		})
		amount = claimed
	}
	if amount <= 0 {
		return nil, nil
	}
	productID, err := s.systemServiceChargeProductID(ctx, repo, p.TenantID, p.CompanyID)
	if err != nil {
		return nil, err
	}
	name := "Service charge"
	if amount == saleRound(p, goods*rule.Pct/100) {
		name += " " + strconv.FormatFloat(rule.Pct, 'f', -1, 64) + "%"
	}
	out := &saleServiceCharge{
		line: saleReconcileLine{
			itemIdx: len(p.Items),
			product: &types.Product{
				BaseModel: types.BaseModel{ID: productID, TenantID: p.TenantID, CompanyID: p.CompanyID},
				Name:      name, SKU: systemServiceChargeSKU, ProductType: "service",
			},
			qty: 1, unit: amount, gross: amount,
		},
		item: types.ProcessSaleItem{ProductID: productID, Quantity: 1, UnitPrice: decimal.NewFromFloat(amount), IsServiceCharge: true},
	}
	if !rule.Taxed {
		out.tax.Category = plugincaps.TaxCategoryExempt
	}
	return out, nil
}

// otherServiceChargeTax is the category of a charge taxed the other way: at
// the company's own rate (no category), or not at all.
func otherServiceChargeTax(category string) string {
	if category == plugincaps.TaxCategoryExempt {
		return ""
	}
	return plugincaps.TaxCategoryExempt
}

// saleItem is the charge's row in sale_items; reconcileSaleTotals fills in its
// tax and total with the other lines.
func (c *saleServiceCharge) saleItem(p saleParams) types.SaleItem {
	return types.SaleItem{
		BaseModel: types.BaseModel{
			ID: uuid.New().String(), TenantID: p.TenantID, CompanyID: p.CompanyID, CreatedAt: p.Now, UpdatedAt: p.Now,
		},
		SaleID: p.SaleID, ProductID: c.item.ProductID, ItemName: c.line.product.Name, Quantity: 1, UnitPrice: c.line.unit,
	}
}

// withoutServiceChargeLines refuses a service charge sent as a sale line: the
// server adds it (serviceChargeFor).
func withoutServiceChargeLines(items []types.ProcessSaleItem) error {
	for i, item := range items {
		if item.IsServiceCharge {
			return apperr.Validation(fmt.Sprintf("line %d: send the service charge in service_charge, not as a line", i+1))
		}
	}
	return nil
}

// saleServiceChargeNet is the service charge the sale books as income, before tax.
func saleServiceChargeNet(p saleParams) float64 {
	var net float64
	for _, item := range p.Items {
		if item.IsServiceCharge {
			net += item.LineTotal.InexactFloat64()
		}
	}
	return saleRound(p, net)
}

// systemServiceChargeProductID finds, or adds once per company, the product
// the charge is recorded against. It holds no stock and is never on the till's
// grid, and archiving it does not stop the charge.
func (s *DefaultService) systemServiceChargeProductID(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) (string, error) {
	find := func() (string, error) {
		rows, _, err := repo.List(ctx, "Product", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "sku": systemServiceChargeSKU,
			"include_archived": true, "__skip_total": true,
		}, 1, 0)
		if err != nil || len(rows) == 0 {
			return "", err
		}
		return crud.Stringify(rows[0]["id"]), nil
	}
	if id, err := find(); err != nil || id != "" {
		return id, err
	}
	if tx := db.TxFromContext(ctx); tx != nil {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('system-service-charge-product:' || $1::text || ':' || $2::text, 0))",
			tenantID, companyID); err != nil {
			return "", fmt.Errorf("lock service charge product: %w", err)
		}
		if id, err := find(); err != nil || id != "" {
			return id, err
		}
	}
	id := uuid.New().String()
	if _, err := createRecord(rulehooks.Settled(ctx), repo, "Product", map[string]any{
		"id":               id,
		"tenant_id":        tenantID,
		"company_id":       companyID,
		"name":             "Service charge",
		"sku":              systemServiceChargeSKU,
		"product_type":     "service",
		"price":            0,
		"track_inventory":  false,
		"available_in_pos": false,
		"is_purchasable":   false,
		"is_sellable":      true,
		"is_active":        true,
		"description":      "Service charge added to orders at the till (system product)",
	}); err != nil {
		return "", fmt.Errorf("add system service charge product: %w", err)
	}
	return id, nil
}

// saleOrderType reads the request's order type.
func saleOrderType(raw string) (string, error) {
	orderType, ok := possettings.OrderType(raw)
	if !ok {
		return "", apperr.Validation("order_type must be dine_in, takeaway or delivery")
	}
	return orderType, nil
}
