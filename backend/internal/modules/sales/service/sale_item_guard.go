package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// newSaleItemService lists sale lines and refuses generic writes. Checkout
// inserts the lines, and void and return processing are the only later changes.
func newSaleItemService(deps pluginkit.ServiceDeps) *crud.BaseService[types.SaleItem] {
	cfg := crud.EntityConfigFor("SaleItem", "sales")
	cfg.NormalizeCreate = rejectSaleItemCreate
	cfg.NormalizeUpdate = rejectSaleItemUpdate
	cfg.BeforeDelete = rejectSaleItemDelete
	return crud.NewBaseServiceFromDeps[types.SaleItem](cfg, deps)
}

func rejectSaleItemCreate(context.Context, map[string]any) error {
	return saleItemWriteForbidden()
}

func rejectSaleItemUpdate(context.Context, string, map[string]any) error {
	return saleItemWriteForbidden()
}

func rejectSaleItemDelete(context.Context, string) error {
	return saleItemWriteForbidden()
}

func saleItemWriteForbidden() error {
	return apperr.Forbidden("a sale line can only change through checkout, void or return processing")
}
