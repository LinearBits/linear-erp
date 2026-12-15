package negativestock

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// CompanyAllowsSale reports whether this company lets a sale take warehouse
// on-hand stock below zero: the inventory setting negative_stock ("Sell below
// zero stock"), on until the company turns it off. It is the ceiling; a
// product or variant with allow_negative_stock off still stops at zero.
func CompanyAllowsSale(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) (bool, error) {
	if repo == nil {
		return false, errors.New("negative stock policy repository is unavailable")
	}
	if strings.TrimSpace(companyID) == "" {
		return false, errors.New("negative stock policy requires company scope")
	}
	settings, err := inventorysettings.ReadInventory(ctx, repo, tenantID, companyID)
	if err != nil {
		return false, err
	}
	return settings.NegativeStock, nil
}
