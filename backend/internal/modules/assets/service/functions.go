package service

import (
	"context"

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
	// Persist through the CRUD capability (the same store posting reads), locking
	// FixedAsset before DepreciationSchedule so activation never deadlocks with disposal.
	functions.RegisterTyped(registry, "activateDepreciationSchedule", func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
		return svc.lockAndActivateSchedule(ctx, req.ID)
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
