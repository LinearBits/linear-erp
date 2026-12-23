package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type suspendMembershipPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires membership lifecycle helpers into the platform function registry.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "activateMembership", "member",
		"member", plugincaps.ActionEdit, svc.deps, svc.ActivateMembership)
	functions.RegisterTyped(registry, "suspendMembership",
		func(ctx context.Context, req suspendMembershipPayload) (map[string]any, error) {
			return persistMemberAction(ctx, svc, "suspendMembership", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.SuspendMembership(ctx, data, req.Reason)
				})
		},
		functions.WithPermission("member", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "member", Verb: "suspend", ReasonKey: "reason", ReasonRequired: true}),
	)
	functions.RegisterTyped(registry, "quoteMembership", svc.QuoteMembership,
		functions.WithPermission("member", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getMembershipPeriods", svc.MembershipPeriods,
		functions.WithPermission("member", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "sellMembership", svc.SellMembership,
		functions.WithPermission("member", plugincaps.ActionCreate))
	functions.RegisterTyped(registry, "renewMembership", svc.RenewMembership,
		functions.WithPermission("member", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "moveMembersUp", svc.MoveMembersUp,
		functions.WithPermission("member", plugincaps.ActionEdit), functions.WithWholeCompany())
}

func persistMemberAction(
	ctx context.Context,
	svc *Service,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
		EntityName:    "Member",
		DefaultAction: action,
		CRUD:          svc.deps.CRUD,
		Actions: map[string]crud.ActionFunc{
			"suspendmembership": fn,
		},
	}, id, action)
}
