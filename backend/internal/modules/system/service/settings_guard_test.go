package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSystemSettingKeepsValuesAndRefusesSecrets(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	settings := newSystemSettingService(deps)
	ctx := context.Background()

	created, err := settings.Create(ctx, map[string]any{
		"setting_key":   "admin_display_density",
		"setting_value": "compact",
	})
	if err != nil {
		t.Fatalf("create display setting: %v", err)
	}
	if _, err := settings.Update(ctx, convID(created["id"]), map[string]any{"setting_value": "comfortable"}); err != nil {
		t.Fatalf("update display setting: %v", err)
	}
	if _, err := settings.Create(ctx, map[string]any{
		"setting_key":   "oidc_client_secret",
		"setting_value": "raw-secret",
	}); err == nil {
		t.Fatal("a secret key must be refused")
	}
	if _, err := settings.Create(ctx, map[string]any{
		"setting_key":   "theme",
		"is_encrypted":  true,
		"setting_value": "raw-secret",
	}); err == nil {
		t.Fatal("an encrypted setting must be refused")
	}
}

func TestCompanySettingsRefuseGenericWrites(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	flags := newCompanySettingsService(deps)
	ctx := context.Background()
	payload := map[string]any{"key": "logic_engine_pricing", "value": map[string]any{"logic_engine_pricing": true}}
	if _, err := flags.Create(ctx, payload); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := flags.Update(ctx, "flag-1", payload); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := flags.Delete(ctx, "flag-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
}

func convID(v any) string {
	id, _ := v.(string)
	return id
}

func TestSystemSettingUpdate_ChecksStoredKeysWithoutTreatingFlagsAsWrites(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, key string
		encrypted bool
		patch     map[string]any
		forbidden bool
	}{
		{"ordinary setting", "theme", false, map[string]any{"setting_value": "light"}, false},
		{"legacy secret", "oidc_client_secret", false, map[string]any{"setting_value": "changed"}, true},
		{"legacy secret renamed", "oidc_client_secret", false, map[string]any{"setting_key": "theme", "setting_value": "changed"}, true},
		{"legacy encrypted setting", "theme", true, map[string]any{"setting_value": "changed"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("SystemSetting", map[string]any{
				"id": "s1", "setting_key": tc.key, "setting_value": "dark",
				"is_encrypted": tc.encrypted, "is_system": false, "is_public": false,
			})
			svc := newSystemSettingService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
			_, err := svc.Update(ctx, "s1", tc.patch)
			if tc.forbidden && !apperr.IsForbidden(err) || !tc.forbidden && err != nil {
				t.Fatalf("update error = %v, want forbidden = %v", err, tc.forbidden)
			}
		})
	}
}

type settingReadFailureRepo struct {
	testutil.StubEntityRepository
	err error
}

func (r settingReadFailureRepo) Get(context.Context, string, string) (map[string]any, error) {
	return nil, r.err
}

func TestSystemSettingUpdate_FailsClosedWhenStoredKeyCannotBeRead(t *testing.T) {
	readErr := errors.New("settings unavailable")
	repo := settingReadFailureRepo{err: readErr}
	svc := newSystemSettingService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	err := svc.Config().NormalizeUpdate(context.Background(), "s1", map[string]any{"setting_value": "changed"})
	if !errors.Is(err, readErr) {
		t.Fatalf("stored-key read failure = %v", err)
	}
}

// A bad Sales & CRM value used to be saved as typed, and every invoice made
// from an order then failed on its terms.
func TestSystemSettingRefusesBadSalesValues(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	settings := newSystemSettingService(deps)
	ctx := context.Background()

	if _, err := settings.Create(ctx, map[string]any{
		"category": "sales", "setting_key": "default_payment_terms", "setting_value": `"net 3x"`,
	}); err == nil {
		t.Fatal("unknown payment terms were saved")
	}
	if _, err := settings.Create(ctx, map[string]any{
		"category": "sales", "setting_key": "nothing_reads_this", "setting_value": `true`,
	}); err == nil {
		t.Fatal("a sales key nothing reads was saved")
	}
	created, err := settings.Create(ctx, map[string]any{
		"category": "sales", "setting_key": "default_payment_terms", "setting_value": `"net_60"`,
	})
	if err != nil {
		t.Fatalf("valid terms: %v", err)
	}
	if _, err := settings.Update(ctx, convID(created["id"]), map[string]any{"setting_value": `"net_31"`}); err == nil {
		t.Fatal("an update to unknown terms was saved")
	}
	if _, err := settings.Update(ctx, convID(created["id"]), map[string]any{"setting_value": `"immediate"`}); err != nil {
		t.Fatalf("valid update: %v", err)
	}
}

func TestSystemSettingRefusesBadHRValues(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	settings := newSystemSettingService(deps)
	ctx := context.Background()

	for _, bad := range []map[string]any{
		{"category": "hr", "setting_key": "late_grace_minutes", "setting_value": `999`},
		{"category": "hr", "setting_key": "pay_day", "setting_value": `10`},
		{"category": "payroll", "setting_key": "overtime_multiplier", "setting_value": `"lots"`},
	} {
		if _, err := settings.Create(ctx, bad); err == nil {
			t.Fatalf("saved %v", bad)
		}
	}
	created, err := settings.Create(ctx, map[string]any{"category": "payroll", "setting_key": "pay_day", "setting_value": `25`})
	if err != nil {
		t.Fatalf("valid pay day: %v", err)
	}
	if _, err := settings.Update(ctx, convID(created["id"]), map[string]any{"setting_value": `40`}); err == nil {
		t.Fatal("an update to day 40 was saved")
	}
}

func TestSystemSettingCategoryIsStoredLowerCaseAndChecked(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	settings := newSystemSettingService(deps)
	ctx := context.Background()

	// A mixed-case category is still the module's: its checks apply.
	if _, err := settings.Create(ctx, map[string]any{"category": "Inventory", "setting_key": "reservation_minutes", "setting_value": `0`}); err == nil {
		t.Fatal("a bad inventory value under \"Inventory\" was saved")
	}
	created, err := settings.Create(ctx, map[string]any{"category": " Inventory ", "setting_key": "reservation_minutes", "setting_value": `20`})
	if err != nil {
		t.Fatalf("valid value: %v", err)
	}
	if created["category"] != "inventory" {
		t.Fatalf("category stored as %v, readers look up \"inventory\"", created["category"])
	}
}
