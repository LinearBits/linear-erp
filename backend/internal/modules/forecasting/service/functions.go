package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the forecast model functions into the platform
// function registry. Each takes {id}. Training and publishing need
// forecastmodel:edit; the outlook is a read and needs forecastmodel:view.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "getForecastOutlook", svc.GetForecastOutlook,
		functions.WithPermission("forecastmodel", plugincaps.ActionView), functions.WithReadOnly())
	// planReplenishment takes the plan's settings and reads every published
	// forecast: forecastmodel:view.
	functions.RegisterTyped(registry, "planReplenishment", svc.PlanReplenishment,
		functions.WithPermission("forecastmodel", plugincaps.ActionView), functions.WithReadOnly(), functions.WithBranchChoice())
	functions.RegisterTyped(registry, "trainForecastModel", svc.TrainForecastModel,
		functions.WithPermission("forecastmodel", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "forecastModel"}))
	functions.RegisterTyped(registry, "publishForecast", svc.PublishForecast,
		functions.WithPermission("forecastmodel", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "forecastModel", Verb: "publish"}))
}
