package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// invoiceCostCenter checks the cost center chosen on a new invoice, bill or
// credit note. A credit note that names none takes the one of the invoice it
// credits, so the credit comes off where the income or the cost was booked.
func (s *DefaultService) invoiceCostCenter(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(doc["tenant_id"]), crud.Stringify(doc["company_id"]))
	if err != nil {
		return err
	}
	if chosen := strings.TrimSpace(crud.Stringify(doc["cost_center_id"])); chosen != "" {
		doc["cost_center_id"] = chosen
		return s.checkCostCenters(ctx, resolved.TenantID, resolved.CompanyID, chosen)
	}
	delete(doc, "cost_center_id")
	creditedID := strings.TrimSpace(crud.Stringify(doc["credited_invoice_id"]))
	if !kind.IsCredit() || creditedID == "" {
		return nil
	}
	credited, err := hookRow(s.Repo().Get(ctx, "Invoice", creditedID))
	if err != nil {
		return fmt.Errorf("load credited invoice: %w", err)
	}
	if credited != nil && rowInScope(credited, resolved.TenantID, resolved.CompanyID) {
		if center := crud.Stringify(credited["cost_center_id"]); center != "" {
			doc["cost_center_id"] = center
		}
	}
	return nil
}

// fillInvoiceCostCenter gives an invoice being issued without a cost center
// the one of its warehouse. The document keeps it, so its revenue, the cost of
// its goods, revenue recognised later and its credit notes all go to the same
// place even when the default changes.
func (s *DefaultService) fillInvoiceCostCenter(ctx context.Context, doc map[string]any) error {
	if crud.Stringify(doc["cost_center_id"]) != "" {
		return nil
	}
	warehouse := crud.Stringify(doc["warehouse_id"])
	if warehouse == "" {
		var ids []string
		for _, line := range decodeCreditLines(doc["items"]) {
			if line.ProductID != "" {
				ids = append(ids, line.WarehouseID)
			}
		}
		warehouse = plugincaps.OneWarehouse(ids...)
	}
	if warehouse == "" {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(doc["tenant_id"]), crud.Stringify(doc["company_id"]))
	if err != nil {
		return err
	}
	resolver, err := s.newCostCenterResolver(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	center, err := resolver.resolve(ctx, plugincaps.CostSource{WarehouseID: warehouse})
	if err != nil || center == "" {
		return err
	}
	doc["cost_center_id"] = center
	return nil
}

// expenseCostSource is where an expense was spent: the cost center chosen on
// it, else the department of the employee who paid, else the till petty cash
// came from.
func expenseCostSource(expense map[string]any) plugincaps.CostSource {
	raw, _ := expense["raw_payload"].(map[string]any)
	return plugincaps.CostSource{
		CostCenterID: crud.Stringify(expense["cost_center_id"]),
		EmployeeID:   crud.Stringify(expense["paid_by"]),
		RegisterID:   crud.Stringify(raw["register_id"]),
	}
}

// GetCostCenterDefaults lists the warehouses and tills booked to a cost center.
func (s *DefaultService) GetCostCenterDefaults(ctx context.Context, _ struct{}) (*types.CostCenterDefaults, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	rows, err := s.financeRepo.CostCenterDefaults(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []types.CostCenterDefault{}
	}
	return &types.CostCenterDefaults{Defaults: rows}, nil
}

// SetCostCenterDefault books a warehouse's or a till's postings to a cost
// center from now on, or to none. Entries posted before keep the cost center
// they were posted with.
func (s *DefaultService) SetCostCenterDefault(ctx context.Context, req types.CostCenterDefault) (*types.CostCenterDefaults, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	entity := map[string]string{types.CostSourceWarehouse: "Warehouse", types.CostSourceRegister: "Register"}[req.SourceType]
	if entity == "" {
		return nil, apperr.Validation("source_type must be warehouse or register")
	}
	req.SourceID, req.CostCenterID = strings.TrimSpace(req.SourceID), strings.TrimSpace(req.CostCenterID)
	if req.SourceID == "" {
		return nil, apperr.Validation("source_id is required")
	}
	row, err := s.Repo().Get(ctx, entity, req.SourceID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("load %s: %w", req.SourceType, err)
	}
	if row == nil || !rowInScope(row, resolved.TenantID, resolved.CompanyID) {
		return nil, apperr.NotFound(entity, req.SourceID)
	}
	if err := s.checkCostCenters(ctx, resolved.TenantID, resolved.CompanyID, req.CostCenterID); err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.financeRepo.SetCostCenterDefault(txCtx, resolved.TenantID, resolved.CompanyID, req, resolved.UserID); err != nil {
			return err
		}
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, entity, req.SourceID, "cost_center_default",
			map[string]any{"cost_center_id": req.CostCenterID})
	})
	if err != nil {
		return nil, err
	}
	return s.GetCostCenterDefaults(ctx, struct{}{})
}
