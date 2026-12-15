package service

import (
	"context"
	"maps"
	"time"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// voidReturnClawbacksOf voids, with a sale entry voided by hand, the return
// clawbacks taken from it: left standing, they would still be approved and
// deducted from a commission that no longer exists. An approved one has its
// accrual reversed. A paid one cannot be undone by a void, so the sale entry
// stays as it is and the correction is a manual adjustment.
func (s *Service) voidReturnClawbacksOf(ctx context.Context, e entryView, now time.Time, decimals int, reason string) error {
	if e.Type != commissionstypes.EntryTypeSale {
		return nil
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, entityCommissionEntry, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"source_entry_id": e.ID, "entry_type": commissionstypes.EntryTypeReturnClawback,
	}, maxEntriesPerAction, 0)
	if err != nil {
		return err
	}
	open := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		switch entryFields(row).Status {
		case "voided":
		case "paid":
			return apperr.Conflict("a return clawback of this commission entry was already paid; enter a manual adjustment instead of voiding it")
		default:
			open = append(open, row)
		}
	}
	for _, row := range open {
		c := entryFields(row)
		if j := accrualReversalJournal(ctx, c, now, decimals); j != nil {
			if err := s.postJournal(ctx, *j); err != nil {
				return err
			}
		}
		before := maps.Clone(row)
		patch := voidPatch(now, scope.UserID, "voided with commission entry "+e.ID+": "+reason)
		updated, err := s.deps.CRUD.Update(ctx, entityCommissionEntry, c.ID, patch)
		if err != nil {
			return err
		}
		if updated == nil {
			updated = patch
		}
		if err := crud.PublishStatusChange(ctx, entityCommissionEntry, c.ID, before, updated); err != nil {
			return err
		}
	}
	return nil
}
