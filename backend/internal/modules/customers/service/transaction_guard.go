package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func newCustomerTransactionService(deps pluginkit.ServiceDeps) *crud.BaseService[types.CustomerTransaction] {
	cfg := crud.EntityConfigFor("CustomerTransaction", "customers")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectCustomerTransactionCreate
	cfg.NormalizeUpdate = rejectCustomerTransactionUpdate
	cfg.BeforeDelete = rejectCustomerTransactionDelete
	return crud.NewBaseServiceFromDeps[types.CustomerTransaction](cfg, deps)
}

func rejectCustomerTransactionCreate(context.Context, map[string]any) error {
	return customerTransactionWriteForbidden()
}

func rejectCustomerTransactionUpdate(context.Context, string, map[string]any) error {
	return customerTransactionWriteForbidden()
}

func rejectCustomerTransactionDelete(context.Context, string) error {
	return customerTransactionWriteForbidden()
}

func customerTransactionWriteForbidden() error {
	return apperr.Forbidden("a customer transaction is recorded by the account log and cannot be edited")
}
