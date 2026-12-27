package service

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Create also accepts a complete draft from Purchasing. Header-only callers
// can continue adding items through the existing line service.
func (s *DefaultService) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	raw, supplied := data["items"]
	if !supplied {
		return s.CompositeService.Create(ctx, data)
	}
	items, err := decodeLines[map[string]any](raw, "items")
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, apperr.Validation("add at least one purchase order line")
	}
	header := maps.Clone(data)
	delete(header, "items")
	var result map[string]any
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		supplierID := strings.TrimSpace(conv.AsString(header["supplier_id"]))
		if _, err := (rfqHooks{deps: s.deps}).activeVendor(txCtx, supplierID); err != nil {
			return err
		}
		scope, err := tenant.ResolveScope(txCtx, conv.AsString(header["tenant_id"]), conv.AsString(header["company_id"]))
		if err != nil {
			return err
		}
		needsCurrency := strings.TrimSpace(conv.AsString(header["currency"])) == ""
		needsTerms := strings.TrimSpace(conv.AsString(header["payment_terms"])) == ""
		if needsCurrency || needsTerms {
			vendor, err := s.deps.CRUD.Get(txCtx, "Vendor", supplierID)
			if err != nil {
				return err
			}
			// An order raised without terms (an awarded RFQ, a reorder
			// draft) follows the supplier's.
			if terms := strings.TrimSpace(conv.AsString(vendor["payment_terms"])); needsTerms && terms != "" {
				header["payment_terms"] = terms
			}
			if needsCurrency {
				currency := strings.TrimSpace(conv.AsString(vendor["currency"]))
				if currency == "" {
					currency, err = plugincaps.CompanyCurrency(txCtx, s.deps.CRUD, scope.CompanyID)
					if err != nil {
						return err
					}
				}
				header["currency"] = currency
			}
		}
		if conv.AsString(header["issued_at"]) == "" {
			header["issued_at"] = companyday.TodayString(txCtx, s.deps.CRUD, scope.CompanyID, s.deps.Now(txCtx))
		}
		// The order is announced below, once its lines are in its totals: a
		// rule on new orders then reads what it comes to.
		order, err := s.CompositeService.Create(crud.WithOwnRecordEvent(txCtx), header)
		if err != nil {
			return err
		}
		id := conv.AsString(order["id"])
		lineCtx := context.WithValue(txCtx, deferOrderTotalsKey{}, id)
		for i, item := range items {
			line := map[string]any{"purchase_order_id": id}
			for _, key := range []string{"product_id", "product_variant_id", "description", "quantity", "unit_price", "discount_amount",
				packs.FieldUnit, packs.FieldSize, packs.FieldQuantity, packs.FieldPrice} {
				if v, ok := item[key]; ok {
					line[key] = v
				}
			}
			if _, err := s.items.Create(lineCtx, line); err != nil {
				return fmt.Errorf("purchase order line %d: %w", i+1, err)
			}
		}
		if err := s.hooks.refreshTotals(lineCtx, id); err != nil {
			return err
		}
		created, err := s.deps.CRUD.Get(txCtx, "PurchaseOrder", id)
		if err != nil {
			return err
		}
		if err := crud.PublishCreated(txCtx, "PurchaseOrder", id, created); err != nil {
			return err
		}
		// With what a rule filled in.
		result, err = s.deps.CRUD.Get(txCtx, "PurchaseOrder", id)
		return err
	})
	return result, err
}
