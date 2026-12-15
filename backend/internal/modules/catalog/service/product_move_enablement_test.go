package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// forecastingOffFor installs, for the length of the test, an active Host
// whose enablement gate reports forecasting disabled for tenantID, and
// returns the catalog's registry with forecasting's product move built in
// (handing out stmts).
func forecastingOffFor(t *testing.T, tenantID string, stmts []string) pluginkit.ServiceRegistry {
	t.Helper()
	move := pluginkit.Capability(plugincaps.CapForecastProductMove)
	h, err := pluginkit.NewHost([]pluginkit.Manifest{
		pluginkit.New("forecasting").Title("Forecasting").Provides(move).Build(),
		pluginkit.New("catalog").Title("Catalog").Uses(move).Build(),
	})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}
	h.SetEnablementGate(func(ctx context.Context, capability string) error {
		if capability == string(move) && tenant.FromContext(ctx).TenantID == tenantID {
			return pluginkit.ErrProviderDisabled
		}
		return nil
	})
	prev := pluginkit.ActiveHost()
	pluginkit.SetActiveHost(h)
	t.Cleanup(func() { pluginkit.SetActiveHost(prev) })
	reg := pluginkit.NewServiceRegistry()
	reg.RegisterWithOrigin(string(move), "forecasting", plugincaps.ForecastProductMovePort(moveParticipant(stmts)))
	return pluginkit.ForPlugin(reg, "catalog")
}

// A tenant that turned forecasting off keeps its forecast rows, so they still
// move with the product: the participants follow forecasting being built
// into the process, not the tenant's enablement gate.
func TestProductMoveParticipantsIgnoreTenantEnablement(t *testing.T) {
	stmt := "UPDATE forecast_models SET company_id = $2 WHERE product_id = $1 RETURNING 1"
	reg := forecastingOffFor(t, "t-off", []string{stmt})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-off"})
	if _, err := pluginkit.NewPort(reg, pluginkit.ForecastProductMoveCapability).Resolve(ctx); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("resolve for a tenant without forecasting = %v; want unavailable", err)
	}
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: reg}}
	got, err := svc.productMoveParticipants(ctx)
	if err != nil || !reflect.DeepEqual(got, []string{stmt}) {
		t.Fatalf("participants with forecasting off for the tenant = %v, %v; want %q", got, err, stmt)
	}

	wrong := pluginkit.NewServiceRegistry()
	wrong.Register(plugincaps.CapForecastProductMove, struct{}{})
	svc = &DefaultService{deps: pluginkit.ServiceDeps{Registry: wrong}}
	if got, err := svc.productMoveParticipants(ctx); err == nil {
		t.Fatalf("a provider that is not a product move port = %v; want an error", got)
	}
}
