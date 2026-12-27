package service

import (
	"context"
	"strings"

	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type terminateContractPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires B2B contract lifecycle helpers into the platform
// function registry. Both actions take the contract id and transition the
// stored contract with its row locked.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "activateContract", "b2bContract",
		"b2bcontract", plugincaps.ActionEdit, svc.deps, svc.ActivateContract)
	functions.RegisterTyped(registry, "terminateContract",
		func(ctx context.Context, req terminateContractPayload) (map[string]any, error) {
			return persistB2bContractAction(ctx, svc, "terminateContract", req.ID,
				func(ctx context.Context, working map[string]any) error {
					return svc.TerminateContract(ctx, working, req.Reason)
				})
		},
		functions.WithPermission("b2bcontract", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: b2btypes.EntityB2bContract, Verb: "terminate", IDKey: "id", ReasonKey: "reason", ReasonRequired: true,
		}),
	)
}

func persistB2bContractAction(
	ctx context.Context,
	svc *Service,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	// Persist through the registered entity service so NormalizeB2bContractUpdate
	// runs on the patch. Passing the CRUD port would skip that normalizer.
	key := strings.ToLower(strings.TrimSpace(action))
	return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
		EntityName:    b2btypes.EntityB2bContract,
		DefaultAction: key,
		Actions:       map[string]crud.ActionFunc{key: fn},
	}, id, key)
}
