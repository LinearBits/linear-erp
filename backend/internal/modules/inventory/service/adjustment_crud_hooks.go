package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Creating a StockAdjustment (the adjustStock function, the adjustments page,
// an import) moves the stock at the product's average cost and books the
// value against the inventory adjustment account, in the create's
// transaction (status posted). Above the user's role limit it waits for
// approval instead (status pending_approval, stock_adjustment_approval.go).
// An adjustment is never edited or deleted; a correction is a new, opposite
// adjustment.

// stockAdjustmentLedgerFields are what a posted adjustment's stock and journal
// were made from. raw_payload carries the serials, batch and expiry a pending
// adjustment moves when it is approved, so it is locked with them.
var stockAdjustmentLedgerFields = []string{
	"adjustment_number", "product_id", "product_variant_id", "warehouse_id", "adjustment_type", "quantity", "performed_by", "approved_by", "status", "raw_payload",
	"source_type", "source_id",
}

// assignStockAdjustmentNumber gives an adjustment without a number the
// company's next ADJ-000001 number, in the create's transaction.
func (s *DefaultService) assignStockAdjustmentNumber(ctx context.Context, data map[string]any) error {
	if strings.TrimSpace(conv.AsString(data["adjustment_number"])) != "" {
		return nil
	}
	number, err := s.adjustmentNumber(ctx, conv.AsString(data["tenant_id"]), conv.AsString(data["company_id"]))
	if err != nil {
		return err
	}
	data["adjustment_number"] = number
	return nil
}

// nextStockAdjustmentNumber allocates the company's next ADJ number that no
// live adjustment holds. The form keeps a number typed by hand, so one can
// already hold the series' next value; taking it would fail the unique index
// and roll the series back with the create, refusing every later adjustment.
func nextStockAdjustmentNumber(ctx context.Context, q db.DBTX, tenantID, companyID string) (string, error) {
	if tx := db.TxFromContext(ctx); tx != nil {
		q = tx
	}
	for range 1000 {
		number, err := docnumber.NextFormatted(ctx, q, tenantID, companyID, "stock_adjustment", "ADJ")
		if err != nil {
			return "", err
		}
		var taken bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_adjustments
			WHERE tenant_id = $1::uuid AND company_id = $2 AND adjustment_number = $3 AND deleted_at IS NULL)`,
			tenantID, companyID, number).Scan(&taken); err != nil {
			return "", fmt.Errorf("check adjustment number: %w", err)
		}
		if !taken {
			return number, nil
		}
	}
	return "", apperr.Conflict("no free adjustment number: enter one")
}

func (s *DefaultService) stockAdjustmentBeforeCreateHook(ctx context.Context, data map[string]any) error {
	// Approval is recorded by the server, never taken from the requester's
	// own payload (a terminal user could otherwise self-approve a write-off).
	delete(data, "approved_by")
	if _, ok := data["items"]; ok {
		return apperr.Validation("a stock adjustment is for one product; count several products with a stock count")
	}
	adj := pendingStockAdjustment{
		id:             conv.AsString(data["id"]),
		number:         conv.AsString(data["adjustment_number"]),
		productID:      strings.TrimSpace(conv.AsString(data["product_id"])),
		variantID:      strings.TrimSpace(conv.AsString(data["product_variant_id"])),
		warehouseID:    strings.TrimSpace(conv.AsString(data["warehouse_id"])),
		adjustmentType: strings.TrimSpace(conv.AsString(data["adjustment_type"])),
		qty:            conv.ToFloat64(data["quantity"]),
		reason:         conv.AsString(data["reason"]),
		serials:        trackingSerialsField(data["serial_numbers"]),
		batchNumber:    conv.AsString(data["batch_number"]),
		expiryDate:     conv.AsString(data["expiry_date"]),
	}
	if v, supplied := data["unit_cost"]; supplied {
		cost, ok := conv.AsFloat64(v)
		if !strings.EqualFold(adj.adjustmentType, openingStockAdjustmentType) {
			return apperr.Validation("unit_cost is only accepted for opening stock")
		}
		if !ok || cost < 0 || !validate.NumericFitsScale(cost, 10, 4) {
			return apperr.Validation("opening unit_cost must be non-negative and fit numeric(14,4)")
		}
		adj.openingUnitCost = &cost
	}
	for _, f := range []string{"serial_numbers", "batch_number", "expiry_date", "status", "unit_cost"} {
		delete(data, f)
	}
	switch {
	case adj.productID == "" || adj.warehouseID == "" || adj.adjustmentType == "":
		return apperr.Validation("product_id, warehouse_id and adjustment_type are required")
	case math.IsNaN(adj.qty) || math.IsInf(adj.qty, 0):
		return apperr.Validation("quantity must be a finite number")
	case adj.qty == 0:
		return apperr.Validation("quantity must be non-zero")
	case adj.qty < 0:
		// The sign comes from adjustment_type; a negative magnitude is an
		// inconsistent request rather than a decrease.
		return apperr.Validation("quantity must be positive; use adjustment_type to decrease stock")
	case !plugincaps.StockQuantityFitsScale(adj.qty):
		return apperr.Validation("quantity must fit the stock ledger's four-decimal precision")
	}
	if _, known := adjustmentTypeSign(adj.adjustmentType); !known {
		return apperr.Validation("adjustment_type must be one of add, opening, receive, return, found (increase) or remove, damaged, lost, stolen, expired, write_off, internal_use, supplier_return (decrease)")
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(data["tenant_id"]), conv.AsString(data["company_id"]))
	if err != nil {
		return err
	}
	// Refuse an invalid tracking selection or foreign warehouse before routing approval.
	tracked := adj.trackedMove()
	if _, err := s.checkTrackedSelection(ctx, &tracked); err != nil {
		return err
	}
	if _, err := s.ownedWarehouseName(ctx, resolved.TenantID, resolved.CompanyID, adj.warehouseID); err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	requester := strings.TrimSpace(scope.UserID)

	limits, err := s.auth.CheckPermissionWithLimits(ctx, "stocklevel", plugincaps.ActionEdit)
	if err != nil {
		return err
	}
	if !limits.CanAdjustStock {
		return apperr.Forbidden("role does not allow stock adjustments")
	}
	if limits, err = s.withCompanyAdjustmentLimit(ctx, resolved, limits); err != nil {
		return err
	}

	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	var estimatedValue float64
	if adj.openingUnitCost != nil {
		estimatedValue = *adj.openingUnitCost * adj.qty
	} else if s.deps.CRUD != nil {
		unitCost, costErr := s.averageUnitCost(ctx, adj.productID, adj.variantID)
		if costErr != nil {
			return costErr
		}
		estimatedValue = unitCost * adj.qty
	}
	policyOutcome, err := evaluateStockAdjustmentPolicy(policyCtx, stockChange{
		quantity: adj.delta(), valueAtCost: estimatedValue, adjustmentType: adj.adjustmentType, reason: adj.reason,
		requesterRole: scope.Role, roleLimit: limits.MaxStockAdjustment,
	})
	if err != nil {
		return err
	}
	needsApproval := policyOutcome.needsApproval(adj.qty)
	var asked policyApproval
	if needsApproval && policyOutcome.own {
		asked = policyApproval{needed: true, reason: policyOutcome.reason}
	}

	if adj.variantID != "" {
		data["product_variant_id"] = adj.variantID
	} else {
		delete(data, "product_variant_id") // a foreign key: empty is not "no variant"
	}
	data["quantity"] = adj.qty
	data["performed_by"] = requester
	if raw := adj.postingPayload(data["raw_payload"]); raw != nil {
		data["raw_payload"] = raw
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}

	if needsApproval {
		if strings.EqualFold(adj.adjustmentType, openingStockAdjustmentType) {
			if err := s.checkOpeningStockHistory(ctx, resolved, adj.productID, adj.variantID, adj.warehouseID, tracked.batchNumber); err != nil {
				return err
			}
		}
		pending, err := s.submitStockAdjustment(ctx, resolved, adj, scope.Role, int(policyOutcome.maxQty), asked)
		if err != nil {
			return err
		}
		if pending {
			if asked.needed {
				data["raw_payload"] = withPolicyApproval(data["raw_payload"], asked)
			}
			data["status"] = stockAdjustmentPendingApproval
			return nil
		}
	}
	if err := s.postStockAdjustment(ctx, resolved, adj); err != nil {
		return err
	}
	data["status"] = stockAdjustmentPosted
	data["approved_by"] = requester
	return nil
}

func (s *DefaultService) stockAdjustmentBeforeUpdateHook(ctx context.Context, id string, data map[string]any) error {
	stored, err := s.Repo().Get(ctx, "StockAdjustment", id)
	if err != nil || stored == nil {
		return err
	}
	for _, f := range stockAdjustmentLedgerFields {
		v, ok := data[f]
		if !ok || sameFieldValue(v, stored[f]) {
			continue
		}
		return apperr.Validation(f + " of a stock adjustment cannot be changed; post a new adjustment to correct it")
	}
	return nil
}

func stockAdjustmentBeforeDeleteHook(context.Context, string) error {
	return apperr.Validation("a posted stock adjustment cannot be deleted; post a new adjustment to correct it")
}

// trackingSerialsField reads a serial list sent as an array (or one string).
func trackingSerialsField(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, conv.AsString(x))
		}
		return out
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		return strings.Split(t, ",")
	}
	return nil
}
