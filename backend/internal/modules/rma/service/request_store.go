package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxRmaReason = 1000

// receivedPart is what arrived of one line in one condition, and where it
// goes. Adjustments are the stock adjustments that took it out of stock again.
type receivedPart struct {
	Quantity      float64                 `json:"quantity"`
	Condition     string                  `json:"condition"`
	Disposition   string                  `json:"disposition"`
	SerialNumbers []string                `json:"serial_numbers,omitempty"`
	Batches       []plugincaps.StockBatch `json:"batches,omitempty"`
	Adjustments   []partAdjustment        `json:"adjustments,omitempty"`
}

type partAdjustment struct {
	ID     string `json:"id"`
	Number string `json:"number"`
}

// withLockedRequest runs fn in one transaction on the company's request, with
// its row locked and its lines.
func (s *Service) withLockedRequest(ctx context.Context, id string, fn func(ctx context.Context, request map[string]any, items []map[string]any) error) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return apperr.Validation("RMA request is required")
	}
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.deps.CRUD.ListForUpdate(txCtx, rmatypes.EntityRmaRequest, companyFilter(txCtx, map[string]any{"id": id}), 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound("RMA request", id)
		}
		items, err := s.requestItems(txCtx, id)
		if err != nil {
			return err
		}
		return fn(txCtx, rows[0], items)
	})
}

func (s *Service) requestItems(ctx context.Context, id string) ([]map[string]any, error) {
	return s.deps.CRUD.ListData(ctx, rmatypes.EntityRmaItem, companyFilter(ctx, map[string]any{"rma_request_id": id}), 500, 0)
}

func companyFilter(ctx context.Context, filters map[string]any) map[string]any {
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	filters["__skip_total"] = true
	return filters
}

// writeRequest saves patch on a locked request and announces it. A step back to
// approved is no new approval: it is told as a status that moved, and the event
// of an approval is not sent again.
func (s *Service) writeRequest(ctx context.Context, before, patch map[string]any, verb string) (map[string]any, error) {
	id := conv.AsString(before["id"])
	patch["updated_at"] = s.currentTime(ctx)
	if user := strings.TrimSpace(tenant.FromContext(ctx).UserID); user != "" {
		patch["updated_by_id"] = user
	}
	after, err := s.deps.CRUD.Update(ctx, rmatypes.EntityRmaRequest, id, patch)
	if err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "rma.request."+verb, rmatypes.EntityRmaRequest, id, verb)
	if verb == "reopen" || verb == "receive_undone" {
		return after, events.PublishDomainEvent(rulehooks.WithBefore(ctx, before), nil, s.deps.Outbox, events.EntityStatusChanged,
			conv.AsString(before["tenant_id"]), conv.AsString(before["company_id"]), id, rmatypes.EntityRmaRequest,
			events.MarkRecordChange(maps.Clone(after), events.RecordUpdated, requestStatus(before), requestStatus(after)))
	}
	return after, crud.PublishUpdated(ctx, rmatypes.EntityRmaRequest, id, before, after)
}

// writeItem saves patch on a line of a locked request and announces it.
func (s *Service) writeItem(ctx context.Context, item, patch map[string]any) error {
	id := conv.AsString(item["id"])
	patch["updated_at"] = s.currentTime(ctx)
	stored, err := s.deps.CRUD.Update(ctx, rmatypes.EntityRmaItem, id, patch)
	if err != nil {
		return err
	}
	return crud.PublishUpdated(ctx, rmatypes.EntityRmaItem, id, item, stored)
}

func requestStatus(request map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(request["status"])))
}

func requestSource(request map[string]any) plugincaps.ReturnSource {
	return plugincaps.ReturnSource{
		SaleID: strings.TrimSpace(conv.AsString(request["sale_id"])), InvoiceID: strings.TrimSpace(conv.AsString(request["invoice_id"])),
	}
}

func partsOf(item map[string]any) ([]receivedPart, error) {
	raw := conv.ExtractItems(item["received"])
	if len(raw) == 0 {
		return nil, nil
	}
	var parts []receivedPart
	if err := conv.ToStruct(raw, &parts); err != nil {
		return nil, apperr.Internal("what arrived of a return request's line cannot be read", err)
	}
	return parts, nil
}

func itemName(item map[string]any) string {
	if name := strings.TrimSpace(conv.AsString(item["product_name"])); name != "" {
		return name
	}
	return "a line"
}

func givenReason(reason, missing string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", apperr.Validation(missing)
	}
	if len([]rune(reason)) > maxRmaReason {
		return "", apperr.Validation("keep the reason under 1000 characters")
	}
	return reason, nil
}
