package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the promotion lifecycle actions into the platform
// function registry. Each runs against the locked stored row.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "launchPromotion", "promotion",
		"promotion", plugincaps.ActionEdit, svc.deps, svc.LaunchPromotion)
	functions.RegisterMapLifecycleLocked(registry, "pausePromotion", "promotion",
		"promotion", plugincaps.ActionEdit, svc.deps, svc.PausePromotion)
	functions.RegisterMapLifecycleLocked(registry, "resumePromotion", "promotion",
		"promotion", plugincaps.ActionEdit, svc.deps, svc.ResumePromotion)
	functions.RegisterMapLifecycleLocked(registry, "expirePromotion", "promotion",
		"promotion", plugincaps.ActionEdit, svc.deps, svc.ExpirePromotion)
	functions.RegisterMapLifecycleLocked(registry, "cancelPromotion", "promotion",
		"promotion", plugincaps.ActionEdit, svc.deps, svc.CancelPromotion)
}
