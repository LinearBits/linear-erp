package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	maxRestockingFeePercent = 100.0
	returnQuantityEpsilon   = 1e-6
)

// ReturnEngine validates return requests against original sale data.
type ReturnEngine struct {
	policy      plugincaps.SalesPolicyPort
	salesLookup plugincaps.SalesLookupPort
	authz       plugincaps.AuthorizationPort
	companies   plugincaps.CRUDPort
	now         func() time.Time
}

// NewReturnEngine returns an engine that checks returns against the sale
// policy and data, and enforces role-level refund limits through authz.
func NewReturnEngine(policy plugincaps.SalesPolicyPort, salesLookup plugincaps.SalesLookupPort, authz plugincaps.AuthorizationPort) *ReturnEngine {
	return &ReturnEngine{policy: policy, salesLookup: salesLookup, authz: authz}
}

// UseCompanies loads the company timezone for the return window. Without it
// the window is counted in UTC.
func (e *ReturnEngine) UseCompanies(companies plugincaps.CRUDPort) {
	if e != nil {
		e.companies = companies
	}
}

// returnOpenLine is one sale line with the quantity left to return after
// prior returns. Net is what the customer paid for the whole line before tax
// (line_total, every discount applied) and Tax the line's own tax_total.
type returnOpenLine struct {
	ProductID string
	VariantID string
	Qty       float64
	Remaining float64
	Net       float64
	Tax       float64
}

// unitPaid is what the customer paid per unit of the line, tax included.
func (l returnOpenLine) unitPaid() float64 {
	if l.Qty <= 0 {
		return 0
	}
	return (l.Net + l.Tax) / l.Qty
}

// share is the part of a line amount that take more units carry, rounded
// cumulatively over everything returned from the line so far: the partial
// returns of a line add up to its amount to the minor unit of the sale
// currency (decimals).
func (l returnOpenLine) share(amount, take float64, decimals int) float64 {
	before := l.Qty - l.Remaining
	return money.Round(amount*((before+take)/l.Qty), decimals) - money.Round(amount*(before/l.Qty), decimals)
}

func parseSaleInstantForReturnWindow(raw string, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, errors.New("empty sale date")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc), nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		t, err := time.ParseInLocation(layout, s, loc)
		if err == nil {
			return t, nil
		}
	}
	for _, layout := range []string{"2006-01-02 15:04:05.999999999Z07:00", time.RFC3339Nano} {
		t, err := time.Parse(layout, s)
		if err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("unsupported sale timestamp format")
}

// calendarDaysBetween counts company-local midnights from sale to now.
func calendarDaysBetween(sale, now time.Time, loc *time.Location) int {
	if loc == nil {
		loc = time.UTC
	}
	s := sale.In(loc)
	n := now.In(loc)
	sDay := time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.UTC)
	nDay := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	days := int(nDay.Sub(sDay).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

func (e *ReturnEngine) companyLocation(ctx context.Context, companyID string) *time.Location {
	if e == nil || e.companies == nil || strings.TrimSpace(companyID) == "" {
		return time.UTC
	}
	company, err := e.companies.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return time.UTC
	}
	name := strings.TrimSpace(crud.Stringify(company["timezone"]))
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// Product IDs that appear on more than one distinct variant line (or mix blank + non-blank variants)
// need an explicit variant on the return line to avoid allocating the wrong SKU.
func productIDsRequiringExplicitVariant(lines []returnOpenLine) map[string]struct{} {
	type variantPresence struct {
		hasEmptyVariant bool
		nonEmpty        map[string]struct{}
	}
	byProd := map[string]*variantPresence{}
	for _, ln := range lines {
		pid := ln.ProductID
		if pid == "" {
			continue
		}
		if _, ok := byProd[pid]; !ok {
			byProd[pid] = &variantPresence{nonEmpty: map[string]struct{}{}}
		}
		v := strings.TrimSpace(ln.VariantID)
		if v == "" {
			byProd[pid].hasEmptyVariant = true
		} else {
			byProd[pid].nonEmpty[v] = struct{}{}
		}
	}
	out := map[string]struct{}{}
	for pid, vp := range byProd {
		if len(vp.nonEmpty) >= 2 {
			out[pid] = struct{}{}
			continue
		}
		if vp.hasEmptyVariant && len(vp.nonEmpty) > 0 {
			out[pid] = struct{}{}
		}
	}
	return out
}

func saleScopedListFilters(tenantID, companyID, saleID string) map[string]any {
	filters := map[string]any{
		"sale_id":   saleID,
		"tenant_id": tenantID,
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	return filters
}

func returnItemVariantID(item map[string]any) string {
	if variantID := strings.TrimSpace(crud.Stringify(item["variant_id"])); variantID != "" {
		return variantID
	}
	return strings.TrimSpace(crud.Stringify(item["product_variant_id"]))
}

// openSaleLines reads the sale's lines as checkout stored them (items: net
// line_total and the line's own tax_total).
func openSaleLines(sale map[string]any, decimals int) ([]returnOpenLine, error) {
	var lines []returnOpenLine
	for _, raw := range conv.ExtractItems(sale["items"]) {
		row, ok := raw.(map[string]any)
		if !ok {
			return nil, apperr.Validation("sale has an invalid line item")
		}
		productID := strings.TrimSpace(crud.Stringify(row["product_id"]))
		qty, valid := conv.AsFloat64(row["quantity"])
		if productID == "" || !valid || qty <= 0 {
			return nil, apperr.Validation("sale has an invalid line product or quantity")
		}
		net, valid := conv.AsFloat64(row["line_total"])
		if !valid || net < 0 {
			return nil, apperr.Validation("sale has an invalid line_total")
		}
		if _, ok := money.ToMinorChecked(net, decimals); !ok {
			return nil, apperr.Validation("sale has an invalid line_total")
		}
		var tax float64
		if rawTax, exists := row["tax_total"]; exists && rawTax != nil {
			tax, valid = conv.AsFloat64(rawTax)
			if !valid || tax < 0 {
				return nil, apperr.Validation("sale has an invalid tax_total")
			}
			if _, ok := money.ToMinorChecked(tax, decimals); !ok {
				return nil, apperr.Validation("sale has an invalid tax_total")
			}
		}
		lines = append(lines, returnOpenLine{
			ProductID: productID,
			VariantID: returnItemVariantID(row),
			Qty:       qty,
			Remaining: qty,
			Net:       net,
			Tax:       tax,
		})
	}
	return lines, nil
}

func cloneReturnOpenLines(src []returnOpenLine) []returnOpenLine {
	out := make([]returnOpenLine, len(src))
	copy(out, src)
	return out
}

func lineMatchesReturnRequest(line returnOpenLine, productID, variantID string) bool {
	if line.ProductID != productID {
		return false
	}
	if variantID != "" {
		return line.VariantID == variantID
	}
	return true
}

func subtractReturnedQtyFromOpenLines(lines []returnOpenLine, productID, variantID string, qty float64) float64 {
	need := qty
	for i := range lines {
		if need <= returnQuantityEpsilon {
			break
		}
		if !lineMatchesReturnRequest(lines[i], productID, variantID) {
			continue
		}
		take := math.Min(need, lines[i].Remaining)
		lines[i].Remaining -= take
		need -= take
	}
	return need
}

func (e *ReturnEngine) applyPriorReturnsToOpenLines(
	ctx context.Context,
	lines []returnOpenLine,
	tenantID, companyID, saleID string,
) error {
	const pageSize int32 = 500
	const maxOffset int32 = 100000
	filters := saleScopedListFilters(tenantID, companyID, saleID)
	filters["__fields"] = []string{"status", "items", "voided_at", "voided"}
	ambiguousVariants := productIDsRequiringExplicitVariant(lines)
	for offset := int32(0); ; offset += pageSize {
		batch, _, err := e.salesLookup.ListReturns(ctx, filters, pageSize, offset)
		if err != nil {
			return fmt.Errorf("list prior returns for cumulative gate: %w", err)
		}
		for _, ret := range batch {
			// processReturn counts the same returns toward the refunded total.
			if !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) ||
				ret["voided_at"] != nil || conv.ToBool(ret["voided"]) {
				continue
			}
			items := conv.ExtractItems(ret["items"])
			if len(items) == 0 {
				return apperr.Validation("prior return has missing or invalid items")
			}
			for _, raw := range items {
				item, ok := raw.(map[string]any)
				if !ok || item == nil {
					return apperr.Validation("prior return has an invalid item")
				}
				pid := strings.TrimSpace(crud.Stringify(item["product_id"]))
				qty, valid := conv.AsFloat64(item["quantity_returned"])
				if pid == "" || !valid || qty <= 0 {
					return apperr.Validation("prior return has an invalid item quantity or product")
				}
				variantID := returnItemVariantID(item)
				if _, ambiguous := ambiguousVariants[pid]; ambiguous && variantID == "" {
					return apperr.Validation("prior return has no variant for a product sold in multiple variants")
				}
				// A return that recorded its sale lines spent exactly those;
				// an older one was taken from the first matching lines.
				if takes, recorded, err := plugincaps.DecodeReturnSaleLines(item); err != nil {
					return apperr.Validation("prior return has invalid sale lines")
				} else if recorded {
					if err := subtractRecordedReturnTakes(lines, pid, variantID, qty, takes); err != nil {
						return err
					}
				} else if left := subtractReturnedQtyFromOpenLines(lines, pid, variantID, qty); left > returnQuantityEpsilon {
					return apperr.Validation("prior return items do not match the sale")
				}
			}
		}
		if len(batch) < int(pageSize) {
			return nil
		}
		// Repository offset pagination stops advancing after 100000 rows.
		if offset >= maxOffset {
			return apperr.Conflict("too many prior returns to verify safely")
		}
	}
}

func subtractRecordedReturnTakes(lines []returnOpenLine, productID, variantID string, qty float64, takes []plugincaps.ReturnSaleLineTake) error {
	var sum float64
	for _, t := range takes {
		if t.Index < 0 || t.Index >= len(lines) || !(t.Quantity > 0) ||
			!lineMatchesReturnRequest(lines[t.Index], productID, variantID) ||
			t.Quantity > lines[t.Index].Remaining+returnQuantityEpsilon {
			return apperr.Validation("prior return items do not match the sale")
		}
		lines[t.Index].Remaining = math.Max(0, lines[t.Index].Remaining-t.Quantity)
		sum += t.Quantity
	}
	if math.Abs(sum-qty) > returnQuantityEpsilon {
		return apperr.Validation("prior return items do not match the sale")
	}
	return nil
}
