package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type invoiceCreditPlan struct {
	invoice                  map[string]any
	lines                    []creditLine
	selected                 []plannedCredit
	decimals                 int
	currency                 string
	discount, creditedBefore int64
}

func (s *DefaultService) prepareInvoiceCredit(ctx context.Context, id string, requested []CreditNoteLineInput, issuing bool) (*invoiceCreditPlan, error) {
	port := s.Repo()
	scope := tenant.FromContext(ctx)
	filters := scopedFilters(scope, map[string]any{"id": id})
	var rows []map[string]any
	var err error
	if issuing {
		rows, _, err = port.ListForUpdate(ctx, "Invoice", filters, 1, 0)
	} else {
		// A list of invoices leaves their lines out unless it asks for them.
		var invoice map[string]any
		invoice, err = port.Get(ctx, "Invoice", id)
		if err == nil && invoice != nil && inScope(scope, invoice) {
			rows = []map[string]any{invoice}
		}
	}
	if apperr.IsNotFound(err) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionView) != nil ||
		(s.auth != nil && !s.auth.PassesDataScope(ctx, "Invoice", rows[0])) {
		return nil, apperr.NotFound("Invoice", id)
	}
	invoice := rows[0]
	if err := checkCreditableInvoice(invoice); err != nil {
		return nil, err
	}
	notes, err := listAllRows(ctx, port, "Invoice", scopedFilters(scope, map[string]any{
		"credited_invoice_id": id, "invoice_type": invoicekind.TypeCreditNote,
		"__fields": []string{"id", "status", "total", "discount", "items"},
	}))
	if err != nil {
		return nil, err
	}
	notes = issuedCreditNotes(notes)
	currency := strings.TrimSpace(crud.Stringify(invoice["currency"]))
	d := money.Decimals(currency)
	if currency == "" {
		pricing, err := docpricing.CompanyPricing(ctx, port, scope.CompanyID, currency)
		if err != nil {
			return nil, err
		}
		d = pricing.Decimals
	}
	plan := &invoiceCreditPlan{invoice: invoice, lines: creditLinesOf(invoice["items"], notes, d), currency: currency, decimals: d}
	for _, n := range notes {
		plan.creditedBefore += money.ToMinor(conv.ToFloat64(n["total"]), d)
	}
	if !issuing && len(requested) == 0 {
		var available bool
		for _, l := range plan.lines {
			if l.leftNet() > 0 {
				available = true
				break
			}
		}
		if !available {
			return plan, nil
		}
	}
	number := firstNonBlankString(crud.Stringify(invoice["invoice_number"]), "the invoice")
	plan.selected, err = planCreditLines(plan.lines, requested, d, currency, number)
	if err != nil {
		return nil, err
	}
	plan.discount = creditNoteDiscount(money.ToMinor(conv.ToFloat64(invoice["discount"]), d), plan.lines, plan.selected, notes, d)
	return plan, nil
}

// inScope reports whether the row belongs to the scope's tenant and company.
func inScope(scope tenant.Scope, row map[string]any) bool {
	return (scope.TenantID == "" || crud.Stringify(row["tenant_id"]) == scope.TenantID) &&
		(scope.CompanyID == "" || crud.Stringify(row["company_id"]) == scope.CompanyID)
}

type CreditPreviewLine struct {
	Index         int     `json:"index"`
	Name          string  `json:"name"`
	Detail        string  `json:"detail"`
	IsProduct     bool    `json:"isProduct"`
	Quantity      float64 `json:"quantity"`
	UnitPrice     float64 `json:"unitPrice"`
	Net           int64   `json:"net"`
	CreditedNet   int64   `json:"creditedNet"`
	CreditedQty   float64 `json:"creditedQty"`
	RestockedQty  float64 `json:"restockedQty"`
	CreditableQty float64 `json:"creditableQty"`
	DefaultAmount int64   `json:"defaultAmount"`
	// SerialNumbers and Batches are the units the line shipped that have not
	// come back: what a restocking credit note can name.
	SerialNumbers []string              `json:"serialNumbers,omitempty"`
	Batches       []types.SaleBatchPick `json:"batches,omitempty"`
}

type CreditNoteEstimate struct {
	Lines          int64 `json:"lines"`
	Discount       int64 `json:"discount"`
	Total          int64 `json:"total"`
	CreditedBefore int64 `json:"creditedBefore"`
	LeftToCredit   int64 `json:"leftToCredit"`
}

type CreditNotePreview struct {
	Lines    []CreditPreviewLine `json:"lines"`
	Estimate CreditNoteEstimate  `json:"estimate"`
}

// PreviewCreditNote reads the complete issued history without reserving any
// credit. IssueCreditNote recalculates under the invoice lock before posting.
func (s *DefaultService) PreviewCreditNote(ctx context.Context, req IssueCreditNoteRequest) (*CreditNotePreview, error) {
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.InvoiceID)
	if id == "" {
		return nil, apperr.Validation("invoice_id is required")
	}
	plan, err := s.prepareInvoiceCredit(ctx, id, req.Lines, false)
	if err != nil {
		return nil, err
	}
	d := plan.decimals
	total := money.ToMinor(conv.ToFloat64(plan.invoice["total"]), d)
	out := &CreditNotePreview{Lines: make([]CreditPreviewLine, len(plan.lines))}
	estimate := &out.Estimate
	estimate.Discount = plan.discount
	estimate.CreditedBefore = plan.creditedBefore
	estimate.LeftToCredit = max(0, total-plan.creditedBefore)
	quantities := make(map[int]float64, len(plan.selected))
	for _, p := range plan.selected {
		quantities[p.line] = p.quantity
		estimate.Lines += p.amount
	}
	var base, remaining int64
	for i, l := range plan.lines {
		base += l.net
		remaining += l.leftNet()
		sku, description := strings.TrimSpace(crud.Stringify(l.item["sku"])), strings.TrimSpace(crud.Stringify(l.item["description"]))
		detail := sku
		if description != "" && description != l.name {
			if detail != "" {
				detail += " · "
			}
			detail += description
		}
		qty := quantities[i]
		if qty == 0 {
			qty = l.creditableQty()
		}
		out.Lines[i] = CreditPreviewLine{
			Index: i, Name: l.name, Detail: detail, IsProduct: l.isProduct, Quantity: l.quantity, UnitPrice: l.unitPrice,
			Net: l.net, CreditedNet: l.creditedNet, CreditedQty: l.creditedQty, RestockedQty: l.restockedQty,
			CreditableQty: l.creditableQty(), DefaultAmount: defaultCreditAmount(l, qty, d),
			SerialNumbers: l.shipped.serials, Batches: l.shipped.batches,
		}
	}
	// Tax is an estimate until Finance applies the original lines' tax rules.
	base -= money.ToMinor(conv.ToFloat64(plan.invoice["discount"]), d)
	estimate.Total = estimate.Lines - estimate.Discount
	if remaining > 0 && estimate.Lines == remaining {
		estimate.Total = estimate.LeftToCredit
	} else if base > 0 {
		estimate.Total = int64(math.Round(float64(estimate.Total) * float64(total) / float64(base)))
	}
	estimate.Total = min(estimate.Total, estimate.LeftToCredit)
	return out, nil
}
