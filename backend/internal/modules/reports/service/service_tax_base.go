package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// invoiceVoided: the invoice was issued and then cancelled or voided (a draft
// that was cancelled has no reversal and is never found by one).
func invoiceVoided(row map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"]))) {
	case "cancelled", "canceled", "voided", "void":
		return true
	}
	return false
}

// crossPeriodVoidBases adds the bases of invoices dated in the window whose
// void was journaled outside it (voidedInWindow holds the window's voided
// invoices), and takes off those of invoices dated outside the window whose
// void was journaled inside it. An invoice voided inside its own window nets
// to nothing and is left alone.
func (s *DefaultReportService) crossPeriodVoidBases(
	ctx context.Context,
	scopeFilters map[string]any,
	companyID string,
	req types.ReportRequest,
	voidedInWindow []map[string]any,
	addBase func(inv map[string]any, sign float64, count bool),
) error {
	if req.DateFrom == "" && req.DateTo == "" {
		return nil
	}
	loc := s.companyLocation(ctx, companyID)
	reversalFilters := func() map[string]any {
		f := map[string]any{"__skip_total": true, "journal_type": "reversal", "reference_type": "invoice",
			"__fields": []string{"id", "reference_id", "journal_date", "status"}}
		for k, v := range scopeFilters {
			f[k] = v
		}
		return f
	}
	reversalInWindow := func(j map[string]any) (inWindow, dated bool) {
		t, ok := rowTime(j["journal_date"])
		if !ok {
			return false, false
		}
		return inReportWindow(t, req.DateFrom, req.DateTo, loc), true
	}
	// Dated in the window, voided outside it: still part of the window.
	const chunk = 200
	for start := 0; start < len(voidedInWindow); start += chunk {
		batch := voidedInWindow[start:min(start+chunk, len(voidedInWindow))]
		byID := make(map[string]map[string]any, len(batch))
		ids := make([]string, 0, len(batch))
		for _, inv := range batch {
			id := crud.Stringify(inv["id"])
			byID[id] = inv
			ids = append(ids, id)
		}
		f := reversalFilters()
		f["reference_id"] = map[string]any{"$in": ids}
		journals, _, err := s.listAll(ctx, "JournalEntry", f)
		if err != nil {
			return err
		}
		for _, j := range journals {
			inv := byID[crud.Stringify(j["reference_id"])]
			if inv == nil {
				continue
			}
			if inWindow, dated := reversalInWindow(j); dated && !inWindow {
				addBase(inv, 1, true)
				delete(byID, crud.Stringify(j["reference_id"]))
			}
		}
	}
	// Voided in the window, dated outside it: comes off the window.
	f := reversalFilters()
	if padded := s.documentDateRange(ctx, companyID, req.DateFrom, req.DateTo); padded != nil {
		f["journal_date"] = padded
	}
	journals, _, err := s.listAll(ctx, "JournalEntry", f)
	if err != nil {
		return err
	}
	var ids []string
	for _, j := range journals {
		if inWindow, dated := reversalInWindow(j); dated && inWindow {
			if id := crud.Stringify(j["reference_id"]); id != "" {
				ids = append(ids, id)
			}
		}
	}
	for start := 0; start < len(ids); start += chunk {
		f := map[string]any{"__skip_total": true, "id": map[string]any{"$in": ids[start:min(start+chunk, len(ids))]}}
		for k, v := range scopeFilters {
			f[k] = v
		}
		invoices, err := s.listTaxInvoices(ctx, f)
		if err != nil {
			return err
		}
		for _, inv := range invoices {
			if !invoiceVoided(inv) {
				continue
			}
			t, ok := rowTime(inv["invoice_date"])
			if !ok {
				t, ok = rowTime(inv["created_at"])
			}
			if ok && !inReportWindow(t, req.DateFrom, req.DateTo, loc) {
				addBase(inv, -1, false)
			}
		}
	}
	return nil
}

// listInvoicesForPeriod lists invoices dated in the report window: by
// invoice_date (as a calendar date in the company's timezone), plus undated
// invoices by created_at.
func (s *DefaultReportService) listInvoicesForPeriod(
	ctx context.Context,
	scopeFilters map[string]any,
	companyID string,
	req types.ReportRequest,
) ([]map[string]any, error) {
	dated := map[string]any{"__skip_total": true}
	for k, v := range scopeFilters {
		dated[k] = v
	}
	padded := s.documentDateRange(ctx, companyID, req.DateFrom, req.DateTo)
	if padded == nil {
		return s.listTaxInvoices(ctx, dated)
	}
	dated["invoice_date"] = padded
	candidates, err := s.listTaxInvoices(ctx, dated)
	if err != nil {
		return nil, err
	}
	loc := s.companyLocation(ctx, companyID)
	rows := make([]map[string]any, 0, len(candidates))
	for _, row := range candidates {
		if t, ok := rowTime(row["invoice_date"]); ok && inReportWindow(t, req.DateFrom, req.DateTo, loc) {
			rows = append(rows, row)
		}
	}
	undated := map[string]any{"__skip_total": true, "invoice_date": nil,
		"created_at": s.timestampRange(ctx, companyID, req.DateFrom, req.DateTo)}
	for k, v := range scopeFilters {
		undated[k] = v
	}
	more, err := s.listTaxInvoices(ctx, undated)
	if err != nil {
		return nil, err
	}
	return append(rows, more...), nil
}

// taxInvoiceFields are the invoice columns the tax summary reads. An Invoice
// list carries none of them but status unless asked: every invoice would read
// as an undated, untaxed sales invoice.
var taxInvoiceFields = []string{"id", "invoice_type", "status", "tax", "subtotal", "discount", "items", "invoice_date", "created_at", "exchange_rate", "currency"}

// listTaxInvoices leaves out opening invoices and bills: their tax was
// declared from the books they come from.
func (s *DefaultReportService) listTaxInvoices(ctx context.Context, filters map[string]any) ([]map[string]any, error) {
	filters["is_opening"] = map[string]any{"$ne": true}
	filters["__fields"] = taxInvoiceFields
	rows, capped, err := s.listAll(ctx, "Invoice", filters)
	if err != nil {
		return nil, err
	}
	if capped {
		return nil, apperr.Validation("tax report exceeds the invoice row limit; narrow the date range")
	}
	return rows, nil
}

// invoiceTaxBase splits an invoice's net amount (after line and header
// discounts, before tax) into its taxed and untaxed parts, in invoice
// currency, rounded to its decimals. A line is taxed when it carries tax.
//
// Two line shapes exist: POS sales carry line_total and tax_total, already
// net of every discount; priced documents carry subtotal and tax_amount, net
// of the line discount only, with the header discount spread over the lines
// pro rata (as docpricing.Price does), so the parts add up to the invoice
// subtotal. An invoice without lines is taxed when it carries tax.
func invoiceTaxBase(inv map[string]any, decimals int) (taxable, exempt float64) {
	var items []map[string]any
	for _, raw := range conv.ExtractItems(inv["items"]) {
		if item, ok := raw.(map[string]any); ok {
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		subtotal := math.Abs(conv.ToFloat64(inv["subtotal"]))
		if conv.ToFloat64(inv["tax"]) != 0 {
			return subtotal, 0
		}
		return 0, subtotal
	}
	posLines := false
	var lineSum float64
	for _, item := range items {
		if _, ok := item["line_total"]; ok {
			posLines = true
		}
	}
	for _, item := range items {
		var net, tax float64
		if posLines {
			net, tax = conv.ToFloat64(item["line_total"]), conv.ToFloat64(item["tax_total"])
		} else {
			net, tax = conv.ToFloat64(item["subtotal"]), conv.ToFloat64(item["tax_amount"])
		}
		net = math.Abs(net)
		lineSum += net
		if tax != 0 {
			taxable += net
		} else {
			exempt += net
		}
	}
	if !posLines && lineSum > 0 {
		// The invoice subtotal is the lines less the header discount.
		scale := math.Abs(conv.ToFloat64(inv["subtotal"])) / lineSum
		taxable, exempt = taxable*scale, exempt*scale
	}
	return money.Round(taxable, decimals), money.Round(exempt, decimals)
}

// companyDecimals are the decimals of the company's base currency (2 when it
// cannot be read).
func (s *DefaultReportService) companyDecimals(ctx context.Context, companyID string) int {
	if s.repo == nil || strings.TrimSpace(companyID) == "" {
		return 2
	}
	company, err := s.repo.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return 2
	}
	return money.Decimals(crud.Stringify(company["currency"]))
}

// taxReturnFields are the return columns the tax summary reads.
var taxReturnFields = []string{"id", "status", "items", "subtotal", "tax", "return_date", "created_at", "voided", "voided_at"}

// returnTaxBase is the net amount (before tax) of the completed till returns
// made in the report window, split into the part that carried tax and the
// part that did not. A return belongs to the day it was made (return_date,
// created_at when it has none) on the company's calendar; a voided return
// gave nothing back.
func (s *DefaultReportService) returnTaxBase(
	ctx context.Context,
	scopeFilters map[string]any,
	companyID string,
	req types.ReportRequest,
	decimals int,
) (taxable, exempt float64, err error) {
	// Dated returns by return_date; with a window, undated ones by created_at.
	queries := []map[string]any{{}}
	if window := s.timestampRange(ctx, companyID, req.DateFrom, req.DateTo); window != nil {
		queries = []map[string]any{{"return_date": window}, {"return_date": nil, "created_at": window}}
	}
	for _, dates := range queries {
		filters := map[string]any{"__skip_total": true, "__fields": taxReturnFields, "status": "completed"}
		for k, v := range scopeFilters {
			filters[k] = v
		}
		for k, v := range dates {
			filters[k] = v
		}
		rows, capped, listErr := s.listAll(ctx, "Return", filters)
		if listErr != nil {
			return 0, 0, listErr
		}
		if capped {
			return 0, 0, apperr.Validation("tax report exceeds the return row limit; narrow the date range")
		}
		for _, row := range rows {
			if returnVoided(row) {
				continue
			}
			t, e := returnLinesTaxBase(row, decimals)
			taxable += t
			exempt += e
		}
	}
	return taxable, exempt, nil
}

// returnVoided reports a return that was voided after it was made.
func returnVoided(row map[string]any) bool {
	if voided, _ := row["voided"].(bool); voided {
		return true
	}
	_, at := rowTime(row["voided_at"])
	return at
}

// returnLinesTaxBase splits a return's net amount into its taxed and untaxed
// lines (a line is taxed when it gave tax back), rounded to decimals. A
// return without lines is taxed when it carries tax.
func returnLinesTaxBase(row map[string]any, decimals int) (taxable, exempt float64) {
	lines := 0
	for _, raw := range conv.ExtractItems(row["items"]) {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		lines++
		net := math.Abs(conv.ToFloat64(item["subtotal"]))
		if conv.ToFloat64(item["tax"]) != 0 {
			taxable += net
		} else {
			exempt += net
		}
	}
	if lines == 0 {
		subtotal := math.Abs(conv.ToFloat64(row["subtotal"]))
		if conv.ToFloat64(row["tax"]) != 0 {
			return money.Round(subtotal, decimals), 0
		}
		return 0, money.Round(subtotal, decimals)
	}
	return money.Round(taxable, decimals), money.Round(exempt, decimals)
}
