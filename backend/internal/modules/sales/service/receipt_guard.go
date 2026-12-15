package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// newSaleReceiptService lists issued receipts and refuses generic writes.
// The receipt functions number and insert each copy. A save cannot issue,
// edit, delete, archive, or void one.
func newSaleReceiptService(deps pluginkit.ServiceDeps) *crud.BaseService[types.Receipt] {
	cfg := crud.EntityConfigFor("Receipt", "sales")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectSaleReceiptCreate
	cfg.NormalizeUpdate = rejectSaleReceiptUpdate
	cfg.BeforeDelete = rejectSaleReceiptDelete
	return crud.NewBaseServiceFromDeps[types.Receipt](cfg, deps)
}

func rejectSaleReceiptCreate(context.Context, map[string]any) error {
	return saleReceiptWriteForbidden()
}

func rejectSaleReceiptUpdate(context.Context, string, map[string]any) error {
	return saleReceiptWriteForbidden()
}

func rejectSaleReceiptDelete(context.Context, string) error {
	return saleReceiptWriteForbidden()
}

func saleReceiptWriteForbidden() error {
	return apperr.Forbidden("a receipt can only be issued by the receipt functions")
}
