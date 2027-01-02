package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Customer sales documents: a quotation is drafted, sent and accepted, then
// converted into a sales order (convertQuotation); a sales order is confirmed
// and processed, and fulfilled only by invoiceSalesOrder, which issues the
// invoice and then marks the order invoiced. Both carry their lines on the
// document; the server prices the lines' totals and the header totals and
// numbers the documents. Prices are tax-exclusive: each line's tax is the tax
// engine's, as at checkout.
const (
	entitySalesOrder = "SalesOrder"
	entityQuotation  = "Quotation"

	quotationDraft     = "draft"
	quotationAccepted  = "accepted"
	quotationConverted = "converted"

	salesOrderPending   = "pending"
	salesOrderCancelled = "cancelled"
	// salesOrderPendingApproval is an order whose confirmation waits for its
	// approval request (salesOrderConfirmGate).
	salesOrderPendingApproval = "pending_approval"
)

// salesDocument names what differs between the two documents.
type salesDocument struct {
	entity      string
	numberField string
	series      string
	prefix      string
	// initial is a new document's status; editable are the statuses whose
	// lines and prices can still change; next lists the statuses an update
	// may move each status to (a quotation is converted only by
	// convertQuotation; a sales order is invoiced only by invoiceSalesOrder).
	initial  string
	editable map[string]bool
	next     map[string][]string
	// statusEvents are published when a status update (or convertQuotation)
	// moves the document to the status.
	statusEvents map[string]events.Type
}

var (
	salesOrderDocument = salesDocument{
		entity: entitySalesOrder, numberField: "order_number", series: "sales_order", prefix: "SO",
		initial: salesOrderPending, editable: map[string]bool{salesOrderPending: true},
		next: map[string][]string{
			"pending":          {"confirmed", "cancelled"},
			"pending_approval": {"cancelled"},
			"confirmed":        {"processing", "cancelled"},
			"processing":       {"cancelled"},
		},
		statusEvents: map[string]events.Type{
			"confirmed": events.SalesOrderConfirmed,
			"cancelled": events.SalesOrderCancelled,
		},
	}
	quotationDocument = salesDocument{
		entity: entityQuotation, numberField: "quotation_number", series: "quotation", prefix: "QT",
		initial: quotationDraft, editable: map[string]bool{quotationDraft: true},
		next: map[string][]string{
			"draft":    {"sent", "cancelled"},
			"sent":     {"accepted", "rejected", "expired", "cancelled"},
			"accepted": {"cancelled"},
		},
		statusEvents: map[string]events.Type{
			"sent":      events.QuotationSent,
			"accepted":  events.QuotationAccepted,
			"rejected":  events.QuotationRejected,
			"converted": events.QuotationConverted,
			"expired":   events.QuotationExpired,
		},
	}
)

func (d salesDocument) label() string {
	if d.entity == entitySalesOrder {
		return "sales order"
	}
	return "quotation"
}

func (d salesDocument) checkTransition(from, to string) error {
	if from == to {
		return nil
	}
	if slices.Contains(d.next[from], to) {
		return nil
	}
	if from == salesOrderPendingApproval {
		return apperr.Conflict("This sales order is waiting for approval. Its approvers decide it in the Approvals inbox.")
	}
	return apperr.Validation(fmt.Sprintf("a %s %s cannot become %s", from, d.label(), to))
}

// numberPrefix is the company's prefix for the document's numbers
// (Settings > Sales & CRM), QT and SO by default.
func (d salesDocument) numberPrefix(settings salessettings.Settings) string {
	switch d.entity {
	case entityQuotation:
		return settings.QuotationPrefix
	case entitySalesOrder:
		return settings.SalesOrderPrefix
	}
	return d.prefix
}

// salesDocumentPricedFields are frozen once the document leaves its editable
// statuses; subtotal, tax_amount and total are always derived.
var salesDocumentPricedFields = []string{"customer_id", "items", "discount_amount", "currency"}

// salesDocumentHooks keep quotations and sales orders consistent.
type salesDocumentHooks struct {
	deps    pluginkit.ServiceDeps
	doc     salesDocument
	catalog plugincaps.CatalogLookupPort
	taxer   docpricing.Taxer
	// confirm decides a sales order's confirmation (salesOrderConfirmGate);
	// nil for quotations.
	confirm func(ctx context.Context, stored, patch map[string]any) error
	// beforeSend decides whether a quotation may go to the customer
	// (refuseQuotationPrices); nil for sales orders.
	beforeSend func(ctx context.Context, quote map[string]any) error
	// stock holds and frees a sales order's stock as its status moves
	// (salesOrderStockMove); nil for quotations.
	stock func(ctx context.Context, order, patch map[string]any, from, to string) error
	// listPrice is what the till would charge the document's customer for a
	// line (salesDocumentListPrice); a line sent without a price takes it.
	listPrice func(ctx context.Context, doc map[string]any, productID, variantID string, quantity float64) (float64, error)
}

func (h salesDocumentHooks) port() plugincaps.CRUDPort {
	return h.deps.CRUD
}

// price checks the document's lines against the catalog (checkSalesDocumentLines)
// and prices it in its currency (the company's when it names none) under the
// company's prices_include_tax setting, with no tax for a tax-exempt customer.
func (h salesDocumentHooks) price(ctx context.Context, companyID string, doc map[string]any) error {
	clearFulfilment(doc)
	if h.listPrice != nil {
		ctx = withPricingRequestCache(ctx)
	}
	if err := checkSalesDocumentLines(ctx, h.catalog, doc); err != nil {
		return err
	}
	lines := conv.ExtractItems(doc["items"])
	if err := itemunits.UnpackLines(ctx, h.port(), lines); err != nil {
		return err
	}
	if lines != nil {
		doc["items"] = lines
	}
	if err := h.fillListPrices(ctx, doc); err != nil {
		return err
	}
	if err := itemunits.PriceLines(lines); err != nil {
		return err
	}
	pricing, err := docpricing.CompanyPricing(
		ctx,
		companyCachingCRUD{h.port()},
		companyID,
		conv.AsString(doc["currency"]),
	)
	if err != nil {
		return err
	}
	if pricing.TaxExempt, err = docpricing.CustomerTaxExempt(ctx, h.port(), conv.AsString(doc["customer_id"])); err != nil {
		return err
	}
	return priceSalesDocument(ctx, doc, pricing, h.taxer)
}

// fillListPrices gives a product line sent without a unit price the price
// the till would charge the customer (price list, quantity break), instead
// of pricing it at zero. A price that is sent, zero included, is kept: the
// order's confirmation checks it against the minimum price and discount limit.
func (h salesDocumentHooks) fillListPrices(ctx context.Context, doc map[string]any) error {
	if h.listPrice == nil {
		return nil
	}
	items := conv.ExtractItems(doc["items"])
	changed := false
	for _, item := range items {
		line, ok := item.(map[string]any)
		if !ok || line["unit_price"] != nil || line[packs.FieldPrice] != nil {
			continue
		}
		productID := strings.TrimSpace(conv.AsString(line["product_id"]))
		if productID == "" {
			continue
		}
		quantity := conv.ToFloat64(line["quantity"])
		if quantity <= 0 {
			quantity = 1
		}
		variantID := strings.TrimSpace(conv.AsString(conv.FirstNonNil(line["product_variant_id"], line["variant_id"])))
		price, err := h.listPrice(ctx, doc, productID, variantID, quantity)
		if err != nil {
			return err
		}
		line["unit_price"] = price
		changed = true
	}
	if changed {
		doc["items"] = items
	}
	return nil
}

func (h salesDocumentHooks) normalizeCreate(ctx context.Context, data map[string]any) error {
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(data["tenant_id"]), conv.AsString(data["company_id"]))
	if err != nil {
		return err
	}
	name, err := salesDocumentCustomerName(ctx, h.port(), strings.TrimSpace(conv.AsString(data["customer_id"])), resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	data["customer_name"] = name
	if err := h.checkReferences(ctx, resolved.TenantID, resolved.CompanyID, nil, data); err != nil {
		return err
	}
	if err := h.price(ctx, resolved.CompanyID, data); err != nil {
		return err
	}
	if err := h.normalizeDepositAsk(ctx, resolved.CompanyID, data); err != nil {
		return err
	}
	if h.doc.entity == entitySalesOrder {
		data[fieldPaymentStatus] = "unpaid"
	}
	data["status"] = h.doc.initial
	if h.doc.entity == entitySalesOrder && conv.AsString(data["order_date"]) == "" {
		data["order_date"] = time.Now()
	}
	settings, err := salessettings.Load(ctx, h.port(), resolved.CompanyID)
	if err != nil {
		return err
	}
	if h.doc.entity == entityQuotation {
		if err := h.applyQuotationDefaults(ctx, resolved.CompanyID, settings, data, time.Now()); err != nil {
			return err
		}
	}
	// Documents are numbered by the server, from the company's series.
	data[h.doc.numberField], err = nextSalesDocumentNumber(ctx, h.deps, resolved.TenantID, resolved.CompanyID, h.doc, h.doc.numberPrefix(settings))
	return err
}

// applyQuotationDefaults gives a new quotation that does not say its
// valid-until date the company's validity (today in the company's timezone
// plus N days; 0 leaves it open-ended), and one that does not say its terms
// the company's standard terms. A form that sends them empty (the user
// cleared them) keeps them empty.
func (h salesDocumentHooks) applyQuotationDefaults(ctx context.Context, companyID string, settings salessettings.Settings, data map[string]any, now time.Time) error {
	if _, given := data["terms"]; !given && settings.QuotationTerms != "" {
		data["terms"] = settings.QuotationTerms
	}
	if _, given := data["valid_until"]; given || settings.QuotationValidityDays <= 0 {
		return nil
	}
	loc := time.UTC
	if company, err := h.port().Get(ctx, "Company", companyID); err != nil && !apperr.IsNotFound(err) {
		return err
	} else if tz := strings.TrimSpace(conv.AsString(company["timezone"])); tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	data["valid_until"] = now.In(loc).AddDate(0, 0, settings.QuotationValidityDays).Format("2006-01-02")
	return nil
}

// normalizeUpdate moves the status only along the document's lifecycle,
// refuses price changes once the document left its editable statuses, and
// re-derives the totals whenever the patch touches them.
func (h salesDocumentHooks) normalizeUpdate(ctx context.Context, id string, patch map[string]any) error {
	delete(patch, "customer_name")
	delete(patch, "subtotal")
	delete(patch, "tax_amount")
	delete(patch, "total")
	_, statusChange := patch["status"]
	termsField := "terms_and_conditions"
	if h.doc.entity == entityQuotation {
		termsField = "terms"
	}
	_, termsChange := patch[termsField]
	touches := anyKey(patch, salesDocumentPricedFields)
	references := anyKey(patch, h.doc.referenceFields())
	depositAsk := anyKey(patch, depositAskFields)
	if !touches && !statusChange && !termsChange && !references && !depositAsk {
		return nil
	}
	// Locked, as convertQuotation and invoiceSalesOrder lock it: a status
	// read without the lock could still cancel a document they just moved on.
	locked, _, err := h.port().ListForUpdate(ctx, h.doc.entity, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return err
	}
	if len(locked) == 0 {
		return apperr.NotFound(h.doc.entity, id)
	}
	stored := locked[0]
	current := conv.AsString(stored["status"])
	if err := h.normalizeDepositAsk(ctx, conv.AsString(stored["company_id"]), patch); err != nil {
		return err
	}
	if err := h.checkReferences(ctx, conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), stored, patch); err != nil {
		return err
	}
	if termsChange && !h.doc.editable[current] {
		if len(entitypolicy.ChangedFields(stored, patch, []string{termsField})) > 0 {
			return apperr.Validation(fmt.Sprintf("the %s is %s; its terms can no longer change", h.doc.label(), current))
		}
		delete(patch, termsField)
	}
	target := strings.TrimSpace(conv.AsString(patch["status"]))
	gate := func(order map[string]any) error {
		switch {
		case target == current:
		case h.doc.entity == entityQuotation && (target == "sent" || target == quotationAccepted):
			if validUntil, changed := patch["valid_until"]; changed && target == "sent" {
				order = maps.Clone(order)
				order["valid_until"] = validUntil
			}
			if err := checkQuotationReady(ctx, h.port(), order, h.deps.Now(ctx)); err != nil || target != "sent" || h.beforeSend == nil {
				return err
			}
			return h.beforeSend(ctx, order)
		case h.doc.entity == entitySalesOrder && target == salesOrderConfirmed:
			if len(conv.ExtractItems(order["items"])) == 0 {
				return apperr.Validation("add the sales order's lines before confirming it")
			}
			if h.confirm != nil {
				return h.confirm(ctx, order, patch)
			}
		case target == salesOrderCancelled:
			if err := h.refuseWithDeposits(ctx, order, h.depositHeldMessage()); err != nil {
				return err
			}
			if h.doc.entity == entitySalesOrder {
				return refuseCancellingAFulfilledOrder(ctx, h.port(), order)
			}
		}
		return nil
	}
	if statusChange && h.stock != nil && target != current {
		next := gate
		gate = func(order map[string]any) error {
			if err := next(order); err != nil {
				return err
			}
			// The gate may route the order to approval instead.
			return h.stock(ctx, order, patch, current, strings.TrimSpace(conv.AsString(patch["status"])))
		}
	}
	if statusChange {
		if err := h.doc.checkTransition(current, target); err != nil {
			return err
		}
		if h.confirm != nil && target != current && current == salesOrderPendingApproval {
			if err := route.CancelPendingApprovalWorkflow(ctx, h.port(), approvalchain.RecordSalesOrder, id); err != nil {
				return err
			}
		}
		patch["status"] = target
	}
	if !touches {
		return gate(stored)
	}
	if !h.doc.editable[current] {
		// A client that sends the stored document back with, say, a new note
		// changes no priced field: those are dropped, not refused.
		if len(entitypolicy.ChangedFields(stored, patch, salesDocumentPricedFields)) > 0 {
			return apperr.Validation(fmt.Sprintf("the %s is %s; its lines and prices can no longer change", h.doc.label(), current))
		}
		for _, f := range salesDocumentPricedFields {
			delete(patch, f)
		}
		return gate(stored)
	}
	if customerID, ok := patch["customer_id"]; ok {
		name, err := salesDocumentCustomerName(ctx, h.port(), strings.TrimSpace(conv.AsString(customerID)), conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]))
		if err != nil {
			return err
		}
		patch["customer_name"] = name
		if strings.TrimSpace(conv.AsString(customerID)) != conv.AsString(stored["customer_id"]) {
			if err := h.refuseWithDeposits(ctx, stored, "A deposit of this customer is held for the "+h.doc.label()+". Refund it before you change the customer."); err != nil {
				return err
			}
		}
	}
	merged := make(map[string]any, len(stored)+len(patch))
	for k, v := range stored {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	if err := h.price(ctx, conv.AsString(stored["company_id"]), merged); err != nil {
		return err
	}
	patch["items"], patch["subtotal"], patch["tax_amount"], patch["total"] = merged["items"], merged["subtotal"], merged["tax_amount"], merged["total"]
	return gate(merged)
}

func checkQuotationReady(ctx context.Context, port plugincaps.CRUDPort, quote map[string]any, now time.Time) error {
	if len(conv.ExtractItems(quote["items"])) == 0 {
		return apperr.Validation("add the quotation's lines before sending or accepting it")
	}
	validUntil := conv.ToTime(quote["valid_until"])
	if validUntil.IsZero() {
		return nil
	}
	company, err := port.Get(ctx, "Company", conv.AsString(quote["company_id"]))
	if err != nil {
		return err
	}
	if quotationPastValidity(validUntil, conv.AsString(company["timezone"]), now) {
		return apperr.Conflict("the quotation's validity period has ended")
	}
	return nil
}

// beforeDelete keeps documents that left their editable statuses: they are
// cancelled, not deleted.
func (h salesDocumentHooks) beforeDelete(ctx context.Context, id string) error {
	locked, _, err := h.port().ListForUpdate(ctx, h.doc.entity, map[string]any{"id": id}, 1, 0)
	if err != nil || len(locked) == 0 {
		return err
	}
	stored := locked[0]
	if !h.doc.editable[conv.AsString(stored["status"])] {
		return apperr.Validation(fmt.Sprintf("only a %s %s can be deleted; this one is %s", h.doc.initial, h.doc.label(), conv.AsString(stored["status"])))
	}
	// Its quotation stays converted and points at it: deleting it would
	// leave the quotation linked to nothing, with no way back.
	if h.doc.entity == entitySalesOrder && strings.TrimSpace(conv.AsString(stored["quotation_id"])) != "" {
		return apperr.Validation("this sales order was converted from a quotation; cancel it instead of deleting it")
	}
	return h.refuseWithDeposits(ctx, stored, "A deposit is held for this "+h.doc.label()+". Refund it or keep it before you delete it.")
}

// nextSalesDocumentNumber allocates the document's number, e.g. QT-000042.
func nextSalesDocumentNumber(ctx context.Context, deps pluginkit.ServiceDeps, tenantID, companyID string, doc salesDocument, prefix string) (string, error) {
	n, err := nextDocumentNumber(ctx, deps.DB, tenantID, companyID, doc.series)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = doc.prefix
	}
	return docnumber.Format(prefix, n), nil
}

// NewSalesDocumentServices builds the quotation and sales order services.
func NewSalesDocumentServices(
	deps pluginkit.ServiceDeps,
	catalog plugincaps.CatalogLookupPort,
	tax plugincaps.TaxCalculationPort,
	sendQuotation func(ctx context.Context, quote map[string]any) error,
	confirmOrder func(ctx context.Context, stored, patch map[string]any) error,
	orderStock func(ctx context.Context, order, patch map[string]any, from, to string) error,
	listPrice func(ctx context.Context, doc map[string]any, productID, variantID string, quantity float64) (float64, error),
) (quotations, orders *crud.CompositeService) {
	build := func(
		doc salesDocument,
		beforeSend func(context.Context, map[string]any) error,
		confirm func(context.Context, map[string]any, map[string]any) error,
		stock func(context.Context, map[string]any, map[string]any, string, string) error,
	) *crud.CompositeService {
		h := salesDocumentHooks{deps: deps, doc: doc, catalog: catalog, taxer: docpricing.CatalogTaxer(catalog, tax), beforeSend: beforeSend, confirm: confirm, stock: stock, listPrice: listPrice}
		cfg := crud.EntityConfigFor(doc.entity, "sales")
		cfg.NormalizeCreate = h.normalizeCreate
		cfg.NormalizeUpdate = h.normalizeUpdate
		cfg.BeforeDelete = h.beforeDelete
		cfg.StatusEvents = doc.statusEvents
		return crud.NewCompositeServiceFromDeps(cfg, deps)
	}
	return build(quotationDocument, sendQuotation, nil, nil), build(salesOrderDocument, nil, confirmOrder, orderStock)
}
