package service

import (
	"context"
	"maps"
	"time"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// voidClawbacksOf voids, with a sale's or an invoice's entry voided by hand, the
// clawbacks taken from it, by a return, a credit note, or the part of it that a
// voided document takes back: left standing, they would still be approved and
// deducted from a commission that no longer exists. A rule of the company
// therefore judges the entry and not its clawbacks. An approved one has its
// accrual reversed. One that is paid, or that payroll is paying, cannot be
// undone by a void, so the entry stays as it is and the correction is a manual
// adjustment.
func (s *Service) voidClawbacksOf(ctx context.Context, e entryView, now time.Time, decimals int, reason string) error {
	clawback, ok := map[string]string{
		commissionstypes.EntryTypeSale:    commissionstypes.EntryTypeReturnClawback,
		commissionstypes.EntryTypeInvoice: commissionstypes.EntryTypeCreditClawback,
	}[e.Type]
	if !ok {
		return nil
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, entityCommissionEntry, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"source_entry_id": e.ID,
	}, maxEntriesPerAction, 0)
	if err != nil {
		return err
	}
	open := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		switch e := entryFields(row); {
		case e.Status == "voided", e.Type != clawback && e.Type != commissionstypes.EntryTypeVoidClawback:
		case e.Settled():
			return apperr.Conflict("a clawback of this commission entry was already paid, or payroll is paying it; enter a manual adjustment instead of voiding it")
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
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), entityCommissionEntry, c.ID, before, updated); err != nil {
			return err
		}
	}
	return nil
}
