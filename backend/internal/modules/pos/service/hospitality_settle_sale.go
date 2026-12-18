package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// requireBookedSale refuses to settle kitchen tickets against anything but a
// sale of the caller's company that took the money: a settled table leaves
// the open checks, so an id the till made up would hide an unpaid table.
func (s *DefaultService) requireBookedSale(ctx context.Context, scope tenant.ResolvedScope, saleID string) error {
	notASale := apperr.Validation("sale_id is not a sale of this company").
		WithDetails(map[string]any{"reason": "sale_not_found"})
	sale, err := s.deps.CRUD.Get(ctx, "Sale", saleID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return notASale
		}
		return err
	}
	if sale == nil || crud.Stringify(sale["tenant_id"]) != scope.TenantID || crud.Stringify(sale["company_id"]) != scope.CompanyID {
		return notASale
	}
	status := strings.ToLower(strings.TrimSpace(crud.Stringify(sale["status"])))
	if _, ok := lateSaleStatuses[status]; !ok {
		return apperr.Conflict("the sale is not completed; its kitchen tickets stay open").
			WithDetails(map[string]any{"reason": "sale_not_completed", "status": status})
	}
	return nil
}

// settledTicketPage bounds the tickets one sale can already have closed.
const settledTicketPage = 200

// requireSaleCoversTickets refuses to close kitchen tickets with a sale that
// did not charge for them: per product, the sale's lines must hold at least
// what the tickets it closes (these and any it closed before) sent to the
// kitchen. Otherwise a small sale could close a large table's unpaid check.
// Cancelled tickets and items were never served and need no line.
func (s *DefaultService) requireSaleCoversTickets(ctx context.Context, scope tenant.ResolvedScope, saleID string, matched []map[string]any) error {
	ticketIDs := make([]string, 0, len(matched))
	seen := make(map[string]bool, len(matched))
	add := func(row map[string]any) {
		id := strings.TrimSpace(crud.Stringify(row["id"]))
		if id == "" || seen[id] || strings.EqualFold(crud.Stringify(row["status"]), "cancelled") {
			return
		}
		if other := strings.TrimSpace(crud.Stringify(row["sale_id"])); other != "" && other != saleID {
			return
		}
		seen[id] = true
		ticketIDs = append(ticketIDs, id)
	}
	for _, row := range matched {
		add(row)
	}
	if len(ticketIDs) == 0 {
		return nil
	}
	earlier, _, err := s.deps.CRUD.List(ctx, "POSKitchenTicket", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "sale_id": saleID, "__skip_total": true,
	}, settledTicketPage, 0)
	if err != nil {
		return err
	}
	for _, row := range earlier {
		add(row)
	}
	itemsByTicket, err := s.loadKitchenTicketItemsByTicketIDs(ctx, scope, ticketIDs)
	if err != nil {
		return err
	}
	itemKey := func(productID, variantID string) string {
		p := strings.TrimSpace(productID)
		v := strings.TrimSpace(variantID)
		if v == "" {
			return p
		}
		return p + ":" + v
	}
	sent := make(map[string]float64)
	names := make(map[string]string)
	for _, items := range itemsByTicket {
		for _, item := range items {
			if strings.EqualFold(crud.Stringify(item["status"]), "cancelled") {
				continue
			}
			key := itemKey(crud.Stringify(item["product_id"]), crud.Stringify(item["variant_id"]))
			qty, _ := conv.AsFloat64(item["quantity"])
			sent[key] += qty
			names[key] = strings.TrimSpace(crud.Stringify(item["product_name"]))
		}
	}
	lines, _, err := s.deps.CRUD.List(ctx, "SaleItem", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "sale_id": saleID, "__skip_total": true,
	}, 1000, 0)
	if err != nil {
		return err
	}
	charged := make(map[string]float64, len(lines))
	for _, line := range lines {
		qty, _ := conv.AsFloat64(line["quantity"])
		key := itemKey(crud.Stringify(line["product_id"]), crud.Stringify(line["variant_id"]))
		charged[key] += qty
	}
	short := make([]string, 0)
	for key, qty := range sent {
		if charged[key]+1e-6 < qty {
			name := names[key]
			if name == "" {
				name = key
			}
			short = append(short, fmt.Sprintf("%s (%g sent, %g on the sale)", name, qty, charged[key]))
		}
	}
	if len(short) == 0 {
		return nil
	}
	sort.Strings(short)
	return apperr.Conflict("the sale does not cover what the kitchen sent: " + strings.Join(short, ", ") + "; ring those items or cancel them on the ticket").
		WithDetails(map[string]any{"reason": "sale_does_not_cover_tickets"})
}
