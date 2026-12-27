package service

import (
	"context"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires fixed asset acquisition, depreciation and disposal
// (each with its journal) into the platform function registry.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "acquireAsset", svc.AcquireAsset,
		functions.WithPermission("fixedasset", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "fixedAsset"}))
	functions.RegisterTyped(registry, "disposeAsset", svc.DisposeAsset,
		functions.WithPermission("fixedasset", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "fixedAsset", ReasonKey: "reason"}))
	// Persist through the CRUD capability (the same store posting reads), in one
	// transaction with the row locked: a rule of the company can then refuse it
	// and nothing of it stays.
	functions.RegisterTyped(registry, "activateDepreciationSchedule", func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
		return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
			EntityName: assetstypes.EntityDepreciationSchedule, CRUD: svc.crud,
			Actions: map[string]crud.ActionFunc{"activate": svc.ActivateDepreciationSchedule},
		}, req.ID, "activate")
	}, functions.WithPermission("depreciationschedule", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "depreciationSchedule"}))
	// Posting a period records an entry and its journal; it is not a status
	// flip on the schedule.
	functions.RegisterTyped(registry, "postDepreciationEntry", func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
		return svc.PostDepreciationEntry(ctx, req.ID)
	}, functions.WithPermission("depreciationschedule", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "depreciationSchedule"}))
	functions.RegisterTyped(registry, "runDepreciation", svc.RunDepreciation,
		functions.WithPermission("depreciationschedule", plugincaps.ActionEdit))
}
