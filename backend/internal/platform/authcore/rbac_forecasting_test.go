package authcore

import "testing"

// Admins, managers and inventory managers maintain demand forecasts: the
// entity API gates models on forecastmodel create/edit, trainForecastModel and
// publishForecast on forecastmodel:edit. Viewers read models and predictions.
// Predictions are written only by training, so nobody gets a generic write.
func TestForecastingRoleGrants(t *testing.T) {
	models := []string{"forecastmodel", "ForecastModel", "forecast_models"}
	predictions := []string{"forecastprediction", "ForecastPrediction", "forecast_predictions"}
	for _, role := range []string{"tenant_admin", "company_admin", "manager", "inventory_manager"} {
		for _, res := range models {
			for _, action := range []Action{ActionView, ActionCreate, ActionEdit} {
				if !HasPermission(role, res, action) {
					t.Errorf("%s should have %s %s", role, res, action)
				}
			}
		}
		for _, res := range predictions {
			if !HasPermission(role, res, ActionView) {
				t.Errorf("%s should view %s", role, res)
			}
		}
	}
	for _, res := range append(append([]string{}, models...), predictions...) {
		if !HasPermission("viewer", res, ActionView) {
			t.Errorf("viewer should view %s", res)
		}
		if HasPermission("viewer", res, ActionEdit) || HasPermission("viewer", res, ActionCreate) {
			t.Errorf("viewer must not write %s", res)
		}
	}
	for _, role := range []string{"manager", "inventory_manager", "viewer"} {
		if HasPermission(role, "forecastprediction", ActionCreate) || HasPermission(role, "forecastprediction", ActionEdit) {
			t.Errorf("%s must not write forecast predictions", role)
		}
	}
	for _, role := range []string{"cashier", "sales_rep", "inventory_staff", "accountant"} {
		if HasPermission(role, "forecastmodel", ActionEdit) {
			t.Errorf("%s must not train or publish forecasts", role)
		}
	}
}
