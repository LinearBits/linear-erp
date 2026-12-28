package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/postal"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// documentKind is how a category's document is read: its entity (and the
// permission to view it), the fields its context takes, where its lines and
// its party are.
type documentKind struct {
	category, entity, resource string
	title                      func(doc map[string]any) string
	partyLabel                 string
	// fields maps each context field to the document's fields, first set wins.
	fields map[string][]string
	// dueLabel names the second date (due, valid until, delivery, expected).
	dueLabel string
	// linesEntity/linesKey: lines in their own entity (by foreign key), else
	// in the document's "items" array.
	linesEntity, linesKey string
	// netSubtotal: the stored subtotal is after the header discount (the
	// server's document pricing); the printout's subtotal is before it.
	netSubtotal bool
}

var documentKinds = map[string]documentKind{
	types.CategoryInvoice: {
		category: types.CategoryInvoice, entity: "Invoice", resource: "invoice", partyLabel: "Bill to", dueLabel: "Due",
		title: func(doc map[string]any) string {
			switch invoicekind.Classify(conv.AsString(doc["invoice_type"])) {
			case invoicekind.SalesCredit:
				return "Credit note"
			case invoicekind.Purchase:
				return "Bill"
			case invoicekind.PurchaseCredit:
				return "Supplier credit note"
			}
			return "Invoice"
		},
		fields: map[string][]string{
			"number": {"invoice_number"}, "date": {"invoice_date", "created_at"}, "due_date": {"due_at"},
			"subtotal": {"subtotal"}, "discount": {"discount"}, "tax": {"tax"}, "total": {"total"},
			"amount_paid": {"amount_paid"}, "balance_due": {"balance_due"}, "reference": {"reference", "supplier_invoice_ref"},
			"payment_terms": {"payment_terms"}, "notes": {"notes"}, "terms": {"terms"},
		},
		netSubtotal: true,
	},
	types.CategoryQuotation: {
		category: types.CategoryQuotation, entity: "Quotation", resource: "quotation", partyLabel: "Quotation for", dueLabel: "Valid until",
		title: func(map[string]any) string { return "Quotation" },
		fields: map[string][]string{
			"number": {"quotation_number"}, "date": {"created_at"}, "due_date": {"valid_until"},
			"subtotal": {"subtotal"}, "discount": {"discount_amount"}, "tax": {"tax_amount"}, "total": {"total"},
			"notes": {"notes"}, "terms": {"terms"},
		},
		netSubtotal: true,
	},
	types.CategorySalesOrder: {
		category: types.CategorySalesOrder, entity: "SalesOrder", resource: "salesorder", partyLabel: "Customer", dueLabel: "Delivery",
		title: func(map[string]any) string { return "Sales order" },
		fields: map[string][]string{
			"number": {"order_number"}, "date": {"order_date", "ordered_at", "created_at"}, "due_date": {"delivery_date"},
			"subtotal": {"subtotal"}, "discount": {"discount_amount"}, "tax": {"tax_amount"}, "total": {"total"},
			"payment_terms": {"payment_terms"}, "notes": {"notes"}, "terms": {"terms_and_conditions"},
		},
		netSubtotal: true,
	},
	types.CategoryPurchaseOrder: {
		category: types.CategoryPurchaseOrder, entity: "PurchaseOrder", resource: "purchaseorder", partyLabel: "Supplier", dueLabel: "Expected",
		title: func(map[string]any) string { return "Purchase order" },
		fields: map[string][]string{
			"number": {"order_number"}, "date": {"issued_at", "created_at"}, "due_date": {"expected_at"},
			"subtotal": {"subtotal"}, "discount": {"discount_total"}, "tax": {"tax_total"}, "total": {"total"},
			"payment_terms": {"payment_terms"}, "notes": {"notes"},
		},
		linesEntity: "PurchaseOrderItem", linesKey: "purchase_order_id",
		// A purchase order's subtotal is stored after its order discount.
		netSubtotal: true,
	},
}

// documentContext reads the document (which the caller must be allowed to
// view) and builds what a template sees: company, document, party, lines.
func (s *serviceImpl) documentContext(ctx context.Context, kind documentKind, id string) (map[string]any, error) {
	authz := s.authz()
	if err := authz.CheckPermission(ctx, kind.resource, plugincaps.ActionView); err != nil {
		return nil, err
	}
	port := s.crudPort()
	scope := tenant.FromContext(ctx)
	doc, err := port.Get(ctx, kind.entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if doc == nil || conv.AsString(doc["company_id"]) != scope.CompanyID || !authz.PassesDataScope(ctx, kind.entity, doc) {
		return nil, apperr.NotFound(kind.entity, id)
	}
	// The printout shows what the caller's role may read of the document, as
	// the document's own view does.
	doc = authz.StripReadRestrictedFields(ctx, kind.entity, doc)
	company, err := port.Get(ctx, "Company", scope.CompanyID)
	if err != nil {
		return nil, err
	}
	currency := strings.ToUpper(firstString(doc, "currency"))
	if currency == "" {
		currency = strings.ToUpper(conv.AsString(company["currency"]))
	}

	document := map[string]any{
		"title": kind.title(doc), "status": conv.AsString(doc["status"]), "currency": currency,
		"party_label": kind.partyLabel, "due_label": kind.dueLabel,
	}
	for field, sources := range kind.fields {
		for _, src := range sources {
			if v := doc[src]; present(v) {
				document[field] = v
				break
			}
		}
	}
	if kind.entity == "Invoice" {
		// A supplier's bill or credit note is from the supplier, not billed to them.
		switch invoicekind.Classify(conv.AsString(doc["invoice_type"])) {
		case invoicekind.Purchase, invoicekind.PurchaseCredit:
			document["party_label"] = "Supplier"
		}
	}
	if kind.entity == "Invoice" && invoicekind.Classify(conv.AsString(doc["invoice_type"])) == invoicekind.SalesCredit {
		// A credit note does not fall due; its terms are the invoice's business.
		delete(document, "due_date")
		delete(document, "payment_terms")
	}
	if terms, ok := document["payment_terms"]; ok {
		document["payment_terms"] = paymentTermsLabel(conv.AsString(terms))
	}
	if kind.entity == "Invoice" && invoicekind.Classify(conv.AsString(doc["invoice_type"])) == invoicekind.Sales {
		// Settings > Sales & CRM: the footer every sales invoice carries.
		sales, err := salessettings.Load(ctx, port, scope.CompanyID)
		if err != nil {
			return nil, err
		}
		if sales.InvoiceFooter != "" {
			document["footer"] = sales.InvoiceFooter
		}
	}
	for _, money := range []string{"subtotal", "discount", "tax", "total", "amount_paid", "balance_due"} {
		document[money] = conv.ToFloat64(document[money])
	}
	if kind.netSubtotal {
		// Subtotal − discount + tax = total on the printout, as on screen.
		decimals := money.Decimals(currency)
		document["subtotal"] = money.Round(document["subtotal"].(float64)+document["discount"].(float64), decimals)
	}

	lines, err := s.documentLines(ctx, port, authz, kind, doc, currency)
	if err != nil {
		return nil, err
	}
	if kind.entity == "PurchaseOrder" {
		if to := postal.Delivery(doc, company); to != "" {
			document["delivery_address"] = to
		}
	}
	party, err := s.documentParty(ctx, port, authz, doc)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"company":  templateengine.Seller(company),
		"document": document,
		"party":    party,
		"lines":    lines,
	}, nil
}

// documentLines are the document's lines: name, sku, quantity, unit, unit
// price, discount, tax and amount (net of discount, before tax), as stored.
func (s *serviceImpl) documentLines(
	ctx context.Context, port plugincaps.CRUDPort, authz plugincaps.AuthorizationPort, kind documentKind, doc map[string]any, currency string,
) ([]map[string]any, error) {
	var raw []map[string]any
	if kind.linesEntity != "" {
		rows, _, err := port.List(ctx, kind.linesEntity, map[string]any{
			kind.linesKey: conv.AsString(doc["id"]), "company_id": conv.AsString(doc["company_id"]), "__skip_total": true,
		}, 1000, 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			raw = append(raw, authz.StripReadRestrictedFields(ctx, kind.linesEntity, row))
		}
	} else if items, ok := doc["items"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				raw = append(raw, m)
			}
		}
	}
	decimals := money.Decimals(currency)
	round := func(v float64) float64 { return money.Round(v, decimals) }

	var refs []plugincaps.EntityRef
	for _, l := range raw {
		if firstString(l, "product_name", "description", "name") == "" {
			refs = append(refs, plugincaps.EntityRef{Entity: "Product", ID: conv.AsString(l["product_id"])})
		}
	}
	products, err := plugincaps.GetEach(ctx, port, refs)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(raw))
	for _, l := range raw {
		qty, unit, price := packs.Printed(l)
		amount := conv.ToFloat64(firstValue(l, "subtotal", "line_total"))
		name := firstString(l, "product_name", "description", "name")
		if name == "" {
			name = conv.AsString(products[plugincaps.EntityRef{Entity: "Product", ID: conv.AsString(l["product_id"])}]["name"])
		}
		out = append(out, map[string]any{
			"name": name, "sku": firstString(l, "supplier_sku", "sku"), "quantity": qty, "unit": unit,
			"unit_price": price, "discount": round(lineDiscount(l, qty*price)),
			"tax": conv.ToFloat64(firstValue(l, "tax_amount", "tax_total")), "amount": amount,
		})
	}
	return out, nil
}

// lineDiscount is the line's own discount as an amount: the stored amount, or
// the stored percentage of gross (quantity x unit price). It is not derived
// from the line amount, which also excludes the tax when the document's prices
// include it.
func lineDiscount(line map[string]any, gross float64) float64 {
	discount := conv.ToFloat64(firstValue(line, "discount_amount", "discount"))
	if strings.EqualFold(firstString(line, "discount_type"), "percent") {
		discount = gross * discount / 100
	}
	return math.Max(0, discount)
}

// documentParty is the customer or supplier the document is for, from their
// record when the document names one the caller may view (the fields their
// role may read), else from the names the document carries.
func (s *serviceImpl) documentParty(ctx context.Context, port plugincaps.CRUDPort, authz plugincaps.AuthorizationPort, doc map[string]any) (map[string]any, error) {
	party := map[string]any{
		"name":  firstString(doc, "customer_name", "supplier_name"),
		"email": firstString(doc, "customer_email"), "phone": firstString(doc, "customer_phone"),
		"address": firstString(doc, "customer_address"),
	}
	entity, id := "Customer", conv.AsString(doc["customer_id"])
	if id == "" {
		entity, id = "Vendor", conv.AsString(doc["supplier_id"])
	}
	if id == "" {
		return party, nil
	}
	if plugincaps.CheckEntityPermission(plugincaps.WithSilentPermissionCheck(ctx), authz, entity, plugincaps.ActionView) != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return party, nil
	}
	rec, err := port.Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if rec == nil || !authz.PassesDataScope(ctx, entity, rec) {
		return party, nil
	}
	rec = authz.StripReadRestrictedFields(ctx, entity, rec)
	for key, sources := range map[string][]string{
		"name": {"full_name", "name", "company_name"}, "email": {"email"}, "phone": {"phone"},
		"address": {"address", "billing_address"}, "city": {"city", "billing_city"}, "country": {"country", "billing_country"},
		"tax_id": {"tax_id", "tax_number"}, "registration_number": {"registration_number"},
	} {
		if v := firstString(rec, sources...); v != "" {
			party[key] = v
		}
	}
	return party, nil
}

// paymentTermsLabel shows a stored terms value as words: net_30 is "Net 30",
// immediate is "Due on receipt"; anything else is printed as stored.
func paymentTermsLabel(raw string) string {
	term := strings.TrimSpace(raw)
	switch lower := strings.ToLower(term); {
	case lower == "immediate" || lower == "due_on_receipt":
		return "Due on receipt"
	case strings.HasPrefix(lower, "net_"):
		return "Net " + strings.TrimPrefix(lower, "net_")
	}
	return term
}

func firstValue(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v := m[k]; present(v) {
			return v
		}
	}
	return nil
}

// present reports whether a stored value is set (a blank string is not).
func present(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(t) != ""
	}
	return true
}

func firstString(m map[string]any, keys ...string) string {
	return strings.TrimSpace(conv.AsString(firstValue(m, keys...)))
}

// sampleDocument is the context the designer previews with.
func sampleDocument(kind documentKind) map[string]any {
	return map[string]any{
		"company": map[string]any{
			"name": "Sample Company", "legal_name": "Sample Company LLC", "address": "12 Market Street", "city": "Cairo",
			"phone": "+20 2 1234 5678", "email": "billing@example.com", "tax_id": "123-456-789", "currency": "EGP",
		},
		"document": map[string]any{
			"title": kind.title(map[string]any{}), "number": "DOC-0001", "date": "2026-09-01", "due_date": "2026-09-30",
			"currency": "EGP", "status": "sent", "party_label": kind.partyLabel, "due_label": kind.dueLabel,
			"subtotal": 1250.0, "discount": 50.0, "tax": 168.0, "total": 1368.0, "amount_paid": 0.0, "balance_due": 1368.0,
			"payment_terms": "Net 30", "notes": "Thank you for your business.",
		},
		"party": map[string]any{"name": "Sample Customer", "email": "customer@example.com", "address": "5 Nile Road, Giza"},
		"lines": []any{
			map[string]any{"name": "Basmati rice 5 kg", "sku": "RICE-5", "quantity": 10.0, "unit": "bag", "unit_price": 100.0, "discount": 50.0, "tax": 133.0, "amount": 950.0},
			map[string]any{"name": "Olive oil 1 L", "sku": "OIL-1", "quantity": 2.0, "unit": "bottle", "unit_price": 150.0, "discount": 0.0, "tax": 35.0, "amount": 300.0},
		},
	}
}
