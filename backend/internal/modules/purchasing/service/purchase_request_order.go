package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// OrderPurchaseRequest drafts one purchase order for each supplier the lines
// name, rounded up to the supplier's own packs, and writes on every line which
// order brings it. The request is ordered once all its lines are. Asking again
// for lines that are on an order already returns those orders.
func (s *DomainService) OrderPurchaseRequest(ctx context.Context, req types.OrderRequestRequest) (*types.OrderRequestResult, error) {
	if len(req.Lines) == 0 {
		return nil, apperr.Validation("choose at least one line to order")
	}
	out := &types.OrderRequestResult{Orders: []types.DraftedOrder{}}
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		request, lines, err := s.lockVisibleRequest(txCtx, req.RequestID, "purchaseorder", plugincaps.ActionCreate)
		if err != nil {
			return err
		}
		out.Status = conv.AsString(request["status"])
		bySupplier, suppliers, err := requestOrderLines(req.Lines, lines)
		if err != nil {
			return err
		}
		if len(suppliers) == 0 {
			out.Orders = ordersOfLines(req.Lines, lines)
			return nil
		}
		if out.Status != requestSubmitted {
			return apperr.Conflict("the request is " + out.Status)
		}
		number := conv.AsString(request["request_number"])
		notes := strings.TrimSpace("From request " + number + ". " + conv.AsString(request["notes"]))
		neededBy := ""
		if day, err := conv.ParseDate(conv.AsString(request["needed_by"])); err == nil {
			neededBy = day.Format(time.DateOnly)
		}
		companyID := conv.AsString(request["company_id"])
		for _, supplierID := range suppliers {
			if _, err := (rfqHooks{deps: s.deps}).activeVendor(txCtx, supplierID); err != nil {
				return err
			}
			wanted := bySupplier[supplierID]
			suggestions := make([]types.PurchaseSuggestion, len(wanted))
			for i, w := range wanted {
				line := lines[w.Line]
				suggestions[i] = types.PurchaseSuggestion{
					ProductID: line.ProductID, VariantID: line.VariantID, Name: line.Description, SupplierID: supplierID, Quantity: w.Quantity,
				}
			}
			orderLines, err := s.supplierLines(txCtx, companyID, suggestions)
			if err != nil {
				return err
			}
			drafted, err := s.draftOrder(txCtx, companyID, orderDraft{
				id: uuid.NewString(), target: orderTarget{supplierID: supplierID, warehouseID: conv.AsString(request["warehouse_id"])},
				lines: orderLines, notes: notes, expectedAt: neededBy,
				payload: map[string]any{"purchase_request_id": conv.AsString(request["id"])},
			})
			if err != nil {
				return err
			}
			for _, w := range wanted {
				lines[w.Line].PurchaseOrderID, lines[w.Line].OrderNumber = drafted.ID, drafted.OrderNumber
			}
			out.Orders = append(out.Orders, *drafted)
		}
		changes := map[string]any{}
		if allOrdered(lines) {
			out.Status = requestOrdered
			changes["status"] = requestOrdered
			stampDecision(txCtx, s.deps.Now(txCtx), changes, "")
		}
		return s.writeRequest(txCtx, request, lines, changes)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// requestOrderLines checks which lines of the request are ordered and groups
// them by supplier. No suppliers: every line named is on an order already.
func requestOrderLines(wanted []types.OrderRequestLine, lines []types.RequestLine) (map[string][]types.OrderRequestLine, []string, error) {
	seen := map[int]bool{}
	ordered := 0
	for _, w := range wanted {
		if w.Line < 0 || w.Line >= len(lines) || seen[w.Line] {
			return nil, nil, apperr.Validation(fmt.Sprintf("line %d is not on this request, or is named twice", w.Line+1))
		}
		seen[w.Line] = true
		if lines[w.Line].PurchaseOrderID != "" {
			ordered++
		}
	}
	if ordered == len(wanted) {
		return nil, nil, nil
	}
	groups := map[string][]types.OrderRequestLine{}
	var suppliers []string
	for _, w := range wanted {
		line := lines[w.Line]
		if reference := cmp.Or(line.OrderNumber, line.PurchaseOrderID); reference != "" {
			return nil, nil, apperr.Conflict(fmt.Sprintf("line %d is already on %s", w.Line+1, reference))
		}
		if w.SupplierID = strings.TrimSpace(w.SupplierID); w.SupplierID == "" {
			return nil, nil, apperr.Validation(fmt.Sprintf("choose the supplier of line %d", w.Line+1))
		}
		if w.Quantity == 0 {
			w.Quantity = line.Quantity
		}
		if !rfqQuantityFitsOrder(w.Quantity) {
			return nil, nil, apperr.Validation(fmt.Sprintf("line %d needs a quantity above zero, with at most four decimal places", w.Line+1))
		}
		if _, seen := groups[w.SupplierID]; !seen {
			suppliers = append(suppliers, w.SupplierID)
		}
		groups[w.SupplierID] = append(groups[w.SupplierID], w)
	}
	return groups, suppliers, nil
}

func ordersOfLines(wanted []types.OrderRequestLine, lines []types.RequestLine) []types.DraftedOrder {
	out := []types.DraftedOrder{}
	byID := make(map[string]int)
	for _, w := range wanted {
		line := lines[w.Line]
		i, seen := byID[line.PurchaseOrderID]
		if !seen {
			i = len(out)
			byID[line.PurchaseOrderID] = i
			out = append(out, types.DraftedOrder{ID: line.PurchaseOrderID, OrderNumber: line.OrderNumber})
		}
		out[i].Lines++
	}
	return out
}

// supplierLines are the lines as the supplier sells them: in its own packs, at
// its listed price, where its list says so.
func (s *DomainService) supplierLines(ctx context.Context, companyID string, suggestions []types.PurchaseSuggestion) ([]types.ReorderLine, error) {
	if err := s.priceReorder(ctx, companyID, suggestions); err != nil {
		return nil, err
	}
	lines := plannedLines(suggestions)
	for i := range lines {
		if !suggestions[i].Listed {
			lines[i].UnitPrice = nil
		}
	}
	return lines, nil
}

// DecidePurchaseRequest declines, cancels or reopens a request. Declining one
// that is partly ordered closes it: the rest is not ordered. Reopening frees
// the lines whose order was cancelled or deleted.
func (s *DomainService) DecidePurchaseRequest(ctx context.Context, req types.DecideRequestRequest) (map[string]any, error) {
	action, reason := strings.ToLower(strings.TrimSpace(req.Action)), strings.TrimSpace(req.Reason)
	if len([]rune(reason)) > 1000 {
		return nil, apperr.Validation("the reason has at most 1000 characters")
	}
	status := ""
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		request, lines, err := s.lockVisibleRequest(txCtx, req.RequestID, purchaseRequestResource, plugincaps.ActionEdit)
		if err != nil {
			return err
		}
		changes := map[string]any{}
		stored := conv.AsString(request["status"])
		if action != "cancel" || !wroteRequest(txCtx, request) {
			if err := s.authz.CheckPermission(txCtx, purchaseRequestResource, plugincaps.ActionApprove); err != nil {
				return err
			}
		}
		switch action {
		case "decline":
			if reason == "" {
				return apperr.Validation("say why the request is declined").WithDetails(map[string]any{"field": "reason"})
			}
			if status = requestDeclined; anyOrdered(lines) {
				status = requestOrdered
			}
		case "cancel":
			if status = requestCancelled; anyOrdered(lines) {
				return apperr.Conflict("part of this request is already ordered; decline what is left instead")
			}
		case "reopen":
			if stored == requestSubmitted {
				return apperr.Conflict("the request is open already")
			}
			if err := s.freeRequestLines(txCtx, lines); err != nil {
				return err
			}
			if allOrdered(lines) {
				return apperr.Conflict("every line of this request is on a purchase order; cancel the order first")
			}
			status = requestSubmitted
		default:
			return apperr.Validation("action must be one of: decline, cancel, reopen")
		}
		if action != "reopen" && stored != requestSubmitted {
			return apperr.Conflict("the request is already " + stored)
		}
		changes["status"] = status
		stampDecision(txCtx, s.deps.Now(txCtx), changes, reason)
		return s.writeRequest(txCtx, request, lines, changes)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"status": status}, nil
}

// freeRequestLines takes the lines off orders that will bring nothing.
func (s *DomainService) freeRequestLines(ctx context.Context, lines []types.RequestLine) error {
	if !anyOrdered(lines) {
		return nil
	}
	refs := make([]plugincaps.EntityRef, len(lines))
	for i, line := range lines {
		refs[i] = plugincaps.EntityRef{Entity: types.EntityPurchaseOrder, ID: line.PurchaseOrderID}
	}
	orders, err := plugincaps.GetEach(ctx, s.deps.CRUD, refs)
	if err != nil {
		return err
	}
	for i, ref := range refs {
		if ref.ID == "" {
			continue
		}
		order := orders[ref]
		if status := strings.ToLower(conv.AsString(order["status"])); order == nil || order["deleted_at"] != nil || status == "cancelled" || status == "rejected" {
			lines[i].PurchaseOrderID, lines[i].OrderNumber = "", ""
		}
	}
	return nil
}

// stampDecision writes who settled the request, when and why. A reopened one
// is not settled.
func stampDecision(ctx context.Context, now time.Time, changes map[string]any, reason string) {
	if changes["status"] == requestSubmitted {
		changes["decided_by"], changes["decided_at"], changes["decision_reason"] = nil, nil, nil
		return
	}
	changes["decided_at"] = now.UTC()
	changes["decided_by"], changes["decision_reason"] = nil, nil
	if userID := tenant.FromContext(ctx).UserID; userID != "" {
		changes["decided_by"] = userID
	}
	if reason != "" {
		changes["decision_reason"] = reason
	}
}

// writeRequest stores what an action changed, past the entity's own rules, and
// publishes it: a request that is only partly ordered keeps its status.
func (s *DomainService) writeRequest(ctx context.Context, before map[string]any, lines []types.RequestLine, changes map[string]any) error {
	id := conv.AsString(before["id"])
	if err := storeLines(changes, lines); err != nil {
		return err
	}
	stored, err := s.deps.CRUD.Update(ctx, types.EntityPurchaseRequest, id, changes)
	if err != nil {
		return err
	}
	after := maps.Clone(changes)
	maps.Copy(after, stored)
	return crud.PublishUpdated(ctx, types.EntityPurchaseRequest, id, before, after)
}
