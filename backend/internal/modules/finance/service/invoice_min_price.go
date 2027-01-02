package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// checkSalesInvoiceMinPrice runs when a sales invoice raised on its own (not
// from a till sale or a sales order, which were checked there, nor a
// subscription's renewal) is issued. A product line that, after its own
// discount and its share of the invoice discount, comes to less than the
// product's minimum price needs a supervisor or above to issue it, as a sales
// order below the minimum needs their approval. A pricing.min_price_guard rule
// of the company's own names the minimum, or refuses a price outright, for
// every product.
func (s *DefaultService) checkSalesInvoiceMinPrice(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if kind != invoicekind.Sales || callerIsSupervisor(ctx) ||
		strings.TrimSpace(conv.AsString(doc["sales_order_id"])) != "" ||
		strings.TrimSpace(conv.AsString(doc["sale_id"])) != "" ||
		s.billsCustomerSubscription(ctx, doc) {
		return nil
	}
	items := conv.ExtractItems(doc["items"])
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if line, ok := item.(map[string]any); ok {
			if id := strings.TrimSpace(conv.AsString(line["product_id"])); id != "" {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	products, _, err := s.Repo().List(ctx, "Product", map[string]any{
		"id": map[string]any{"$in": ids}, "__skip_total": true, "__fields": []string{"id", "name", "min_price"},
	}, int32(len(ids)), 0)
	if err != nil {
		return fmt.Errorf("load invoice products: %w", err)
	}
	own := ownRule(ctx, minPriceGuardLogicKey)
	floors, names := map[string]float64{}, map[string]string{}
	for _, p := range products {
		if floor := conv.ToFloat64(p["min_price"]); floor > 0 || own {
			floors[conv.AsString(p["id"])] = floor
			names[conv.AsString(p["id"])] = conv.AsString(p["name"])
		}
	}
	if len(floors) == 0 {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(doc["tenant_id"]), conv.AsString(doc["company_id"]))
	if err != nil {
		return err
	}
	d, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	postingAt, explicit := invoicePostingDate(doc, s.deps.Now(ctx))
	fx, err := s.documentFXFor(ctx, resolved.TenantID, resolved.CompanyID, conv.AsString(doc["currency"]),
		s.accountingDay(ctx, resolved.CompanyID, postingAt, explicit), "The invoice")
	if err != nil {
		return err
	}
	docDecimals := d
	if fx.Currency != "" {
		docDecimals = money.Decimals(fx.Currency)
	}
	nets := make([]float64, len(items))
	quantities := make([]float64, len(items))
	productIDs := make([]string, len(items))
	for i, item := range items {
		line, _ := item.(map[string]any)
		quantities[i] = conv.ToFloat64(line["quantity"])
		productIDs[i] = strings.TrimSpace(conv.AsString(line["product_id"]))
		gross := money.Round(packs.Gross(line), docDecimals)
		discount := conv.ToFloat64(line["discount"])
		if strings.EqualFold(strings.TrimSpace(conv.AsString(line["discount_type"])), "percent") {
			discount = gross * discount / 100
		}
		nets[i] = money.Round(gross-math.Max(0, discount), docDecimals)
	}
	if header := conv.ToFloat64(doc["discount"]); header > 0 {
		nets = docpricing.DiscountedNets(nets, money.ToMinor(header, docDecimals), docDecimals)
	}
	var below, reasons []string
	for i := range items {
		floor, ok := floors[productIDs[i]]
		if !ok || quantities[i] <= 0 {
			continue
		}
		net, refused, why := fx.toBase(nets[i]), false, ""
		if own {
			floor, refused, why = askMinPriceRule(ctx, productIDs[i], floor, net/quantities[i], quantities[i])
		}
		under := money.ToMinor(net, d) < money.ToMinor(floor*quantities[i], d)
		switch {
		case (refused || under) && why != "":
			reasons = append(reasons, names[productIDs[i]]+": "+why)
		case under:
			below = append(below, names[productIDs[i]])
		case refused:
			reasons = append(reasons, "your minimum price rule does not allow this price for "+names[productIDs[i]])
		}
	}
	if len(below) > 0 {
		reasons = slices.Insert(reasons, 0, strings.Join(below, ", ")+" below the minimum price")
	}
	if len(reasons) == 0 {
		return nil
	}
	return logicinvoke.Refused(ctx, minPriceGuardLogicKey, apperr.Validation("This invoice needs a supervisor: "+strings.Join(reasons, "; ")+
		". Save it as a draft for a supervisor to issue, or raise a sales order"))
}
