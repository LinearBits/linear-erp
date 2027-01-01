package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSavePosTerminalConfigCreatesAndMergesPreferences(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "name": "Front Counter", "tenant_id": "tenant", "company_id": "company"})
	svc := newPOSTestService(repo).(*DefaultService)

	cashierCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant", CompanyID: "company", UserID: "cashier-1", Role: "cashier",
	})
	favs := []string{"prod-1", "prod-2", "prod-1", " "}
	out, err := svc.SavePosTerminalConfig(cashierCtx, SavePosTerminalConfigRequest{
		RegisterID:       "reg-1",
		FavoriteProducts: &favs,
		DisplaySettings:  map[string]any{"catalog_density": "compact", "sound_enabled": true},
	})
	if err != nil {
		t.Fatalf("cashier save favorites & display settings: %v", err)
	}
	if out.Config == nil {
		t.Fatal("expected created config")
	}
	savedFavs, _ := out.Config["favorite_products"].([]string)
	if len(savedFavs) != 2 || savedFavs[0] != "prod-1" || savedFavs[1] != "prod-2" {
		t.Fatalf("favorite_products = %#v, want [prod-1 prod-2]", out.Config["favorite_products"])
	}

	// Cashier cannot update payment_settings (safe_drop_threshold).
	if _, err := svc.SavePosTerminalConfig(cashierCtx, SavePosTerminalConfigRequest{
		RegisterID:      "reg-1",
		PaymentSettings: map[string]any{"safe_drop_threshold": 500},
	}); err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("cashier payment_settings edit: want forbidden, got %v", err)
	}

	// Admin can update safe_drop_threshold and preserves prior display_settings keys.
	adminCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant", CompanyID: "company", UserID: "admin-1", Role: "admin",
	})
	out, err = svc.SavePosTerminalConfig(adminCtx, SavePosTerminalConfigRequest{
		RegisterID:      "reg-1",
		DisplaySettings: map[string]any{"cart_side": "right"},
		PaymentSettings: map[string]any{"safe_drop_threshold": 750.5},
	})
	if err != nil {
		t.Fatalf("admin save safe_drop_threshold: %v", err)
	}
	disp, _ := out.Config["display_settings"].(map[string]any)
	if disp["catalog_density"] != "compact" || disp["cart_side"] != "right" {
		t.Fatalf("display_settings merge failed: %#v", disp)
	}
	pay, _ := out.Config["payment_settings"].(map[string]any)
	if pay["safe_drop_threshold"] != 750.5 {
		t.Fatalf("safe_drop_threshold = %#v, want 750.5", pay["safe_drop_threshold"])
	}

	// Negative threshold is rejected.
	if _, err := svc.SavePosTerminalConfig(adminCtx, SavePosTerminalConfigRequest{
		RegisterID:      "reg-1",
		PaymentSettings: map[string]any{"safe_drop_threshold": -10},
	}); err == nil {
		t.Fatal("negative safe_drop_threshold must be rejected")
	}
}

