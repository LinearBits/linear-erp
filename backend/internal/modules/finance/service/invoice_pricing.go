package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An invoice is priced by the server, like a quotation or a sales order: its
// lines, the header discount and the tax engine give the subtotal, tax and
// total (docpricing). A draft is repriced whenever its lines change, and
// again when it is issued; an issued invoice's lines are fixed (entitypolicy)
// and payments alone move what is paid. The server numbers an invoice when it
// is issued, from its type's series. A POS sale's invoice is written by the
// sale (through the CRUD port, without these hooks).

// invoiceLine is one line of an invoice. Discount is a fixed amount, or a
// percentage of the line when DiscountType is "percent".
type invoiceLine struct {
	ProductID    string               `json:"product_id"`
	VariantID    string               `json:"variant_id,omitempty"`
	ProductName  string               `json:"product_name,omitempty"`
	SKU          string               `json:"sku,omitempty"`
	Description  string               `json:"description,omitempty"`
	Quantity     float64              `json:"quantity"`
	UnitPrice    float64              `json:"unit_price"`
	Discount     float64              `json:"discount,omitempty"`
	DiscountType string               `json:"discount_type,omitempty"`
	Subtotal     float64              `json:"subtotal"`
	TaxAmount    float64              `json:"tax_amount"`
	Taxes        []docpricing.RuleTax `json:"taxes,omitempty"`
	// ChargedRate is the percent the line was taxed at, every rule together:
	// a product's own rate need not be any rule's.
	ChargedRate   float64 `json:"charged_rate,omitempty"`
	UnitOfMeasure string  `json:"unit_of_measure,omitempty"`
	packs.Fields
	WarehouseID string `json:"warehouse_id,omitempty"`
	CreditLine  *int   `json:"credited_invoice_line,omitempty"`
	// SalesOrderLine is the sales order line the line bills (orderbilling).
	SalesOrderLine *int `json:"sales_order_line,omitempty"`
	// TicketTypeID, AppointmentID and MembershipPeriodID name the event
	// admission, booking or membership period a sales invoice line bills
	// (sourcebilling).
	TicketTypeID       string `json:"ticket_type_id,omitempty"`
	AppointmentID      string `json:"appointment_id,omitempty"`
	MembershipPeriodID string `json:"membership_period_id,omitempty"`
	// Restock marks a sales credit note line whose goods came back.
	Restock bool `json:"restock,omitempty"`
	// NoStock marks a sales invoice line that bills a booking's cancellation
	// or no-show fee: its product names the tax, and nothing is handed over,
	// so nothing leaves stock and nothing of it can be restocked.
	NoStock bool `json:"no_stock,omitempty"`
	// SerialNumbers and Batches are the units a line of a tracked product ships
	// (sales) or takes back (a restocking credit note). Inventory checks them
	// when the document moves the stock.
	SerialNumbers []string                `json:"serial_numbers,omitempty"`
	Batches       []plugincaps.StockBatch `json:"batches,omitempty"`
	// LandedCost marks a supplier bill line without a product that charges a
	// landed cost (freight, duty) allocated into stock: it clears the
	// landed-cost account instead of being expensed.
	LandedCost bool `json:"landed_cost,omitempty"`
	// TaxRate is the tax rate the supplier's document charges on the line, 0
	// for none; nil taxes it by the company's rules.
	TaxRate *float64 `json:"tax_rate,omitempty"`
	// Where a supplier document's line without stock is booked (bill_coding.go):
	// an expense category or an account, or the fixed asset it buys, which is
	// the draft AssetID or a new one of AssetCategory. AccountName is stamped.
	AccountID       string `json:"account_id,omitempty"`
	AccountName     string `json:"account_name,omitempty"`
	ExpenseCategory string `json:"expense_category,omitempty"`
	FixedAsset      bool   `json:"fixed_asset,omitempty"`
	AssetCategory   string `json:"asset_category,omitempty"`
	AssetID         string `json:"asset_id,omitempty"`
	// CostCenterID books the line to its own cost center instead of the
	// document's.
	CostCenterID string `json:"cost_center_id,omitempty"`
}

// invoicePricedFields are the inputs to an invoice's price.
var invoicePricedFields = []string{"items", "discount", "currency", "invoice_type"}

var invoiceDerivedFields = []string{"subtotal", "tax", "total", "amount_paid", "balance_due", "payment_status", "invoice_number"}

var invoiceLockedAfterIssueFields = []string{
	"items", "discount", "currency", "invoice_type", "subtotal", "tax", "total",
	"amount_paid", "balance_due", "payment_status", "invoice_number",
	"customer_id", "supplier_id", "sales_order_id", "goods_receipt_id", "sale_id", "invoice_date", "issued_at", "due_at", "exchange_rate",
	"credited_invoice_id", "cost_center_id", salesperson.Field,
}

func invoiceLockedChanges(ctx context.Context, old, merged map[string]any, fields []string) []string {
	changed := entitypolicy.ChangedFields(old, merged, fields)
	if ctx.Value(invoiceSettlementKey{}) != true {
		return changed
	}
	out := changed[:0]
	for _, field := range changed {
		if field != "amount_paid" && field != "balance_due" && field != "payment_status" {
			out = append(out, field)
		}
	}
	return out
}

func invoiceKindOf(doc map[string]any) (invoicekind.Kind, error) {
	raw := strings.TrimSpace(conv.AsString(doc["invoice_type"]))
	if raw == "" {
		return invoicekind.Sales, nil
	}
	kind, ok := invoicekind.Parse(raw)
	if !ok {
		return 0, apperr.Validation(fmt.Sprintf("invoice_type must be %s, %s, %s or %s",
			invoicekind.TypeSales, invoicekind.TypeCreditNote, invoicekind.TypePurchase, invoicekind.TypePurchaseCreditNote))
	}
	return kind, nil
}

func invoiceStatusOf(doc map[string]any) string {
	if s := strings.ToLower(strings.TrimSpace(conv.AsString(doc["status"]))); s != "" {
		return s
	}
	return "draft"
}

func invoicePaymentState(status string) bool {
	return status == "paid" || status == "partially_paid"
}

// invoiceNormalizeCreate prices a new invoice and numbers it unless it is
// created a draft. Nothing is paid on a new invoice.
func (s *DefaultService) invoiceNormalizeCreate(ctx context.Context, data map[string]any) error {
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	if err := s.normalizeNewInvoice(ctx, data); err != nil {
		return err
	}
	storeInvoiceDecisions(data, decisions.List())
	return nil
}

func (s *DefaultService) normalizeNewInvoice(ctx context.Context, data map[string]any) error {
	if strings.TrimSpace(conv.AsString(data["sale_id"])) != "" {
		return apperr.Conflict("sale_id is set by POS checkout")
	}
	if conv.ToBool(data["is_opening"]) || conv.AsString(data["opening_balance_id"]) != "" {
		return errOpeningFieldsFixed
	}
	kind, err := invoiceKindOf(data)
	if err != nil {
		return err
	}
	data["invoice_type"] = invoicekind.Type(kind)
	status := invoiceStatusOf(data)
	data["status"] = status
	if invoicePaymentState(status) {
		return apperr.Conflict("invoice payment status is set through payment allocation")
	}
	delete(data, "invoice_number")
	if err := s.rejectOpenSalesOrderInvoice(ctx, data); err != nil {
		return err
	}
	if err := s.checkDocumentCurrency(ctx, data); err != nil {
		return err
	}
	// An invoice created with only its customer or supplier id (an import, a
	// workflow, the mobile app) still names the party on lists and prints.
	if err := s.stampPaymentPartyName(ctx, data); err != nil {
		return err
	}
	if err := s.invoiceCostCenter(ctx, data, kind); err != nil {
		return err
	}
	if err := s.checkInvoiceSalesperson(ctx, data, data, kind); err != nil {
		return err
	}
	if err := s.priceInvoice(ctx, data); err != nil {
		return err
	}
	if err := s.applySalesInvoiceTerms(ctx, data, kind); err != nil {
		return err
	}
	data["amount_paid"], data["balance_due"], data["payment_status"] = 0.0, data["total"], "unpaid"
	if data["status"] == "draft" {
		delete(data, "invoice_number")
		return nil
	}
	if !invoiceStatusPostable(status) {
		return s.numberInvoice(ctx, data, kind)
	}
	if isSupplierBill(data) {
		if conv.AsString(data["id"]) == "" {
			data["id"] = uuid.New().String()
		}
		routed, err := s.routeBillApproval(ctx, conv.AsString(data["id"]), data)
		if err != nil {
			return err
		}
		if routed {
			data["status"] = "draft"
			return nil
		}
	}
	return s.issueInvoice(context.WithValue(ctx, newInvoiceKey{}, true), data, kind)
}

// invoiceNormalizeUpdate reprices a draft whose lines change or that leaves
// draft, and numbers it when it does. Issued invoices are not repriced (their
// lines are fixed; payments update what is paid).
func (s *DefaultService) invoiceNormalizeUpdate(ctx context.Context, id string, patch map[string]any) error {
	touches := false
	for _, f := range invoicePricedFields {
		if _, ok := patch[f]; ok {
			touches = true
		}
	}
	_, statusChange := patch["status"]
	_, linked := patch["sales_order_id"]
	_, opening := patch["is_opening"]
	_, openingSet := patch["opening_balance_id"]
	needsReview := touches || statusChange || linked || opening || openingSet
	if !needsReview {
		for _, f := range invoiceLockedAfterIssueFields {
			if _, ok := patch[f]; ok {
				needsReview = true
				break
			}
		}
	}
	if !needsReview {
		return nil
	}
	stored, err := s.lockInvoiceForWrite(ctx, id)
	if err != nil {
		return err
	}
	if stored == nil {
		return apperr.NotFound("Invoice", id)
	}
	// Another supplier may charge tax where this one does not, and another
	// customer may be exempt from it.
	touches = touches || len(entitypolicy.ChangedFields(stored, patch, []string{"supplier_id", "customer_id"})) > 0
	if invoiceStatusOf(stored) == "draft" {
		if err := s.restampInvoiceCustomer(ctx, stored, patch); err != nil {
			return err
		}
	}
	merged := make(map[string]any, len(stored)+len(patch))
	for k, v := range stored {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	if len(entitypolicy.ChangedFields(stored, patch, []string{"sale_id"})) > 0 {
		return apperr.Conflict("sale_id is set by POS checkout")
	}
	if len(entitypolicy.ChangedFields(stored, patch, []string{"is_opening", "opening_balance_id"})) > 0 {
		return errOpeningFieldsFixed
	}
	if statusChange && ctx.Value(invoiceSettlementKey{}) != true {
		status, oldStatus := invoiceStatusOf(merged), invoiceStatusOf(stored)
		leavingPaid := invoicePaymentState(oldStatus) && status != "voided" && status != "cancelled"
		if status != oldStatus && (invoicePaymentState(status) || leavingPaid) {
			return apperr.Conflict("invoice payment status is set through payment allocation")
		}
	}
	if linked {
		if err := s.rejectOpenSalesOrderInvoice(ctx, merged); err != nil {
			return err
		}
	}
	if invoiceStatusOf(stored) != "draft" {
		if changed := invoiceLockedChanges(ctx, stored, merged, invoiceLockedAfterIssueFields); len(changed) > 0 {
			return apperr.Conflict("issued invoice fields are fixed: " + strings.Join(changed, ", "))
		}
		return nil
	}
	if invoiceIsPOSSale(stored) {
		return nil
	}
	if changed := entitypolicy.ChangedFields(stored, patch, []string{"invoice_number"}); len(changed) > 0 {
		return apperr.Conflict("invoice_number is set when the invoice is issued")
	}
	if !touches && !statusChange && !linked {
		if changed := entitypolicy.ChangedFields(stored, patch, invoiceDerivedFields); len(changed) > 0 {
			return apperr.Conflict("invoice totals and payments are calculated by the server")
		}
	}
	// What issuing fixes (the supplier, dates and rate as well as the lines)
	// stays as the approvers were shown it while the bill waits for them.
	fixed := len(entitypolicy.ChangedFields(stored, patch, invoiceLockedAfterIssueFields)) > 0
	if err := s.guardPendingBill(ctx, id, stored, merged, touches || linked || fixed); err != nil {
		return err
	}
	if v, ok := patch["cost_center_id"]; ok && strings.TrimSpace(conv.AsString(v)) == "" {
		patch["cost_center_id"], merged["cost_center_id"] = nil, nil
	}
	if err := s.checkCostCenters(ctx, conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), conv.AsString(patch["cost_center_id"])); err != nil {
		return err
	}
	kind, err := invoiceKindOf(merged)
	if err != nil {
		return err
	}
	if err := s.checkInvoiceSalesperson(ctx, merged, patch, kind); err != nil {
		return err
	}
	if !touches && !statusChange && !linked {
		return nil
	}
	if _, ok := patch["currency"]; ok && !strings.EqualFold(conv.AsString(patch["currency"]), conv.AsString(stored["currency"])) {
		if err := s.checkDocumentCurrency(ctx, merged); err != nil {
			return err
		}
	}
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	if err := s.priceInvoice(ctx, merged); err != nil {
		return err
	}
	if err := s.reviseInvoiceTerms(ctx, merged, kind); err != nil {
		return err
	}
	merged["invoice_type"] = invoicekind.Type(kind)
	merged["amount_paid"], merged["balance_due"], merged["payment_status"] = 0.0, merged["total"], "unpaid"
	if statusChange && invoiceStatusPostable(invoiceStatusOf(merged)) {
		routed, err := s.routeBillApproval(ctx, id, merged)
		if err != nil {
			return err
		}
		if routed {
			merged["status"], patch["status"] = "draft", "draft"
		}
	}
	if statusChange && invoiceStatusOf(merged) != "draft" {
		// A cancelled draft is numbered, not issued: it needs no lines or total.
		leaveDraft := s.numberInvoice
		if invoiceStatusPostable(invoiceStatusOf(merged)) {
			leaveDraft = s.issueInvoice
		}
		if err := leaveDraft(ctx, merged, kind); err != nil {
			return err
		}
		patch["invoice_number"] = merged["invoice_number"]
	}
	storeInvoiceDecisions(merged, decisions.List())
	if len(entitypolicy.ChangedFields(stored, merged, []string{"raw_payload"})) > 0 {
		patch["raw_payload"] = merged["raw_payload"]
	}
	for _, k := range []string{"invoice_type", "items", "subtotal", "tax", "total", "amount_paid", "balance_due", "payment_status", "invoice_date", "issued_at", "due_at", "payment_terms", "cost_center_id"} {
		if v, ok := merged[k]; ok {
			patch[k] = v
		}
	}
	return nil
}

// restampInvoiceCustomer names a draft's new customer, and drops the contact
// details it copied from the one it had, unless the change brings its own.
func (s *DefaultService) restampInvoiceCustomer(ctx context.Context, stored, patch map[string]any) error {
	if len(entitypolicy.ChangedFields(stored, patch, []string{"customer_id"})) == 0 {
		return nil
	}
	for _, field := range []string{"customer_name", "customer_email", "customer_phone", "customer_address"} {
		if _, given := patch[field]; !given && stored[field] != nil {
			patch[field] = nil
		}
	}
	return s.stampPaymentPartyName(ctx, patch)
}

// priceInvoice derives an invoice's line and header amounts from its lines
// and header discount, in the invoice currency (the company's when it names
// none). A sales invoice or credit note follows the company's
// prices_include_tax setting and charges a tax-exempt customer no tax;
// supplier prices on a bill follow the "supplier prices include tax" tax
// setting (before tax by default), and a supplier that charges no tax adds none.
func (s *DefaultService) priceInvoice(ctx context.Context, doc map[string]any) error {
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(doc["tenant_id"]), conv.AsString(doc["company_id"]))
	if err != nil {
		return err
	}
	kind, err := invoiceKindOf(doc)
	if err != nil {
		return err
	}
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), resolved.CompanyID, conv.AsString(doc["currency"]))
	if err != nil {
		return err
	}
	if kind.IsPurchase() {
		pricing.Channel = plugincaps.TaxChannelPurchase
		if pricing.PricesIncludeTax, err = taxsettings.PurchasePricesIncludeTax(ctx, s.Repo(), resolved.CompanyID); err != nil {
			return err
		}
		if basis, stated := billPricesIncludeTax(doc); stated {
			pricing.PricesIncludeTax = basis
		}
		if pricing.TaxExempt, err = docpricing.SupplierTaxExempt(ctx, s.Repo(), conv.AsString(doc["supplier_id"])); err != nil {
			return err
		}
	} else if pricing.TaxExempt, err = docpricing.CustomerTaxExempt(ctx, s.Repo(), conv.AsString(doc["customer_id"])); err != nil {
		return err
	}
	var lines []invoiceLine
	if raw := doc["items"]; raw != nil {
		items := conv.ExtractItems(raw)
		if items == nil {
			return apperr.Validation("items must be a list of lines")
		}
		if err := itemunits.UnpackLines(ctx, s.Repo(), items); err != nil {
			return err
		}
		if err := itemunits.PriceLines(items); err != nil {
			return err
		}
		if conv.ToStruct(items, &lines) != nil {
			return apperr.Validation("items must be a list of lines")
		}
	}
	for i := range lines {
		lines[i].ProductID = strings.TrimSpace(lines[i].ProductID)
	}
	creditedID := strings.TrimSpace(conv.AsString(doc["credited_invoice_id"]))
	if !kind.IsCredit() || creditedID == "" {
		for i := range lines {
			lines[i].CreditLine = nil
		}
	}
	if err := s.codeBillLines(ctx, resolved, kind, creditedID, doc["items"], lines); err != nil {
		return err
	}
	inputs := make([]docpricing.Line, len(lines))
	for i, l := range lines {
		if kind != invoicekind.Sales || strings.TrimSpace(conv.AsString(doc["sales_order_id"])) == "" {
			lines[i].SalesOrderLine = nil
		}
		lines[i].TicketTypeID = strings.TrimSpace(l.TicketTypeID)
		lines[i].AppointmentID = strings.TrimSpace(l.AppointmentID)
		lines[i].MembershipPeriodID = strings.TrimSpace(l.MembershipPeriodID)
		if kind != invoicekind.Sales && kind != invoicekind.SalesCredit {
			lines[i].TicketTypeID, lines[i].AppointmentID, lines[i].MembershipPeriodID = "", "", ""
			lines[i].SerialNumbers, lines[i].Batches = nil, nil
		}
		if countSet(lines[i].TicketTypeID, lines[i].AppointmentID, lines[i].MembershipPeriodID) > 1 {
			return apperr.Validation("a line bills an event ticket, a booking or a membership, not more than one")
		}
		if kind != invoicekind.Sales {
			lines[i].NoStock = false
		}
		if lines[i].NoStock && lines[i].AppointmentID == "" {
			return apperr.Validation("only a line that bills a booking's fee can leave its goods in stock")
		}
		if lines[i].ProductID == "" && strings.TrimSpace(l.Description+l.ProductName) == "" {
			return apperr.Validation("each line needs a product or a description")
		}
		if lines[i].LandedCost && (!kind.IsPurchase() || lines[i].ProductID != "") {
			return apperr.Validation("only a supplier bill line without a product can be a landed cost")
		}
		inputs[i] = docpricing.Line{
			ProductID: lines[i].ProductID, VariantID: l.VariantID,
			Quantity: l.Quantity, UnitPrice: l.UnitPrice, Discount: l.Discount, DiscountType: l.DiscountType,
			TaxRate: lines[i].TaxRate,
		}
		inputs[i].PackQuantity, inputs[i].PackPrice = l.Terms()
	}
	discount := 0.0
	if raw := doc["discount"]; raw != nil {
		var valid bool
		discount, valid = conv.AsFloat64(raw)
		if !valid {
			return apperr.Validation("discount must be a finite number")
		}
		doc["discount"] = discount
	}
	taxer := docpricing.Taxer(s.invoiceTaxer)
	// Fulfilling an existing sales order (including collecting a layaway) must
	// still price lines whose product or bundle was archived after commitment.
	if kind == invoicekind.Sales && strings.TrimSpace(conv.AsString(doc["sales_order_id"])) != "" {
		taxer = docpricing.CatalogTaxerWithArchived(s.catalog, s.taxCalc)
	}
	if kind.IsCredit() {
		carried, err := s.creditedLineTaxes(ctx, resolved.TenantID, resolved.CompanyID, doc, lines)
		if err != nil {
			return err
		}
		if carried != nil {
			taxer = carriedTaxer(taxer, carried, pricing.TaxExempt)
			pricing.TaxExempt = false
		}
	}
	priced, err := docpricing.Price(ctx, inputs, discount, pricing, taxer)
	if err != nil {
		return err
	}
	for i := range lines {
		lines[i].DiscountType = priced.Lines[i].DiscountType
		lines[i].Subtotal = priced.Lines[i].Subtotal
		lines[i].TaxAmount = priced.Lines[i].Tax
		lines[i].Taxes, lines[i].ChargedRate = priced.Lines[i].Taxes, priced.Lines[i].Rate
		if lines[i].FixedAsset && lines[i].Subtotal <= 0 {
			return billLineError(i, "a fixed asset needs a cost")
		}
	}
	rows, err := conv.ToMaps(lines)
	if err != nil {
		return err
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	doc["items"], doc["subtotal"], doc["tax"], doc["total"] = rows, priced.Subtotal, priced.Tax, priced.Total
	return nil
}

// invoiceTaxer taxes invoice lines with the tax engine over the catalog's
// tax settings.
func (s *DefaultService) invoiceTaxer(ctx context.Context, lines []docpricing.Line, nets []float64, pricesIncludeTax bool) ([]plugincaps.LineTax, error) {
	return docpricing.CatalogTaxer(s.catalog, s.taxCalc)(ctx, lines, nets, pricesIncludeTax)
}

// billPricesIncludeTax is the pricing basis a bill states for itself
// (raw_payload.prices_include_tax), over the company's setting: a quick
// receipt's draft bill is priced at stock costs, which exclude tax.
func billPricesIncludeTax(doc map[string]any) (bool, bool) {
	basis, ok := invoicePayload(doc)["prices_include_tax"].(bool)
	return basis, ok
}

func countSet(values ...string) int {
	n := 0
	for _, v := range values {
		if v != "" {
			n++
		}
	}
	return n
}
