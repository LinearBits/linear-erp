package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type redeemRewardRequest struct {
	functions.LifecycleRequest
	CustomerID string `json:"customer_id"`
}

func RegisterFunctions(registry *functions.Registry, svc *DomainService, points types.Service) {
	const name = "redeemReward"
	const action = "redeem"
	functions.RegisterTyped(registry, name, func(ctx context.Context, req redeemRewardRequest) (map[string]any, error) {
		return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
			EntityName: types.EntityLoyaltyReward,
			CRUD:       svc.deps.CRUD,
			Actions: map[string]crud.ActionFunc{
				action: func(ctx context.Context, reward map[string]any) error {
					return svc.RedeemReward(ctx, reward, req.CustomerID, points)
				},
			},
		}, req.ID, action)
	}, functions.WithPermission("loyaltyreward", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "loyaltyReward"}))
	functions.RegisterTyped(registry, "getLoyaltyPointsOutstanding", svc.PointsOutstanding,
		functions.WithPermission("loyaltyaccount", plugincaps.ActionView), functions.WithReadOnly())
}

type pointsOutstanding struct {
	Points float64 `json:"points"`
}

// PointsOutstanding totals what active accounts may still spend, over the
// accounts the caller may list.
func (d *DomainService) PointsOutstanding(ctx context.Context, _ struct{}) (pointsOutstanding, error) {
	const entity, field = "LoyaltyAccount", "total_points"
	authz := pluginkit.AuthorizationFromRegistry(d.deps.Registry)
	if _, shown := authz.StripReadRestrictedFields(ctx, entity, map[string]any{field: 0})[field]; !shown {
		return pointsOutstanding{}, apperr.Forbidden("Your role does not show loyalty points.")
	}
	filters := authz.ApplyDataScopeToFilters(ctx, entity, map[string]any{"status": "active"})
	points, err := d.deps.CRUD.Sum(ctx, entity, field, filters)
	return pointsOutstanding{Points: points}, err
}
