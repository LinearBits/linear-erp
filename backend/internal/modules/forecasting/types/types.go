package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityForecastModel      = "ForecastModel"
	EntityForecastPrediction = "ForecastPrediction"
)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which the model status check refuses.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the forecasting entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "forecasting",
		Title:            "Demand Forecasting",
		Description:      "Forecast models and the demand predictions they produce",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		// A product moved to another company takes its forecasts along.
		Provides: []pluginkit.Capability{pluginkit.Capability(plugincaps.CapForecastProductMove)},
		Requires: []pluginkit.Capability{plugincaps.CapAuthorization},
		Uses: []pluginkit.Capability{
			// A model's product is checked against the catalog when it trains.
			pluginkit.Capability(plugincaps.CapCatalogProductReads),
			// What the company's own reorder rule says about a planned product.
			pluginkit.Capability(plugincaps.CapInventoryReorder),
		},
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityForecastModel,
				Table:           "forecast_models",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"draft", "trained", "published"},
				DefaultStatus:   "draft",
				RequiredFields:  []string{"name", "product_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "trained"},
					{From: "trained", To: "trained"},
					{From: "published", To: "trained"},
					{From: "trained", To: "published"},
				},
			},
			{Name: EntityForecastPrediction, Table: "forecast_predictions", ReadOnly: true},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "forecastmodel", Actions: []string{"view", "edit"}},
		},
		Functions: []string{
			"trainForecastModel",
			"publishForecast",
			"getForecastOutlook",
			"planReplenishment",
		},
	}
}
