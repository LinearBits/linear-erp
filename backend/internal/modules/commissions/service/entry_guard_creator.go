package service

import (
	"context"
	"strings"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// refuseOthersManualMoneyEdit keeps a manual adjustment's amount, employee and
// sale with the person who entered it. Approval refuses only that person
// (isOwnManualAdjustment), so anyone else who could change them could set an
// amount and approve it alone.
func refuseOthersManualMoneyEdit(ctx context.Context, entryType string, existing, patch map[string]any) error {
	if entryType != commissionstypes.EntryTypeManual {
		return nil
	}
	if !fieldChanged(existing, patch, "commission_amount") && !fieldChanged(existing, patch, "employee_id") &&
		!fieldChanged(existing, patch, "sale_id") {
		return nil
	}
	creator := strings.TrimSpace(conv.AsString(existing["created_by_id"]))
	if creator == strings.TrimSpace(tenant.FromContext(ctx).UserID) {
		return nil
	}
	return apperr.Forbidden("only the person who entered this adjustment can change its amount, employee or sale; void it and enter a new one")
}
