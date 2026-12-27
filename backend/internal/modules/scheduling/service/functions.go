package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the scheduling lifecycle actions into the platform
// function registry.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "publishSchedule",
		func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
			return svc.PublishSchedule(ctx, req.ID)
		},
		functions.WithPermission("schedule", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "schedule"}),
	)
	functions.RegisterTyped(registry, "cancelSchedule",
		func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
			return svc.CancelSchedule(ctx, req.ID)
		},
		functions.WithPermission("schedule", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "schedule"}),
	)
	functions.RegisterTyped(registry, "cancelShift",
		func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
			return svc.CancelShift(ctx, req.ID)
		},
		functions.WithPermission("shift", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "shift"}),
	)
	// Checking a roster against the labor rules reads every shift of the
	// schedule; ranking cover reads the company's shifts and approved leave.
	functions.RegisterTyped(registry, "checkSchedule", svc.CheckSchedule,
		functions.WithPermission("schedule", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "findShiftCover", svc.FindShiftCover,
		functions.WithPermission("shift", plugincaps.ActionView), functions.WithReadOnly())
	// Every employee reads their own published shifts; MyShifts only ever
	// returns the caller's own rows, so no resource grant is needed.
	functions.RegisterTyped(registry, "getMyShifts", svc.MyShifts, functions.WithAllowAll(), functions.WithReadOnly())
}
