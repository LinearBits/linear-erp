package service

import (
	"context"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type cancelSubscriptionPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires subscription lifecycle helpers into the platform function registry.
// Each action takes the subscription id and transitions the stored row with it locked.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "activateSubscription", "customerSubscription",
		"customersubscription", plugincaps.ActionEdit, svc.deps, svc.ActivateSubscription)
	functions.RegisterMapLifecycleLocked(registry, "pauseSubscription", "customerSubscription",
		"customersubscription", plugincaps.ActionEdit, svc.deps, svc.PauseSubscription)
	functions.RegisterMapLifecycleLocked(registry, "resumeSubscription", "customerSubscription",
		"customersubscription", plugincaps.ActionEdit, svc.deps, svc.ResumeSubscription)
	functions.RegisterTyped(registry, "cancelSubscription",
		func(ctx context.Context, req cancelSubscriptionPayload) (map[string]any, error) {
			return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
				EntityName:    subscriptionstypes.EntityCustomerSubscription,
				DefaultAction: "cancelsubscription",
				CRUD:          svc.deps.CRUD,
				Actions: map[string]crud.ActionFunc{
					"cancelsubscription": func(ctx context.Context, data map[string]any) error {
						return svc.CancelSubscription(ctx, data, req.Reason)
					},
				},
			}, req.ID, "cancelsubscription")
		},
		functions.WithPermission("customersubscription", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "customerSubscription", ReasonKey: "reason"}),
	)
}
