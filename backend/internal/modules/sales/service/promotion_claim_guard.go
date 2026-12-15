package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// newSalePromotionClaimService lists promotion claims and refuses generic
// writes. Checkout inserts a claim, and void marks it released.
func newSalePromotionClaimService(deps pluginkit.ServiceDeps) *crud.BaseService[types.SalePromotionClaim] {
	cfg := crud.EntityConfigFor("SalePromotionClaim", "sales")
	cfg.NormalizeCreate = rejectSalePromotionClaimCreate
	cfg.NormalizeUpdate = rejectSalePromotionClaimUpdate
	cfg.BeforeDelete = rejectSalePromotionClaimDelete
	return crud.NewBaseServiceFromDeps[types.SalePromotionClaim](cfg, deps)
}

func rejectSalePromotionClaimCreate(context.Context, map[string]any) error {
	return salePromotionClaimWriteForbidden()
}

func rejectSalePromotionClaimUpdate(context.Context, string, map[string]any) error {
	return salePromotionClaimWriteForbidden()
}

func rejectSalePromotionClaimDelete(context.Context, string) error {
	return salePromotionClaimWriteForbidden()
}

func salePromotionClaimWriteForbidden() error {
	return apperr.Forbidden("a promotion claim can only change through checkout or void")
}
