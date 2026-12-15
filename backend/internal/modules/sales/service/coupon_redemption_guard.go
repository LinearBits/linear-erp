package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// newCouponRedemptionService lists coupon redemptions and refuses generic
// writes. Checkout inserts a redemption, and void marks it released.
func newCouponRedemptionService(deps pluginkit.ServiceDeps) *crud.BaseService[types.CouponRedemption] {
	cfg := crud.EntityConfigFor("CouponRedemption", "sales")
	cfg.NormalizeCreate = rejectCouponRedemptionCreate
	cfg.NormalizeUpdate = rejectCouponRedemptionUpdate
	cfg.BeforeDelete = rejectCouponRedemptionDelete
	return crud.NewBaseServiceFromDeps[types.CouponRedemption](cfg, deps)
}

func rejectCouponRedemptionCreate(context.Context, map[string]any) error {
	return couponRedemptionWriteForbidden()
}

func rejectCouponRedemptionUpdate(context.Context, string, map[string]any) error {
	return couponRedemptionWriteForbidden()
}

func rejectCouponRedemptionDelete(context.Context, string) error {
	return couponRedemptionWriteForbidden()
}

func couponRedemptionWriteForbidden() error {
	return apperr.Forbidden("a coupon redemption can only change through checkout or void")
}
