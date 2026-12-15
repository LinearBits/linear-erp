package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// cashierLedger is a historical cash line. Session totals and cash movements
// are the posted drawer; this row is only listed.
type cashierLedger struct {
	ID     string  `json:"id"`
	Amount float64 `json:"amount"`
}

// newCashierLedgerService lists ledger lines and refuses generic writes.
// No POS function inserts or changes one.
func newCashierLedgerService(deps pluginkit.ServiceDeps) *crud.BaseService[cashierLedger] {
	cfg := crud.EntityConfigFor("CashierLedger", "pos")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectCashierLedgerCreate
	cfg.NormalizeUpdate = rejectCashierLedgerUpdate
	cfg.BeforeDelete = rejectCashierLedgerDelete
	return crud.NewBaseServiceFromDeps[cashierLedger](cfg, deps)
}

func rejectCashierLedgerCreate(context.Context, map[string]any) error {
	return cashierLedgerWriteForbidden()
}

func rejectCashierLedgerUpdate(context.Context, string, map[string]any) error {
	return cashierLedgerWriteForbidden()
}

func rejectCashierLedgerDelete(context.Context, string) error {
	return cashierLedgerWriteForbidden()
}

func cashierLedgerWriteForbidden() error {
	return apperr.Forbidden("a cashier ledger line is a posted record and cannot be changed")
}
