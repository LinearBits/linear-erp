package service

import (
	"context"
	"strings"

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
