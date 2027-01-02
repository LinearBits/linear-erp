package service

import (
	"context"
	"strings"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// decidedRmaStatuses end a request's review: its lines are what was approved
// or rejected.
var decidedRmaStatuses = map[string]bool{
	rmatypes.StatusApproved: true, rmatypes.StatusRejected: true, rmatypes.StatusReceived: true, rmatypes.StatusClosed: true,
}

// rmaItemFrozenFields say what a line returns. They cannot change once the
// request is decided; the line's condition, disposition and status record
// the inspection and stay editable.
var rmaItemFrozenFields = []string{"rma_request_id", "product_id", "product_variant_id", "quantity", "unit_price", "line_total"}

// RmaItemConfig wires the generic RmaItem writes: the payload normalizers,
// and the rule that a decided request keeps the lines it was decided on.
func (s *Service) RmaItemConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = s.NormalizeItemCreate
		cfg.NormalizeUpdate = s.normalizeItemUpdate
		cfg.BeforeCreate = s.guardItemCreate
		cfg.BeforeUpdate = s.guardItemUpdate
		cfg.BeforeDelete = s.guardItemDelete
	}
}

// normalizeItemUpdate prices an edit that changes only a line's quantity or
// only its unit price with the stored other one: the edit form sends just
// what changed, and the line total follows either.
func (s *Service) normalizeItemUpdate(ctx context.Context, id string, data map[string]any) error {
	if data != nil {
		_, hasPrice := data["unit_price"]
		_, hasQty := data["quantity"]
		_, hasProduct := data["product_id"]
		_, hasVariant := data["product_variant_id"]
		if hasPrice != hasQty || hasProduct || hasVariant {
			stored, err := s.deps.CRUD.Get(ctx, rmatypes.EntityRmaItem, id)
			if err != nil {
				return err
			}
			if stored == nil {
				return apperr.NotFound(rmatypes.EntityRmaItem, id)
			}
			if hasPrice != hasQty {
				if hasQty {
					data["unit_price"] = stored["unit_price"]
				} else {
					data["quantity"] = stored["quantity"]
				}
			}
			if (hasProduct && !sameRmaItemValue(data["product_id"], stored["product_id"])) ||
				(hasVariant && !sameRmaItemValue(data["product_variant_id"], stored["product_variant_id"])) {
				data["source_line"] = nil
			}
		}
	}
	if err := NormalizeRmaItemUpdate(ctx, data); err != nil {
		return err
	}
	return s.fillLineProduct(ctx, data)
}

func (s *Service) guardItemCreate(ctx context.Context, data map[string]any) error {
	status, err := s.itemRequestStatus(ctx, data)
	if err != nil {
		return err
	}
	if decidedRmaStatuses[status] {
		return apperr.Conflict("lines cannot be added to an RMA request once it is " + status)
	}
	return nil
}

func (s *Service) guardItemUpdate(ctx context.Context, id string, merged map[string]any) error {
	stored, err := s.deps.CRUD.Get(ctx, rmatypes.EntityRmaItem, id)
	if err != nil {
		return err
	}
	if stored == nil {
		return apperr.NotFound(rmatypes.EntityRmaItem, id)
	}
	status, err := s.itemRequestStatus(ctx, stored)
	if err != nil {
		return err
	}
	if decidedRmaStatuses[status] {
		if status == rmatypes.StatusClosed {
			return apperr.Conflict("lines of a closed RMA request cannot be changed")
		}
		for _, f := range rmaItemFrozenFields {
			if !sameRmaItemValue(merged[f], stored[f]) {
				return apperr.Conflict(f + " of a line cannot change once its RMA request is " + status)
			}
		}
		return nil
	}
	// Another product is another line of the sale or invoice, or none of them.
	if !sameRmaItemValue(merged["product_id"], stored["product_id"]) || !sameRmaItemValue(merged["product_variant_id"], stored["product_variant_id"]) {
		merged["source_line"] = nil
	}
	// A line moved to another request joins it as a new line would.
	if conv.AsString(merged["rma_request_id"]) != conv.AsString(stored["rma_request_id"]) {
		return s.guardItemCreate(ctx, merged)
	}
	return nil
}

func (s *Service) guardItemDelete(ctx context.Context, id string) error {
	stored, err := s.deps.CRUD.Get(ctx, rmatypes.EntityRmaItem, id)
	if err != nil || stored == nil {
		return err
	}
	status, err := s.itemRequestStatus(ctx, stored)
	if err != nil {
		return err
	}
	if decidedRmaStatuses[status] {
		return apperr.Conflict("lines cannot be removed from an RMA request once it is " + status)
	}
	return nil
}

// itemRequestStatus locks the line's request, so a decision cannot land while
// the line is written, and returns its status.
func (s *Service) itemRequestStatus(ctx context.Context, item map[string]any) (string, error) {
	id := strings.TrimSpace(conv.AsString(item["rma_request_id"]))
	if id == "" {
		return "", nil
	}
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, rmatypes.EntityRmaRequest, map[string]any{"id": id, "__skip_total": true}, 1, 0)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", apperr.Validation("rma_request_id is not an RMA request of this company")
	}
	return strings.ToLower(strings.TrimSpace(conv.AsString(rows[0]["status"]))), nil
}

// sameRmaItemValue compares a stored column with its patched value: numbers
// by value (a form resends "2" for the stored 2.0000), the rest as text.
func sameRmaItemValue(a, b any) bool {
	fa, okA := conv.AsFloat64(a)
	fb, okB := conv.AsFloat64(b)
	if okA && okB {
		return fa == fb
	}
	return strings.TrimSpace(conv.AsString(a)) == strings.TrimSpace(conv.AsString(b))
}
