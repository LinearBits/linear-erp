package billing

import (
	"context"

	billingservice "github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// operatorOnly limits a function to platform operators: tenant admins hold a
// "*" permission that would satisfy platform_admin on its own.
func operatorOnly[T any](fn func(context.Context, T) (any, error)) func(context.Context, T) (any, error) {
	return func(ctx context.Context, req T) (any, error) {
		if !tenant.FromContext(ctx).IsPlatformSuperUser() {
			return nil, apperr.Forbidden("platform operator access required")
		}
		return fn(ctx, req)
	}
}

// savePlanRequest is a plan plus whether it is a new one: create refuses a
// code that is already in the catalog instead of replacing that plan.
type savePlanRequest struct {
	types.Plan
	Create bool `json:"create"`
}

// registerPlanFunctions registers the operator functions that manage the
// platform plan catalog.
func registerPlanFunctions(registry *functions.Registry, svc billingservice.Service) {
	functions.RegisterTyped(registry, "platformListPlans",
		operatorOnly(func(ctx context.Context, _ struct{}) (any, error) {
			return svc.ListAllPlans(ctx)
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(registry, "platformSavePlan",
		operatorOnly(func(ctx context.Context, req savePlanRequest) (any, error) {
			if req.Create {
				return svc.CreatePlan(ctx, req.Plan)
			}
			return svc.SavePlan(ctx, req.Plan)
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionAdmin),
	)
}
