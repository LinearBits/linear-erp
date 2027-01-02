package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// purchaseOrderLineNet is a line's value net of its line discount:
// quantity x unit_price − discount_amount (packs x pack_price for a line
// ordered in packs), never below zero. The stored
// line_total is this value (the line normalizers derive it), so a client
// cannot price a line away from its own terms. It is rounded to the order
// currency's decimals.
func purchaseOrderLineNet(item map[string]any, decimals int) float64 {
	return money.Round(math.Max(packs.Gross(item)-conv.ToFloat64(item["discount_amount"]), 0), decimals)
}

// purchaseOrderTotals derives the header totals the way the PO form computes
// them: subtotal = lines net of line discounts − header discount, total =
// subtotal + header tax, in the order currency's decimals. When supplier
// prices include tax (pricesIncludeTax) the tax is inside the lines instead:
// the total is what the lines ask and the subtotal is it less the tax.
func purchaseOrderTotals(po map[string]any, items []map[string]any, decimals int, taxTotal float64, pricesIncludeTax bool) (subtotal, total float64) {
	var lines float64
	for _, item := range items {
		lines += purchaseOrderLineNet(item, decimals)
	}
	asked := money.Round(math.Max(lines-conv.ToFloat64(po["discount_total"]), 0), decimals)
	if pricesIncludeTax {
		return money.Round(math.Max(asked-taxTotal, 0), decimals), asked
	}
	return asked, money.Round(asked+taxTotal, decimals)
}

func checkedPurchaseOrderTotals(po map[string]any, items []map[string]any, decimals int, taxTotal float64, pricesIncludeTax bool) (float64, float64, error) {
	if taxTotal < 0 || !validate.NumericFitsScale(taxTotal, 10, 4) {
		return 0, 0, apperr.Validation("purchase order tax total must be non-negative and fit numeric(14,4)")
	}
	subtotal, total := purchaseOrderTotals(po, items, decimals, taxTotal, pricesIncludeTax)
	if !validate.NumericFitsScale(subtotal, 10, 4) || !validate.NumericFitsScale(total, 10, 4) {
		return 0, 0, apperr.Validation("purchase order totals must fit numeric(14,4)")
	}
	return subtotal, total, nil
}

// documentDecimals is the decimals of a purchasing document's currency, or of
// the company's base currency when it names none.
func documentDecimals(ctx context.Context, port plugincaps.CRUDPort, doc map[string]any, companyID string) (int, error) {
	if currency := strings.TrimSpace(conv.AsString(doc["currency"])); currency != "" {
		return money.Decimals(currency), nil
	}
	if companyID == "" {
		companyID = conv.AsString(doc["company_id"])
	}
	return plugincaps.CompanyDecimals(ctx, port, companyID)
}

// purchaseOrderLocked reports whether a PO is submitted or past approval: its
// lines and priced header fields are what its approvers decide on (the
// routing chose them by the submitted total), then what was approved,
// budgeted and received against. A rejected order is reworked.
func purchaseOrderLocked(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "draft", "rejected":
		return false
	}
	return true
}

// purchaseOrderFrozenFields cannot change once the order is submitted.
var purchaseOrderFrozenFields = []string{"order_number", "supplier_id", "currency", "discount_total", "tax_total", "warehouse_id", "shipping_address"}

var purchaseOrderApprovalFields = []string{"approved_at", "approved_by", "rejection_reason"}

// purchaseOrderHooks keeps purchase order headers and lines consistent:
// line_total and the header subtotal/total are derived on the server, and an
// approved order's lines and priced fields are frozen.
type purchaseOrderHooks struct {
	port plugincaps.CRUDPort
	tax  plugincaps.TaxCalculationPort
	// catalog supplies each line's product (or variant) tax settings, so an
	// exempt or own-rate product is taxed as on sales documents.
	catalog plugincaps.CatalogLookupPort
	// vendors has the suppliers' price lists.
	vendors pluginkit.Port[plugincaps.VendorLookupPort]
	// number allocates the next order number of the company.
	number func(ctx context.Context, tenantID, companyID string) (string, error)
}

// deferOrderTotalsKey marks the lines of an order that is still being made:
// its totals follow once they are all in, and are announced with the order.
type deferOrderTotalsKey struct{}

func (h purchaseOrderHooks) parent(ctx context.Context, poID string) (map[string]any, error) {
	if strings.TrimSpace(poID) == "" {
		return nil, apperr.Validation("purchase_order_id is required")
	}
	locked, _, err := h.port.ListForUpdate(ctx, "PurchaseOrder", map[string]any{
		"id": poID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, apperr.NotFound("purchase_order", poID)
	}
	return locked[0], nil
}

// normalizeOrderCreate validates a new header; its totals start from no
// lines (the lines' writes derive them).
func (h purchaseOrderHooks) normalizeOrderCreate(ctx context.Context, data map[string]any) error {
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(data["tenant_id"]), conv.AsString(data["company_id"]))
	if err != nil {
		return err
	}
	// Orders are numbered by the server, from the company's series.
	if data["order_number"], err = h.number(ctx, resolved.TenantID, resolved.CompanyID); err != nil {
		return err
	}
	if err := NormalizePurchaseOrderCreate(ctx, data); err != nil {
		return err
	}
	for _, field := range purchaseOrderApprovalFields {
		if value := data[field]; value != nil && strings.TrimSpace(crud.Stringify(value)) != "" {
			return apperr.Validation(field + " is set by purchase order approval")
		}
		delete(data, field)
	}
	if err := h.deliverToWarehouse(ctx, data); err != nil {
		return err
	}
	decimals, err := documentDecimals(ctx, h.port, data, resolved.CompanyID)
	if err != nil {
		return err
	}
	inclusive, err := h.pricesIncludeTax(ctx, data)
	if err != nil {
		return err
	}
	taxTotal, _, err := h.purchaseOrderTax(ctx, data, nil, decimals, inclusive)
	if err != nil {
		return err
	}
	subtotal, total, err := checkedPurchaseOrderTotals(data, nil, decimals, taxTotal, inclusive)
	if err != nil {
		return err
	}
	data["tax_total"], data["subtotal"], data["total"] = taxTotal, subtotal, total
	return nil
}

// normalizeOrderUpdate refuses changes to an approved order's priced fields
// and re-derives subtotal/total whenever the patch touches them.
func (h purchaseOrderHooks) normalizeOrderUpdate(ctx context.Context, id string, patch map[string]any) error {
	if err := NormalizePurchaseOrderUpdate(ctx, patch); err != nil {
		return err
	}
	touchesTotals := false
	for _, f := range []string{"discount_total", "tax_total", "subtotal", "total"} {
		if _, ok := patch[f]; ok {
			touchesTotals = true
		}
	}
	_, touchesFrozen := firstChangedField(patch, nil, purchaseOrderFrozenFields)
	_, touchesApproval := firstChangedField(patch, nil, purchaseOrderApprovalFields)
	_, touchesStatus := patch["status"]
	if !touchesTotals && !touchesFrozen && !touchesApproval && !touchesStatus {
		return nil
	}
	stored, err := h.parent(ctx, id)
	if err != nil {
		return err
	}
	if number, supplied := patch["order_number"]; supplied && conv.AsString(number) != conv.AsString(stored["order_number"]) {
		return apperr.Validation("order_number is server-assigned and cannot be changed")
	}
	if err := entitypolicy.CheckGenericStatusChange("PurchaseOrder", stored, patch); err != nil {
		return err
	}
	if status, supplied := patch["status"]; supplied && sameValue(status, stored["status"]) {
		delete(patch, "status")
	}
	if field, changed := firstChangedField(patch, stored, purchaseOrderApprovalFields); changed {
		return apperr.Validation(field + " is set by purchase order approval")
	}
	for _, field := range purchaseOrderApprovalFields {
		delete(patch, field)
	}
	if purchaseOrderLocked(conv.AsString(stored["status"])) {
		if f, changed := firstChangedField(patch, stored, purchaseOrderFrozenFields); changed {
			return apperr.Validation(f + " of a submitted or approved purchase order cannot be changed")
		}
		// The approved totals stand; a form echoing its own sums changes nothing.
		delete(patch, "subtotal")
		delete(patch, "total")
		return nil
	}
	if err := h.moveToWarehouse(ctx, id, patch); err != nil {
		return err
	}
	if currency, ok := patch["currency"]; ok && !strings.EqualFold(strings.TrimSpace(conv.AsString(currency)), strings.TrimSpace(conv.AsString(stored["currency"]))) {
		items, _, err := h.port.List(ctx, "PurchaseOrderItem", map[string]any{
			"purchase_order_id": id, "__fields": []string{"id"}, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(items) > 0 {
			return apperr.Validation("currency cannot change after lines are added to a purchase order")
		}
	}
	// Another supplier may charge tax differently.
	if _, moved := firstChangedField(patch, stored, []string{"supplier_id"}); moved {
		touchesTotals = true
	}
	if !touchesTotals {
		return nil
	}
	merged := make(map[string]any, len(stored)+len(patch))
	for k, v := range stored {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	items, err := listPurchaseOrderItems(ctx, h.port, id)
	if err != nil {
		return err
	}
	decimals, err := documentDecimals(ctx, h.port, merged, "")
	if err != nil {
		return err
	}
	if err := validatePurchaseOrderLines(items, decimals); err != nil {
		return err
	}
	inclusive, err := h.pricesIncludeTax(ctx, merged)
	if err != nil {
		return err
	}
	taxTotal, lineTaxes, err := h.purchaseOrderTax(ctx, merged, items, decimals, inclusive)
	if err != nil {
		return err
	}
	subtotal, total, err := checkedPurchaseOrderTotals(merged, items, decimals, taxTotal, inclusive)
	if err != nil {
		return err
	}
	if err := h.writeLineTaxes(ctx, id, items, lineTaxes); err != nil {
		return err
	}
	patch["tax_total"], patch["subtotal"], patch["total"] = taxTotal, subtotal, total
	return nil
}

// beforeOrderDelete retains orders past approval and cancelled orders.
func (h purchaseOrderHooks) beforeOrderDelete(ctx context.Context, id string) error {
	stored, err := h.parent(ctx, id)
	if err != nil {
		return err
	}
	if purchaseOrderLocked(conv.AsString(stored["status"])) {
		return apperr.Validation("only a draft purchase order can be deleted; cancel one that was submitted")
	}
	return reopenRFQOfOrder(ctx, h.port, stored)
}

func (h purchaseOrderHooks) refreshTotals(ctx context.Context, poID string) error {
	po, err := h.parent(ctx, poID)
	if err != nil {
		return err
	}
	items, err := listPurchaseOrderItems(ctx, h.port, poID)
	if err != nil {
		return err
	}
	return h.writeTotals(ctx, po, items)
}

func (h purchaseOrderHooks) writeTotals(ctx context.Context, po map[string]any, items []map[string]any) error {
	if purchaseOrderLocked(conv.AsString(po["status"])) {
		return nil
	}
	totals, err := h.deriveTotals(ctx, po, items)
	if err != nil {
		return err
	}
	if sameValue(po["subtotal"], totals["subtotal"]) && sameValue(po["total"], totals["total"]) && sameValue(po["tax_total"], totals["tax_total"]) {
		return nil
	}
	id := conv.AsString(po["id"])
	saved, err := h.port.Update(ctx, "PurchaseOrder", id, totals)
	if err != nil || ctx.Value(deferOrderTotalsKey{}) == id {
		return err
	}
	return crud.PublishUpdated(ctx, "PurchaseOrder", id, po, saved)
}

// deriveTotals prices the order's lines under today's tax settings, stores
// each line's tax, and returns the header's subtotal, total and tax_total.
func (h purchaseOrderHooks) deriveTotals(ctx context.Context, po map[string]any, items []map[string]any) (map[string]any, error) {
	decimals, err := documentDecimals(ctx, h.port, po, "")
	if err != nil {
		return nil, err
	}
	if err := validatePurchaseOrderLines(items, decimals); err != nil {
		return nil, err
	}
	inclusive, err := h.pricesIncludeTax(ctx, po)
	if err != nil {
		return nil, err
	}
	taxTotal, lineTaxes, err := h.purchaseOrderTax(ctx, po, items, decimals, inclusive)
	if err != nil {
		return nil, err
	}
	subtotal, total, err := checkedPurchaseOrderTotals(po, items, decimals, taxTotal, inclusive)
	if err != nil {
		return nil, err
	}
	if err := h.writeLineTaxes(ctx, conv.AsString(po["id"]), items, lineTaxes); err != nil {
		return nil, err
	}
	return map[string]any{"subtotal": subtotal, "total": total, "tax_total": taxTotal}, nil
}

// pricesIncludeTax reports whether the order's company quotes supplier
// prices with tax included (the "supplier prices include tax" tax setting).
func (h purchaseOrderHooks) pricesIncludeTax(ctx context.Context, po map[string]any) (bool, error) {
	return taxsettings.PurchasePricesIncludeTax(ctx, h.port, conv.AsString(po["company_id"]))
}

// purchaseOrderTax is the tax engine's total for the order's lines, added on
// top of them or, when pricesIncludeTax, backed out of them. A missing engine,
// an empty order or a supplier that charges no tax is zero: a client's tax_total is never trusted.
func (h purchaseOrderHooks) purchaseOrderTax(ctx context.Context, po map[string]any, items []map[string]any, decimals int, pricesIncludeTax bool) (float64, []float64, error) {
	if h.tax == nil || len(items) == 0 {
		return 0, make([]float64, len(items)), nil
	}
	exempt, err := docpricing.SupplierTaxExempt(ctx, h.port, conv.AsString(po["supplier_id"]))
	if err != nil {
		return 0, nil, err
	}
	if exempt {
		return 0, make([]float64, len(items)), nil
	}
	// The header discount is shared across the lines by their net value
	// before tax, as sales documents do: tax is charged on what is paid.
	nets := make([]float64, len(items))
	for i, item := range items {
		nets[i] = purchaseOrderLineNet(item, decimals)
	}
	taxable := docpricing.DiscountedNets(nets, money.ToMinor(conv.ToFloat64(po["discount_total"]), decimals), decimals)
	var taxes []plugincaps.LineTax
	if h.catalog != nil {
		lines := make([]docpricing.Line, len(items))
		for i, item := range items {
			lines[i] = docpricing.Line{
				ProductID: strings.TrimSpace(conv.AsString(item["product_id"])),
				VariantID: strings.TrimSpace(conv.AsString(item["product_variant_id"])),
			}
		}
		taxes, err = docpricing.CatalogTaxer(h.catalog, h.tax)(ctx, lines, taxable, pricesIncludeTax)
	} else {
		inputs := make([]plugincaps.LineTaxInput, len(items))
		for i := range items {
			inputs[i] = plugincaps.LineTaxInput{Net: taxable[i], PriceIncludesTax: pricesIncludeTax}
		}
		taxes, err = h.tax.LineTaxes(ctx, inputs)
	}
	if err != nil {
		return 0, nil, err
	}
	// The order tax is the sum of the line taxes as stored (each rounded to
	// the currency), so the printed lines add up to it to the minor unit.
	var total float64
	lineTaxes := make([]float64, len(items))
	for i, line := range taxes {
		if i < len(lineTaxes) {
			lineTaxes[i] = money.Round(line.Tax, decimals)
			total += lineTaxes[i]
		}
	}
	return money.Round(total, decimals), lineTaxes, nil
}

// writeLineTaxes stores each line's share of the order tax on the line, so a
// printed or emailed order shows the tax per line that adds up to the total.
// The writes skip the line hooks' totals refresh: the caller derives them.
func (h purchaseOrderHooks) writeLineTaxes(ctx context.Context, poID string, items []map[string]any, lineTaxes []float64) error {
	lineCtx := context.WithValue(ctx, deferOrderTotalsKey{}, poID)
	for i, item := range items {
		if i >= len(lineTaxes) || sameValue(item["tax_amount"], lineTaxes[i]) {
			continue
		}
		id := conv.AsString(item["id"])
		if id == "" {
			continue
		}
		if _, err := h.port.Update(lineCtx, "PurchaseOrderItem", id, map[string]any{"tax_amount": lineTaxes[i]}); err != nil {
			return err
		}
		item["tax_amount"] = lineTaxes[i]
	}
	return nil
}

// firstChangedField returns the first of fields the patch sets to a value
// other than stored's (any present field when stored is nil).
func firstChangedField(patch, stored map[string]any, fields []string) (string, bool) {
	for _, f := range fields {
		v, ok := patch[f]
		if !ok {
			continue
		}
		if stored == nil || !sameValue(v, stored[f]) {
			return f, true
		}
	}
	return "", false
}

func sameValue(a, b any) bool {
	fa, okA := conv.AsFloat64(a)
	fb, okB := conv.AsFloat64(b)
	if okA && okB {
		return math.Abs(fa-fb) < 1e-6
	}
	if okA || okB {
		return a == nil && fb == 0 || b == nil && fa == 0
	}
	return strings.TrimSpace(crud.Stringify(a)) == strings.TrimSpace(crud.Stringify(b))
}
