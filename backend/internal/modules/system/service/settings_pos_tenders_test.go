package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestPosSettings_CashOrCardStaysOn: a row write that leaves both cash and
// card off is refused; turning one off while the other is on is fine.
func TestPosSettings_CashOrCardStaysOn(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	settings := newSystemSettingService(deps)
	ctx := context.Background()
	row := func(key, value string) map[string]any {
		return map[string]any{"category": possettings.Category, "setting_key": key, "setting_value": value, "tenant_id": "t1", "company_id": "c1"}
	}
	card, err := settings.Create(ctx, row(possettings.KeyAcceptCard, "false"))
	if err != nil {
		t.Fatalf("card off with cash on: %v", err)
	}
	if _, err := settings.Create(ctx, row(possettings.KeyAcceptCash, "false")); err == nil {
		t.Fatal("cash off while card is off was accepted")
	}
	cash, err := settings.Create(ctx, row(possettings.KeyAcceptCash, "true"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(ctx, convID(cash["id"]), map[string]any{"setting_value": "false"}); err == nil {
		t.Fatal("updating cash off while card is off was accepted")
	}
	if _, err := settings.Update(ctx, convID(card["id"]), map[string]any{"setting_value": "true"}); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(ctx, convID(cash["id"]), map[string]any{"setting_value": "false"}); err != nil {
		t.Fatalf("cash off with card back on: %v", err)
	}
}

// TestSaveModuleSettings_CashOrCardStaysOn: the settings page's batch save is
// checked as a whole, so swapping cash for card in one save goes through and
// switching both off does not.
func TestSaveModuleSettings_CashOrCardStaysOn(t *testing.T) {
	store := &memorySettings{rows: []map[string]any{
		{"id": "card", "category": "pos", "company_id": "c1", "setting_key": possettings.KeyAcceptCard, "setting_value": "false"},
	}}
	fns := newModuleSettingsFns(store, "pos:view", "pos:configure")
	both := SaveModuleSettingsRequest{Category: "pos", Values: []ModuleSettingValue{
		{Key: possettings.KeyAcceptCash, Value: "false", DataType: "boolean"},
	}}
	if _, err := fns.save(moduleSettingsCtx(), both); !apperr.IsBadRequest(err) {
		t.Fatalf("a save leaving cash and card off: err = %v, want a validation error", err)
	}
	swap := SaveModuleSettingsRequest{Category: "pos", Values: []ModuleSettingValue{
		{Key: possettings.KeyAcceptCash, Value: "false", DataType: "boolean"},
		{Key: possettings.KeyAcceptCard, Value: "true", DataType: "boolean"},
	}}
	if _, err := fns.save(moduleSettingsCtx(), swap); err != nil {
		t.Fatalf("swapping cash for card: %v", err)
	}
	if store.updated["card"]["setting_value"] != "true" || len(store.created) != 1 || store.created[0]["setting_value"] != "false" {
		t.Fatalf("updated %v created %v", store.updated, store.created)
	}
}
