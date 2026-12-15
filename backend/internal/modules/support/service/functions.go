package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type closeSupportCasePayload struct {
	ID         string `json:"id"`
	Resolution string `json:"resolution"`
}

// RegisterFunctions wires support lifecycle helpers into the platform function
// registry. A persisted case transitions from its stored status with the row
// locked.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "escalateSupportCase",
		func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
			return persistSupportCaseAction(ctx, svc, "escalateSupportCase", req.ID, svc.EscalateSupportCase)
		},
		functions.WithPermission("supportcase", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "supportCase"}),
	)
	functions.RegisterTyped(registry, "resolveSupportCase",
		func(ctx context.Context, req closeSupportCasePayload) (map[string]any, error) {
			return persistSupportCaseAction(ctx, svc, "resolveSupportCase", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.ResolveSupportCase(ctx, data, req.Resolution)
				})
		},
		functions.WithPermission("supportcase", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "supportCase", ReasonKey: "resolution"}),
	)
	functions.RegisterTyped(registry, "closeSupportCase",
		func(ctx context.Context, req closeSupportCasePayload) (map[string]any, error) {
			return persistSupportCaseAction(ctx, svc, "closeSupportCase", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.CloseSupportCase(ctx, data, req.Resolution)
				})
		},
		functions.WithPermission("supportcase", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "supportCase", ReasonKey: "resolution"}),
	)
}

func persistSupportCaseAction(
	ctx context.Context,
	svc *Service,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	// Persist through the registered entity service so NormalizeSupportCaseUpdate
	// runs on the patch. Passing the CRUD port would skip that normalizer.
	key := strings.ToLower(strings.TrimSpace(action))
	return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
		EntityName:    "SupportCase",
		DefaultAction: key,
		Actions:       map[string]crud.ActionFunc{key: fn},
	}, id, key)
}
