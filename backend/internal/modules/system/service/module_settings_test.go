package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// grantAuthz allows exactly the resource:action pairs it holds.
type grantAuthz struct {
	plugincaps.AuthorizationPort
	grants map[string]bool
}

func (a grantAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if a.grants[resource+":"+action] {
		return nil
	}
	return errors.New("denied")
}

type memorySettings struct {
	rows    []map[string]any
	created []map[string]any
	updated map[string]map[string]any
}

func (m *memorySettings) List(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, row := range m.rows {
		if row["category"] == filters["category"] && row["company_id"] == filters["company_id"] {
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memorySettings) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	row := map[string]any{"id": "new-" + data["setting_key"].(string)}
	for k, v := range data {
		row[k] = v
	}
	m.created = append(m.created, row)
	m.rows = append(m.rows, row)
	return row, nil
}

func (m *memorySettings) Update(_ context.Context, id string, data map[string]any) (map[string]any, error) {
	if m.updated == nil {
		m.updated = map[string]map[string]any{}
	}
	m.updated[id] = data
	return data, nil
}

func moduleSettingsCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
}

func newModuleSettingsFns(store *memorySettings, grants ...string) moduleSettingsFunctions {
	set := map[string]bool{}
	for _, g := range grants {
		set[g] = true
	}
	return moduleSettingsFunctions{
		authz:   grantAuthz{grants: set},
		service: func() moduleSettingsStore { return store },
	}
}

// A report viewer without settings:view used to get the dashboard defaults
// whatever the owner saved: the module's own view permission reads its settings.
func TestGetModuleSettings_ModuleViewerReadsWithoutSettingsView(t *testing.T) {
	store := &memorySettings{rows: []map[string]any{
		{"id": "r1", "category": "reports", "company_id": "c1", "setting_key": "auto_refresh", "setting_value": "true", "data_type": "boolean"},
		{"id": "r2", "category": "reports", "company_id": "c1", "setting_key": "hidden", "setting_value": "1", "is_encrypted": true},
		{"id": "r3", "category": "reports", "company_id": "c2", "setting_key": "auto_refresh", "setting_value": "false"},
	}}
	got, err := newModuleSettingsFns(store, "reports:view").get(moduleSettingsCtx(), ModuleSettingsRequest{Category: "Reports"})
	if err != nil {
		t.Fatalf("reports viewer read: %v", err)
	}
	if len(got.Rows) != 1 || got.Rows[0]["id"] != "r1" {
		t.Fatalf("rows = %v, want only the company's unencrypted row", got.Rows)
	}
	if got.CanWrite {
		t.Fatal("a viewer must not be told they can save")
	}
}

func TestGetModuleSettings_RefusesOtherModulesAndUnknownCategories(t *testing.T) {
	store := &memorySettings{}
	fns := newModuleSettingsFns(store, "reports:view")
	if _, err := fns.get(moduleSettingsCtx(), ModuleSettingsRequest{Category: "pos"}); err == nil {
		t.Fatal("a reports viewer read the POS settings")
	}
	if _, err := fns.get(moduleSettingsCtx(), ModuleSettingsRequest{Category: "billing"}); err == nil {
		t.Fatal("a category without a module was read without settings:view")
	}
	if _, err := newModuleSettingsFns(store, "settings:view").get(moduleSettingsCtx(), ModuleSettingsRequest{Category: "billing"}); err != nil {
		t.Fatalf("settings administrator read: %v", err)
	}
	customer := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "customer"})
	if _, err := newModuleSettingsFns(store, "reports:view").get(customer, ModuleSettingsRequest{Category: "reports"}); err == nil {
		t.Fatal("a portal customer read module settings")
	}
}

func TestSaveModuleSettings_NeedsTheModulesConfigurePermission(t *testing.T) {
	store := &memorySettings{rows: []map[string]any{
		{"id": "w1", "category": "workflow", "company_id": "c1", "setting_key": "failed_run_notify", "setting_value": `"off"`},
	}}
	req := SaveModuleSettingsRequest{Category: "workflow", Values: []ModuleSettingValue{
		{Key: "failed_run_notify", Value: `"admins"`, DataType: "string"},
		{Key: "run_history_retention_days", Value: `90`, DataType: "number"},
	}}
	if _, err := newModuleSettingsFns(store, "workflows:view").save(moduleSettingsCtx(), req); err == nil {
		t.Fatal("a workflow viewer saved workflow settings")
	}
	if _, err := newModuleSettingsFns(store, "settings:edit").save(moduleSettingsCtx(), req); err == nil {
		t.Fatal("settings:edit without create saved settings")
	}
	got, err := newModuleSettingsFns(store, "workflows:view", "workflows:configure").save(moduleSettingsCtx(), req)
	if err != nil {
		t.Fatalf("configure save: %v", err)
	}
	if !got.CanWrite {
		t.Fatal("can_write = false for a configurer")
	}
	if store.updated["w1"]["setting_value"] != `"admins"` {
		t.Fatalf("existing row not updated: %v", store.updated)
	}
	if len(store.created) != 1 || store.created[0]["company_id"] != "c1" || store.created[0]["tenant_id"] != "t1" ||
		store.created[0]["setting_value"] != "90" || store.created[0]["data_type"] != "number" {
		t.Fatalf("created = %v, want one company row for the new key", store.created)
	}
	bad := SaveModuleSettingsRequest{Category: "workflow", Values: []ModuleSettingValue{{Key: "x", Value: "not json"}}}
	if _, err := newModuleSettingsFns(store, "settings:edit", "settings:create").save(moduleSettingsCtx(), bad); err == nil {
		t.Fatal("an unreadable value was saved")
	}
}

// A category without a module to validate and read it stores rows nothing
// reads: the settings administrator cannot save one either.
func TestSaveModuleSettings_RefusesCategoriesNothingReads(t *testing.T) {
	store := &memorySettings{}
	fns := newModuleSettingsFns(store, "settings:view", "settings:edit", "settings:create")
	_, err := fns.save(moduleSettingsCtx(), SaveModuleSettingsRequest{Category: "finance", Values: []ModuleSettingValue{{Key: "anything", Value: `1`}}})
	if err == nil || len(store.created) != 0 {
		t.Fatalf("a finance row was saved: err=%v created=%v", err, store.created)
	}
	if _, err := fns.save(moduleSettingsCtx(), SaveModuleSettingsRequest{Category: "Reports", Values: []ModuleSettingValue{{Key: "auto_refresh", Value: `true`, DataType: "boolean"}}}); err != nil {
		t.Fatalf("reports save: %v", err)
	}
	if len(store.created) != 1 || store.created[0]["category"] != "reports" {
		t.Fatalf("created = %v", store.created)
	}
}

// A batch is checked before any row is written: a bad key or value leaves
// the saved rows untouched.
func TestSaveModuleSettings_ChecksTheWholeBatchFirst(t *testing.T) {
	store := &memorySettings{}
	fns := newModuleSettingsFns(store, "reports:configure")
	_, err := fns.save(moduleSettingsCtx(), SaveModuleSettingsRequest{Category: "reports", Values: []ModuleSettingValue{
		{Key: "auto_refresh", Value: `true`, DataType: "boolean"},
		{Key: "refresh_interval_minutes", Value: `{not json`, DataType: "number"},
	}})
	if err == nil {
		t.Fatal("an unreadable value was saved")
	}
	if len(store.created) != 0 {
		t.Fatalf("rows written before the batch was checked: %v", store.created)
	}
}

// A save is judged on the two prefixes as they will be stored together.
func TestCheckBatchBarcodePrefixes(t *testing.T) {
	stored := []map[string]any{{"setting_key": "weighted_barcode_prefix", "setting_value": `"9"`}}
	if err := checkBatchBarcodePrefixes("inventory", stored, []ModuleSettingValue{{Key: "barcode_prefix", Value: "91"}}); err == nil {
		t.Fatal("a barcode prefix starting like the stored weighed-item prefix was accepted")
	}
	if err := checkBatchBarcodePrefixes("inventory", stored, []ModuleSettingValue{{Key: "barcode_prefix", Value: "20"}}); err != nil {
		t.Fatalf("prefix 20 with weighed prefix 9: %v", err)
	}
	both := []ModuleSettingValue{{Key: "barcode_prefix", Value: "91"}, {Key: "weighted_barcode_prefix", Value: "2"}}
	if err := checkBatchBarcodePrefixes("inventory", stored, both); err != nil {
		t.Fatalf("a save that changes both is judged on the result: %v", err)
	}
	if err := checkBatchBarcodePrefixes("inventory", nil, []ModuleSettingValue{{Key: "barcode_prefix", Value: "21"}}); err == nil {
		t.Fatal("prefix 21 with the default weighed prefix was accepted")
	}
	if err := checkBatchBarcodePrefixes("pos", stored, []ModuleSettingValue{{Key: "barcode_prefix", Value: "91"}}); err != nil {
		t.Fatalf("other categories are not checked: %v", err)
	}
}
