package commands

import (
	"context"
	"encoding/json"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type permissionedTestCommand struct{}

func (permissionedTestCommand) Name() string                   { return "permissioned.test" }
func (permissionedTestCommand) Validate(context.Context) error { return nil }
func (permissionedTestCommand) RequiredPermission() (string, platformauth.Action) {
	return "sale", platformauth.ActionCreate
}

type permissionedTestHandler struct {
	called bool
}

func (h *permissionedTestHandler) Handle(context.Context, permissionedTestCommand) (string, error) {
	h.called = true
	return "ok", nil
}

func TestUseStandardMiddleware_FailsClosedWithoutRegistry(t *testing.T) {
	bus := NewBus(nil)
	handler := &permissionedTestHandler{}
	Register(bus, handler)
	bus.UseStandardMiddleware(StandardMiddlewareConfig{})

	_, err := bus.Dispatch(context.Background(), permissionedTestCommand{})
	if err == nil {
		t.Fatal("Dispatch() error = nil, want authorization failure")
	}
	if got := apperr.HTTPStatus(err); got != 403 {
		t.Fatalf("HTTPStatus() = %d, want 403", got)
	}
	if handler.called {
		t.Fatal("handler should not be called when registry is missing")
	}
}

type permissiveAuthorizationPort struct{}

func (permissiveAuthorizationPort) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (permissiveAuthorizationPort) CheckPermission(context.Context, string, string) error {
	return nil
}

func (permissiveAuthorizationPort) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{
		MaxDiscountPercent: 100,
		CanVoidSale:        true,
		CanRefund:          true,
		CanAdjustStock:     true,
		CanApproveOrders:   true,
		CanManageUsers:     true,
		CanExportData:      true,
		CanConfigureSystem: true,
	}, nil
}

func (permissiveAuthorizationPort) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}

func (permissiveAuthorizationPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (permissiveAuthorizationPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (permissiveAuthorizationPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (permissiveAuthorizationPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

func TestNewStandardBus_WiresHandlersAndCanonicalMiddleware(t *testing.T) {
	checkout := &stubCheckoutPort{}
	reg := testRegistryWithCheckout(checkout)
	reg.Register(plugincaps.CapAuthorization, permissiveAuthorizationPort{})

	bus := NewStandardBus(StandardBusConfig{
		Wire: WireDeps{Registry: reg},
		Middleware: StandardMiddlewareConfig{
			Registry: reg,
		},
	})

	if len(bus.middlewares) != 3 {
		t.Fatalf("middleware count=%d want 3", len(bus.middlewares))
	}
	if len(bus.handlers) == 0 {
		t.Fatal("expected standard bus to wire command handlers")
	}
	if _, ok := bus.handlers["processSaleTransaction"]; !ok {
		t.Fatal("expected processSaleTransaction handler to be wired")
	}

	cmd, err := ProcessSaleTransactionFromJSON(json.RawMessage(`{"tenant_id":"t1","company_id":"c1","items":[{"product_id":"p1","quantity":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = bus.Dispatch(context.Background(), cmd)
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	if !checkout.called {
		t.Fatal("expected checkout handler to be invoked by the standard bus")
	}
}
