package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A purchase request is goods someone needs who does not buy. It is written
// and changed while submitted; orderPurchaseRequest raises its orders and
// decidePurchaseRequest declines, cancels or reopens it.
const (
	requestSubmitted = "submitted"
	requestOrdered   = "ordered"
	requestDeclined  = "declined"
	requestCancelled = "cancelled"

	purchaseRequestResource = "purchaserequest"
	maxRequestLines         = 200
)

var purchaseRequestDecisionFields = []string{"decided_by", "decided_at", "decision_reason"}

type requestHooks struct {
	deps pluginkit.ServiceDeps
}

// NewPurchaseRequestService builds the purchase request CRUD service.
func NewPurchaseRequestService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	h := requestHooks{deps: deps}
	cfg := crud.EntityConfigFor(types.EntityPurchaseRequest, "purchasing")
	cfg.NormalizeCreate = h.normalizeCreate
	cfg.NormalizeUpdate = h.normalizeUpdate
	cfg.BeforeDelete = h.beforeDelete
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func (h requestHooks) normalizeCreate(ctx context.Context, data map[string]any) error {
	for _, field := range purchaseRequestDecisionFields {
		delete(data, field)
	}
	data["status"] = requestSubmitted
	if err := h.normalizeFields(ctx, data); err != nil {
		return err
	}
	if err := h.normalizeLines(ctx, data); err != nil {
		return err
	}
	return docnumber.Assign(ctx, h.deps.DB, data, "request_number", "purchase_request", "PR")
}

func (h requestHooks) normalizeUpdate(ctx context.Context, id string, patch map[string]any) error {
	current, err := h.lock(ctx, id)
	if err != nil {
		return err
	}
	if number, sent := patch["request_number"]; sent && conv.AsString(number) != conv.AsString(current["request_number"]) {
		return apperr.Validation("request_number is server-assigned and cannot be changed")
	}
	status := conv.AsString(current["status"])
	if next, sent := patch["status"]; sent && conv.AsString(next) != status {
		return apperr.Validation("order, decline or cancel a purchase request with its own actions")
	}
	delete(patch, "status")
	for _, field := range purchaseRequestDecisionFields {
		delete(patch, field)
	}
	if status != requestSubmitted {
		return apperr.Conflict("the request is " + status + " and cannot change")
	}
	if err := h.normalizeFields(ctx, patch); err != nil {
		return err
	}
	if _, sent := patch["items"]; !sent {
		return nil
	}
	if len(entitypolicy.ChangedFields(current, patch, []string{"items"})) == 0 {
		delete(patch, "items")
		return nil
	}
	lines, err := decodeLines[types.RequestLine](current["items"], "items")
	if err != nil {
		return err
	}
	if anyOrdered(lines) {
		return apperr.Conflict("part of this request is already ordered, so its lines cannot change")
	}
	return h.normalizeLines(ctx, patch)
}

func (h requestHooks) beforeDelete(ctx context.Context, id string) error {
	current, err := h.lock(ctx, id)
	if err != nil {
		return err
	}
	lines, err := decodeLines[types.RequestLine](current["items"], "items")
	if err != nil {
		return err
	}
	if anyOrdered(lines) {
		return apperr.Conflict("this request is already on a purchase order and cannot be deleted")
	}
	return nil
}

func (h requestHooks) normalizeFields(ctx context.Context, data map[string]any) error {
	if err := checkActiveWarehouse(ctx, h.deps.CRUD, data); err != nil {
		return err
	}
	raw, sent := data["needed_by"]
	if !sent {
		return nil
	}
	value := strings.TrimSpace(conv.AsString(raw))
	if value == "" {
		data["needed_by"] = nil
		return nil
	}
	day, err := conv.ParseDate(value)
	if err != nil {
		return apperr.Validation("needed_by must be a date").WithDetails(map[string]any{"field": "needed_by"})
	}
	data["needed_by"] = day.Format(time.DateOnly)
	return nil
}

func (h requestHooks) normalizeLines(ctx context.Context, data map[string]any) error {
	lines, err := decodeLines[types.RequestLine](data["items"], "items")
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return apperr.Validation("a purchase request needs at least one line")
	}
	if len(lines) > maxRequestLines {
		return apperr.Validation(fmt.Sprintf("a purchase request has at most %d lines", maxRequestLines))
	}
	items := make([]map[string]any, len(lines))
	for i := range lines {
		l := &lines[i]
		l.ProductID, l.VariantID, l.Description = strings.TrimSpace(l.ProductID), strings.TrimSpace(l.VariantID), strings.TrimSpace(l.Description)
		l.PurchaseOrderID, l.OrderNumber = "", ""
		if l.ProductID == "" {
			return apperr.Validation(fmt.Sprintf("line %d needs a product", i+1))
		}
		if !rfqQuantityFitsOrder(l.Quantity) {
			return apperr.Validation(fmt.Sprintf("line %d needs a quantity above zero, with at most four decimal places", i+1))
		}
		items[i] = map[string]any{"product_id": l.ProductID, "product_variant_id": l.VariantID, "description": l.Description}
	}
	if err := requireOrderableProducts(ctx, h.deps.CRUD, items); err != nil {
		return err
	}
	for i, item := range items {
		lines[i].Description = conv.AsString(item["description"])
	}
	return storeLines(data, lines)
}

func (h requestHooks) lock(ctx context.Context, id string) (map[string]any, error) {
	if strings.TrimSpace(id) == "" {
		return nil, apperr.Validation("purchase_request_id is required")
	}
	rows, _, err := h.deps.CRUD.ListForUpdate(ctx, types.EntityPurchaseRequest, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("purchase request", id)
	}
	return rows[0], nil
}

func anyOrdered(lines []types.RequestLine) bool {
	for _, line := range lines {
		if line.PurchaseOrderID != "" {
			return true
		}
	}
	return false
}

func allOrdered(lines []types.RequestLine) bool {
	for _, line := range lines {
		if line.PurchaseOrderID == "" {
			return false
		}
	}
	return true
}

// lockVisibleRequest locks a request the caller may work on: it is for one of
// the branches where they hold resource:action, or their own.
func (s *DomainService) lockVisibleRequest(ctx context.Context, id, resource, action string) (map[string]any, []types.RequestLine, error) {
	request, err := (requestHooks{deps: s.deps}).lock(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, nil, err
	}
	branches, limited := plugincaps.BranchLimit(ctx, s.authz, resource, action)
	if limited && !containsString(branches, conv.AsString(request["warehouse_id"])) && !wroteRequest(ctx, request) {
		return nil, nil, apperr.NotFound("purchase request", id)
	}
	lines, err := decodeLines[types.RequestLine](request["items"], "items")
	return request, lines, err
}

func wroteRequest(ctx context.Context, request map[string]any) bool {
	userID := tenant.FromContext(ctx).UserID
	return userID != "" && conv.AsString(request["created_by_id"]) == userID
}
