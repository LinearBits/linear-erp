package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// guardTaxExempt validates a save's tax_exempt: true or false, and changed
// only by someone who approves orders (a manager or administrator), since an
// exempt customer's documents and till sales charge no tax. A save that does
// not change it drops it. id is empty for a create.
func (s *DefaultService) guardTaxExempt(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["tax_exempt"]
	if !ok {
		return nil
	}
	if raw == nil {
		delete(data, "tax_exempt")
		return nil
	}
	exempt, isBool := raw.(bool)
	if !isBool {
		return apperr.Validation("tax_exempt must be true or false")
	}
	current := false
	if id != "" {
		scope := tenant.FromContext(ctx)
		rows, _, err := s.crud.List(ctx, "Customer", map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
			"__fields": []string{"id", "tax_exempt"},
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound("Customer", id)
		}
		current = conv.ToBool(rows[0]["tax_exempt"])
	}
	if exempt == current {
		delete(data, "tax_exempt")
		return nil
	}
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "customer", plugincaps.ActionEdit)
	if err != nil {
		return err
	}
	if !limits.CanApproveOrders {
		return apperr.Forbidden("Only a manager can change whether a customer is tax exempt.")
	}
	return nil
}
