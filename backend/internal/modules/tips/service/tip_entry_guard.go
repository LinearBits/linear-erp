package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// LockTipEntry refuses a generic write. Checkout books an unpaid entry, a
// sale void marks it voided, and payoutTips marks it paid. Those paths write
// the repository or the tip table, not this service.
func LockTipEntry(cfg *crud.EntityConfig) {
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectTipEntryWrite
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error {
		return tipEntryWriteForbidden()
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return tipEntryWriteForbidden()
	}
}

func rejectTipEntryWrite(context.Context, map[string]any) error {
	return tipEntryWriteForbidden()
}

func tipEntryWriteForbidden() error {
	return apperr.Forbidden("a tip is booked by the sale and paid by payoutTips")
}
