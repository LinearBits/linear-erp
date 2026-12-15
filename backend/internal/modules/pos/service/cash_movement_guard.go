package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type cashMovementDomainWriteKey struct{}

func withCashMovementDomainWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, cashMovementDomainWriteKey{}, true)
}

func cashMovementDomainWrite(ctx context.Context) bool {
	ok, _ := ctx.Value(cashMovementDomainWriteKey{}).(bool)
	return ok
}

// newCashMovementService lists drawer movements and refuses a generic write.
// Drawer cash, document cash, and the close variance are the only inserts.
func newCashMovementService(deps pluginkit.ServiceDeps) *crud.BaseService[types.CashMovement] {
	cfg := crud.RevisionedEntityConfigFor("CashMovement", "pos")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.BeforeCreate = rejectCashMovementCreate
	cfg.BeforeUpdate = crud.UpdateHookFromHook(rejectCashMovementUpdate)
	cfg.BeforeDelete = rejectCashMovementDelete
	return crud.NewBaseServiceFromDeps[types.CashMovement](cfg, deps)
}

func rejectCashMovementCreate(ctx context.Context, _ map[string]any) error {
	if cashMovementDomainWrite(ctx) {
		return nil
	}
	return cashMovementWriteForbidden()
}

func rejectCashMovementUpdate(context.Context, map[string]any) error {
	return cashMovementWriteForbidden()
}

func rejectCashMovementDelete(context.Context, string) error {
	return cashMovementWriteForbidden()
}

func cashMovementWriteForbidden() error {
	return apperr.Forbidden("a cash movement can only be recorded by drawer cash, document cash, or session close")
}
