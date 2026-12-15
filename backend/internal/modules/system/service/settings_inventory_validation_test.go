package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Inventory and purchasing settings are checked on save: a value their
// readers cannot use, or a key nothing reads, is refused.
func TestInventorySettingsAreValidatedOnSave(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	settings := newSystemSettingService(deps)
	ctx := context.Background()
	row := func(category, key, value string) map[string]any {
		return map[string]any{"category": category, "setting_key": key, "setting_value": value, "tenant_id": "t1", "company_id": "c1"}
	}
	for _, bad := range []map[string]any{
		row("inventory", "reservation_minutes", "0"),
		row("inventory", "barcode_prefix", `"21"`),
		row("inventory", "sku_mode", `"sequence"`),
		row("purchasing", "auto_bill_on_receipt", `"yes"`),
	} {
		if _, err := settings.Create(ctx, bad); err == nil {
			t.Errorf("create %v was accepted", bad)
		}
	}
	created, err := settings.Create(ctx, row("inventory", "reservation_minutes", "30"))
	if err != nil {
		t.Fatalf("a valid till hold time: %v", err)
	}
	if _, err := settings.Update(ctx, convID(created["id"]), map[string]any{"setting_value": "-5"}); err == nil {
		t.Fatal("updating the till hold time to -5 was accepted")
	}
	if _, err := settings.Update(ctx, convID(created["id"]), map[string]any{"setting_value": "45"}); err != nil {
		t.Fatalf("updating the till hold time to 45: %v", err)
	}
}
