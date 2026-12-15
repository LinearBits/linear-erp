package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
}
