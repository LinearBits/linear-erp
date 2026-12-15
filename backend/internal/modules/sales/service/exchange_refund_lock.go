package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// lockExchangeRefundSale locks the sale a return was made against. A
// return's sale never changes, so it is read before the return is locked.
func (s *DefaultService) lockExchangeRefundSale(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, returnID string) (map[string]any, error) {
	ret, err := repo.Get(ctx, "Return", returnID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if ret == nil || crud.Stringify(ret["tenant_id"]) != tenantID || crud.Stringify(ret["company_id"]) != companyID {
		return nil, apperr.NotFound("Return", returnID)
	}
	saleID := strings.TrimSpace(crud.Stringify(ret["sale_id"]))
	if saleID == "" {
		return nil, apperr.NotFound("Sale", saleID)
	}
	rows, _, err := repo.ListForUpdate(ctx, "Sale", map[string]any{
		"id": saleID, "tenant_id": tenantID, "company_id": companyID,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("Sale", saleID)
	}
	return rows[0], nil
}
