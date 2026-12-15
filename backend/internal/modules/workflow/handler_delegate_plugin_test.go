package workflow

import (
	"context"
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func pluginGate(enabled bool, err error) func(context.Context, string, string) (bool, error) {
	return func(_ context.Context, tenantID, pluginID string) (bool, error) {
		if tenantID != "t1" || pluginID != workflowPluginID {
			return false, errors.New("unexpected tenant or plugin")
		}
		return enabled, err
	}
}

func TestCheckPluginEnabled_WithoutGateFailsClosed(t *testing.T) {
	h := &Handler{}
	if err := h.checkPluginEnabled(context.Background()); err == nil {
		t.Fatal("a handler without an enablement gate must refuse")
	}
}

func TestCheckPluginEnabled_Disabled(t *testing.T) {
	h := &Handler{pluginEnabled: pluginGate(false, nil)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if err := h.checkPluginEnabled(ctx); err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCheckPluginEnabled_Enabled(t *testing.T) {
	h := &Handler{pluginEnabled: pluginGate(true, nil)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if err := h.checkPluginEnabled(ctx); err != nil {
		t.Fatalf("expected enabled: %v", err)
	}
}

func TestCheckPluginEnabled_LookupError(t *testing.T) {
	h := &Handler{pluginEnabled: pluginGate(true, errors.New("enablement store down"))}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if err := h.checkPluginEnabled(ctx); err == nil {
		t.Fatal("a failed enablement lookup must refuse")
	}
}
