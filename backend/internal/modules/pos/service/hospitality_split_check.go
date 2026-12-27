package service

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type SplitCheckItem struct {
	Name       string  `json:"name"`
	Quantity   float64 `json:"quantity"`
	UnitPrice  float64 `json:"unit_price"`
	TaxRate    float64 `json:"tax_rate,omitempty"`
	SeatNumber int     `json:"seat_number,omitempty"`
}

type SplitCheckRequest struct {
	Currency         string           `json:"currency,omitempty"`
	Mode             string           `json:"mode"` // by_seat | even
	Seats            int              `json:"seats,omitempty"`
	PricesIncludeTax bool             `json:"prices_include_tax,omitempty"`
	Items            []SplitCheckItem `json:"items"`
}

type SeatSplit struct {
	SeatNumber int              `json:"seat_number"`
	ItemCount  int              `json:"item_count"`
	Items      []SplitCheckItem `json:"items"`
	Subtotal   float64          `json:"subtotal"`
	Tax        float64          `json:"tax"`
	Total      float64          `json:"total"`
}

// SplitCheckBySeat divides a hospitality check either by assigned seat or evenly
// in minor currency units so seat shares always reconcile with the check total.
func (s *DefaultService) SplitCheckBySeat(ctx context.Context, req SplitCheckRequest) (map[string]any, error) {
	if _, err := tenant.ResolveScope(ctx, "", ""); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, apperr.Validation("items are required to split a check")
	}
	if len(req.Items) > 500 {
		return nil, apperr.Validation("too many items on one check split (max 500)")
	}
	if req.Seats > 100 {
		return nil, apperr.Validation("seats cannot exceed 100")
	}
	for _, it := range req.Items {
		if math.IsNaN(it.Quantity) || math.IsInf(it.Quantity, 0) || it.Quantity < 0 {
			return nil, apperr.Validation("item quantity must be a finite non-negative number")
		}
		if math.IsNaN(it.UnitPrice) || math.IsInf(it.UnitPrice, 0) || it.UnitPrice < 0 {
			return nil, apperr.Validation("item unit_price must be a finite non-negative number")
		}
		if math.IsNaN(it.TaxRate) || math.IsInf(it.TaxRate, 0) || it.TaxRate < 0 || it.TaxRate > 100 {
			return nil, apperr.Validation("item tax_rate must be a finite number between 0 and 100")
		}
	}

	if strings.TrimSpace(req.Currency) == "" {
		base, err := s.companyBaseCurrency(ctx)
		if err != nil && !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return nil, err
		}
		req.Currency = base
	}
	decimals := money.Decimals(req.Currency)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "by_seat"
	}
	if mode != "by_seat" && mode != "even" {
		return nil, apperr.Validation("mode must be by_seat or even")
	}

	var grandSubMinor, grandTaxMinor int64
	if mode == "even" {
		ways := req.Seats
		if ways < 1 {
			ways = 2
		}
		for _, it := range req.Items {
			sub := money.Round(it.Quantity*it.UnitPrice, decimals)
			base := 100.0
			if req.PricesIncludeTax {
				base += it.TaxRate
			}
			tax := 0.0
			if it.TaxRate > 0 {
				tax = money.Round(sub*(it.TaxRate/base), decimals)
			}
			sMinor, ok1 := money.ToMinorChecked(sub, decimals)
			tMinor, ok2 := money.ToMinorChecked(tax, decimals)
			if !ok1 || !ok2 {
				return nil, apperr.Validation("amount exceeds range")
			}
			grandSubMinor += sMinor
			grandTaxMinor += tMinor
		}
		grandTotalMinor := grandSubMinor
		if !req.PricesIncludeTax {
			grandTotalMinor += grandTaxMinor
		}
		totShares := splitMinorEvenly(grandTotalMinor, ways)
		subShares := splitMinorEvenly(grandSubMinor, ways)
		taxShares := make([]int64, ways)
		if req.PricesIncludeTax {
			taxShares = splitMinorEvenly(grandTaxMinor, ways)
		} else {
			for i := 0; i < ways; i++ {
				taxShares[i] = totShares[i] - subShares[i]
			}
		}
		splits := make([]SeatSplit, ways)
		for i := 0; i < ways; i++ {
			splits[i] = SeatSplit{
				SeatNumber: i + 1,
				ItemCount:  len(req.Items),
				Items:      req.Items,
				Subtotal:   money.FromMinor(subShares[i], decimals),
				Tax:        money.FromMinor(taxShares[i], decimals),
				Total:      money.FromMinor(totShares[i], decimals),
			}
		}
		return map[string]any{
			"mode":     "even",
			"currency": req.Currency,
			"total":    money.FromMinor(grandTotalMinor, decimals),
			"seats":    splits,
		}, nil
	}

	type seatAccum struct {
		split      SeatSplit
		subMinor   int64
		taxMinor   int64
		totalMinor int64
	}
	bySeat := map[int]*seatAccum{}
	for _, it := range req.Items {
		seat := it.SeatNumber
		if seat < 1 {
			seat = 1
		}
		entry, ok := bySeat[seat]
		if !ok {
			entry = &seatAccum{split: SeatSplit{SeatNumber: seat, Items: []SplitCheckItem{}}}
			bySeat[seat] = entry
		}
		sub := money.Round(it.Quantity*it.UnitPrice, decimals)
		base := 100.0
		if req.PricesIncludeTax {
			base += it.TaxRate
		}
		tax := 0.0
		if it.TaxRate > 0 {
			tax = money.Round(sub*(it.TaxRate/base), decimals)
		}
		sMinor, ok1 := money.ToMinorChecked(sub, decimals)
		tMinor, ok2 := money.ToMinorChecked(tax, decimals)
		if !ok1 || !ok2 {
			return nil, apperr.Validation("amount exceeds range")
		}
		lineTotalMinor := sMinor
		if !req.PricesIncludeTax {
			lineTotalMinor += tMinor
		}
		entry.split.ItemCount += 1
		entry.split.Items = append(entry.split.Items, it)
		entry.subMinor += sMinor
		entry.taxMinor += tMinor
		entry.totalMinor += lineTotalMinor
		grandSubMinor += sMinor
		grandTaxMinor += tMinor
	}
	splits := make([]SeatSplit, 0, len(bySeat))
	for _, v := range bySeat {
		v.split.Subtotal = money.FromMinor(v.subMinor, decimals)
		v.split.Tax = money.FromMinor(v.taxMinor, decimals)
		v.split.Total = money.FromMinor(v.totalMinor, decimals)
		splits = append(splits, v.split)
	}
	sort.SliceStable(splits, func(i, j int) bool { return splits[i].SeatNumber < splits[j].SeatNumber })
	grandTotalMinor := grandSubMinor
	if !req.PricesIncludeTax {
		grandTotalMinor += grandTaxMinor
	}
	return map[string]any{
		"mode":     "by_seat",
		"currency": req.Currency,
		"total":    money.FromMinor(grandTotalMinor, decimals),
		"seats":    splits,
	}, nil
}

func splitMinorEvenly(total int64, ways int) []int64 {
	out := make([]int64, ways)
	if ways <= 0 {
		return out
	}
	base := total / int64(ways)
	rem := int(total % int64(ways))
	for i := 0; i < ways; i++ {
		out[i] = base
		if i < rem {
			out[i] += 1
		}
	}
	return out
}

type SettleKitchenTicketsRequest struct {
	SaleID        string   `json:"sale_id"`
	TicketIDs     []string `json:"ticket_ids,omitempty"`
	TableLayoutID string   `json:"table_layout_id,omitempty"`
	TableLabel    string   `json:"table_label,omitempty"`
	MarkServed    bool     `json:"mark_served,omitempty"`
}

// SettleKitchenTickets links kitchen tickets for a table or checkout session to
// the finalized sale_id and transitions ready (or MarkServed) tickets to served.
func (s *DefaultService) SettleKitchenTickets(ctx context.Context, req SettleKitchenTicketsRequest) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.Validation("company scope is required")
	}
	saleID := strings.TrimSpace(req.SaleID)
	if saleID == "" {
		return nil, apperr.Validation("sale_id is required")
	}
	tableID := strings.TrimSpace(req.TableLayoutID)
	tableLabel := strings.TrimSpace(req.TableLabel)
	cleanIDs := make([]string, 0, len(req.TicketIDs))
	for _, raw := range req.TicketIDs {
		if id := strings.TrimSpace(raw); id != "" {
			cleanIDs = append(cleanIDs, id)
		}
	}
	if len(cleanIDs) == 0 && tableID == "" && tableLabel == "" {
		return nil, apperr.Validation("at least one ticket_id, table_layout_id, or table_label is required")
	}
	if len(cleanIDs) > 200 {
		return nil, apperr.Validation("cannot settle more than 200 ticket_ids at once")
	}
	if err := s.requireBookedSale(ctx, scope, saleID); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	var settledIDs []string
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		matched, lockErr := s.lockKitchenTicketsForSettle(txCtx, scope, saleID, cleanIDs, tableID, tableLabel)
		if lockErr != nil {
			return lockErr
		}
		if lockErr = s.requireSaleCoversTickets(txCtx, scope, saleID, matched); lockErr != nil {
			return lockErr
		}
		settledIDs, lockErr = s.settleKitchenTicketRows(txCtx, scope, saleID, matched, req.MarkServed, now)
		return lockErr
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"sale_id":       saleID,
		"settled_count": len(settledIDs),
		"ticket_ids":    settledIDs,
	}, nil
}

// lockKitchenTicketsForSettle loads and row-locks every ticket targeted by
// explicit ids and/or table lookup inside the caller's transaction so
// concurrent settle/bump/cancel requests cannot race on status or sale_id.
func (s *DefaultService) lockKitchenTicketsForSettle(
	txCtx context.Context,
	scope tenant.ResolvedScope,
	saleID string,
	cleanIDs []string,
	tableID, tableLabel string,
) ([]map[string]any, error) {
	seen := map[string]bool{}
	matched := make([]map[string]any, 0, len(cleanIDs)+4)

	if len(cleanIDs) > 0 {
		uniqueIDs := make([]string, 0, len(cleanIDs))
		dedup := make(map[string]bool, len(cleanIDs))
		for _, id := range cleanIDs {
			if !dedup[id] {
				dedup[id] = true
				uniqueIDs = append(uniqueIDs, id)
			}
		}
		sort.Strings(uniqueIDs)
		anyIDs := make([]any, 0, len(uniqueIDs))
		for _, id := range uniqueIDs {
			anyIDs = append(anyIDs, id)
		}
		rows, _, lerr := s.deps.CRUD.ListForUpdate(txCtx, "POSKitchenTicket", map[string]any{
			"id":           map[string]any{"$in": anyIDs},
			"tenant_id":    scope.TenantID,
			"company_id":   scope.CompanyID,
			"__skip_total": true,
		}, int32(len(uniqueIDs)), 0)
		if lerr != nil {
			return nil, lerr
		}
		byID := make(map[string]map[string]any, len(rows))
		for _, row := range rows {
			id := strings.TrimSpace(crud.Stringify(row["id"]))
			if id == "" {
				continue
			}
			if crud.Stringify(row["tenant_id"]) != scope.TenantID || crud.Stringify(row["company_id"]) != scope.CompanyID {
				continue
			}
			byID[id] = row
		}
		for _, id := range uniqueIDs {
			row, ok := byID[id]
			if !ok {
				return nil, apperr.NotFound("kitchen ticket", id)
			}
			seen[id] = true
			matched = append(matched, row)
		}
	}

	if tableID != "" || tableLabel != "" {
		// The table's open tickets, not the company's newest 200 of any
		// status: a busy kitchen's served and settled tickets would crowd an
		// older unsettled one out of the page.
		filter := map[string]any{
			"tenant_id":    scope.TenantID,
			"company_id":   scope.CompanyID,
			"status":       map[string]any{"$in": []any{"new", "in_prep", "ready", "served"}},
			"__skip_total": true,
		}
		if tableID != "" {
			filter["table_layout_id"] = tableID
		} else {
			filter["table_label"] = map[string]any{"$ieq": tableLabel}
		}
		rows, _, lerr := s.deps.CRUD.ListForUpdate(txCtx, "POSKitchenTicket", filter, 200, 0)
		if lerr != nil {
			return nil, lerr
		}
		for _, row := range rows {
			id := strings.TrimSpace(crud.Stringify(row["id"]))
			if id == "" || seen[id] {
				continue
			}
			if crud.Stringify(row["tenant_id"]) != scope.TenantID || crud.Stringify(row["company_id"]) != scope.CompanyID {
				continue
			}
			if tableID == "" && !strings.EqualFold(strings.TrimSpace(crud.Stringify(row["table_label"])), tableLabel) {
				continue
			}
			if existingSale := strings.TrimSpace(crud.Stringify(row["sale_id"])); existingSale != "" && existingSale != saleID {
				continue
			}
			seen[id] = true
			matched = append(matched, row)
		}
	}

	sort.Slice(matched, func(i, j int) bool {
		return crud.Stringify(matched[i]["id"]) < crud.Stringify(matched[j]["id"])
	})
	return matched, nil
}

// settleKitchenTicketRows links the locked tickets to the sale, in the
// caller's transaction, and returns the ids it settled.
func (s *DefaultService) settleKitchenTicketRows(ctx context.Context, scope tenant.ResolvedScope, saleID string, matched []map[string]any, markServed bool, now time.Time) ([]string, error) {
	settledIDs := make([]string, 0, len(matched))
	servedTicketIDs := make([]string, 0, len(matched))
	for _, row := range matched {
		id := strings.TrimSpace(crud.Stringify(row["id"]))
		curStatus := strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"])))
		if curStatus == "cancelled" {
			continue
		}
		if existingSale := strings.TrimSpace(crud.Stringify(row["sale_id"])); existingSale != "" && existingSale != saleID {
			continue
		}
		updates := map[string]any{"sale_id": saleID}
		markTicketServed := markServed || curStatus == "ready"
		if markTicketServed && curStatus != "served" {
			updates["status"] = "served"
			if row["started_at"] == nil {
				updates["started_at"] = now
			}
			if row["ready_at"] == nil {
				updates["ready_at"] = now
			}
			updates["served_at"] = now
		}
		updated, err := s.deps.CRUD.Update(ctx, "POSKitchenTicket", id, updates)
		if err != nil {
			return nil, err
		}
		// The order is paid: its tickets follow from the sale.
		if err := crud.PublishUpdated(rulehooks.Settled(ctx), "POSKitchenTicket", id, row, updated); err != nil {
			return nil, err
		}
		if markTicketServed && curStatus != "served" {
			servedTicketIDs = append(servedTicketIDs, id)
		}
		settledIDs = append(settledIDs, id)
	}
	if len(servedTicketIDs) > 0 {
		if err := s.setKitchenTicketsItemsStatus(ctx, scope, servedTicketIDs, "served", now); err != nil {
			return nil, err
		}
	}
	return settledIDs, nil
}
