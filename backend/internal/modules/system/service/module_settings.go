package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/collectionsettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/membershipsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A module's settings page reads and saves the company's system_settings rows
// of the module's category. Whoever uses the module reads them (a cashier's
// till follows the POS settings, a report viewer's dashboard the reports
// settings), so reading takes the module's own view permission, not
// settings:view. Saving takes the module's configure permission. The
// settings administrator (settings:view to read; systemsetting edit and
// create to save) keeps both for every category.

const systemSettingEntity = "SystemSetting"

// maxModuleSettingsRows bounds one category's rows (a module has a few dozen keys).
const maxModuleSettingsRows int32 = 500

type modulePermission struct{ resource, action string }

type moduleSettingsAccess struct {
	read  []modulePermission
	write []modulePermission
}

// moduleSettingsAccessByCategory maps a settings category to the permissions
// of the module that owns it. A category not listed here is read and saved by
// the settings administrator only.
var moduleSettingsAccessByCategory = map[string]moduleSettingsAccess{
	"pos": {
		read:  []modulePermission{{"pos", plugincaps.ActionView}, {"pos", plugincaps.ActionAccess}},
		write: []modulePermission{{"pos", plugincaps.ActionConfigure}},
	},
	"inventory": {
		// The till reads the stock rules (negative stock) at checkout.
		read:  []modulePermission{{"inventory", plugincaps.ActionView}, {"product", plugincaps.ActionView}, {"pos", plugincaps.ActionAccess}},
		write: []modulePermission{{"inventory", plugincaps.ActionConfigure}},
	},
	"finance": {
		read:  []modulePermission{{"accounting", plugincaps.ActionView}, {"journals", plugincaps.ActionView}},
		write: []modulePermission{{"accounting", plugincaps.ActionConfigure}},
	},
	"sales": {
		read:  []modulePermission{{"sales", plugincaps.ActionView}, {"customers", plugincaps.ActionView}, {"invoice", plugincaps.ActionCreate}},
		write: []modulePermission{{"sales", plugincaps.ActionConfigure}},
	},
	"hr": {
		read:  []modulePermission{{"employees", plugincaps.ActionView}},
		write: []modulePermission{{"hr", plugincaps.ActionConfigure}},
	},
	"payroll": {
		read:  []modulePermission{{"payroll", plugincaps.ActionView}},
		write: []modulePermission{{"payroll", plugincaps.ActionConfigure}},
	},
	// Late payments: how customers who owe money are reminded.
	collectionsettings.Category: {
		read:  []modulePermission{{"invoice", plugincaps.ActionView}, {"accounting", plugincaps.ActionView}},
		write: []modulePermission{{"accounting", plugincaps.ActionConfigure}},
	},
	"tax": {
		read:  []modulePermission{{"tax", plugincaps.ActionView}, {"taxrule", plugincaps.ActionView}},
		write: []modulePermission{{"tax", plugincaps.ActionConfigure}},
	},
	"purchasing": {
		read:  []modulePermission{{"purchasing", plugincaps.ActionView}},
		write: []modulePermission{{"purchasing", plugincaps.ActionConfigure}},
	},
	"reports": {
		read:  []modulePermission{{"reports", plugincaps.ActionView}, {"dashboard", plugincaps.ActionView}},
		write: []modulePermission{{"reports", plugincaps.ActionConfigure}},
	},
	"bookings": {
		read:  []modulePermission{{"appointment", plugincaps.ActionView}, {"reservation", plugincaps.ActionView}},
		write: []modulePermission{{"bookingservice", plugincaps.ActionEdit}, {"tablelayout", plugincaps.ActionEdit}},
	},
	membershipsettings.Category: {
		read:  []modulePermission{{"member", plugincaps.ActionView}},
		write: []modulePermission{{"membershiptier", plugincaps.ActionEdit}},
	},
	"workflow": {
		read:  []modulePermission{{"workflows", plugincaps.ActionView}},
		write: []modulePermission{{"workflows", plugincaps.ActionConfigure}},
	},
}

func init() {
	// The finance settings page and some readers name the category "accounting".
	moduleSettingsAccessByCategory["accounting"] = moduleSettingsAccessByCategory["finance"]
}

// settingsAdminRead and settingsAdminWrite are the settings administrator's
// grants, which cover every category.
var (
	settingsAdminRead  = []modulePermission{{"settings", plugincaps.ActionView}}
	settingsAdminWrite = []modulePermission{{"settings", plugincaps.ActionEdit}, {"settings", plugincaps.ActionCreate}}
)

// ModuleSettingsRequest names the category to read.
type ModuleSettingsRequest struct {
	Category string `json:"category"`
}

// ModuleSettingValue is one key to save. Value is the JSON text the setting
// stores (`"net_30"`, `30`, `true`); DataType is boolean, number, json or string.
type ModuleSettingValue struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	DataType string `json:"data_type"`
}

// SaveModuleSettingsRequest saves keys of one category for the caller's company.
type SaveModuleSettingsRequest struct {
	Category string               `json:"category"`
	Values   []ModuleSettingValue `json:"values"`
}

// ModuleSettingsResponse is the company's rows of a category and whether the
// caller may save them.
type ModuleSettingsResponse struct {
	Category string           `json:"category"`
	Rows     []map[string]any `json:"rows"`
	CanWrite bool             `json:"can_write"`
}

// moduleSettingsStore is the part of the SystemSetting CRUD service the
// functions use; its create and update hooks validate every value.
type moduleSettingsStore interface {
	List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
	Update(ctx context.Context, id string, data map[string]any) (map[string]any, error)
}

// freshSettingsStore lists through the repository, not the entity list
// cache: the page reads its rows right after saving them, and the cache is
// invalidated only when the write's event is delivered. Writes go through the
// CRUD service, so its validation hooks run.
type freshSettingsStore struct{ svc crud.Service }

func (s freshSettingsStore) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return s.svc.Repo().List(ctx, systemSettingEntity, filters, limit, offset)
}

func (s freshSettingsStore) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	return s.svc.Create(ctx, data)
}

func (s freshSettingsStore) Update(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return s.svc.Update(ctx, id, data)
}

type moduleSettingsFunctions struct {
	authz   plugincaps.AuthorizationPort
	service func() moduleSettingsStore
	tx      db.TxManager
}

// RegisterModuleSettingsFunctions registers getModuleSettings and
// saveModuleSettings. Their permission depends on the category, so each one
// checks it itself (moduleSettingsAccessByCategory). A save writes its rows
// in one transaction of tx (when given), so a refused value leaves the page
// as it was.
func RegisterModuleSettingsFunctions(registry *functions.Registry, authz plugincaps.AuthorizationPort, tx db.TxManager) {
	f := moduleSettingsFunctions{authz: authz, tx: tx, service: func() moduleSettingsStore {
		if svc := crud.Get(systemSettingEntity); svc != nil {
			return freshSettingsStore{svc}
		}
		return nil
	}}
	functions.RegisterTyped(registry, "getModuleSettings", f.get, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveModuleSettings", f.save, functions.WithAllowAll())
}

// savedSettingsCategories are the categories a settings page may save: each
// has a module that validates and reads its keys (validateModuleSettingValue).
// Any other category would store rows nothing reads.
var savedSettingsCategories = map[string]bool{
	"sales": true, "inventory": true, "purchasing": true, "pos": true, "workflow": true,
	"reports": true, "hr": true, "payroll": true, "tax": true, "bookings": true, collectionsettings.Category: true,
	membershipsettings.Category: true,
}

func normalizeSettingsCategory(raw string) (string, error) {
	category := strings.ToLower(strings.TrimSpace(raw))
	if category == "" || len(category) > 64 {
		return "", apperr.Validation("choose the module whose settings to read")
	}
	for _, r := range category {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return "", apperr.Validation("unknown settings module")
		}
	}
	return category, nil
}

// companyScope is the caller's tenant and company; module settings are a
// company's, and a portal customer has none.
func companyScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || strings.TrimSpace(scope.UserID) == "" {
		return scope, apperr.Forbidden("insufficient permissions")
	}
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return scope, apperr.Forbidden("choose a company first")
	}
	return scope, nil
}

func (f moduleSettingsFunctions) allowed(ctx context.Context, perms []modulePermission) bool {
	if f.authz == nil {
		return false
	}
	probe := plugincaps.WithSilentPermissionCheck(ctx)
	for _, p := range perms {
		if f.authz.CheckPermission(probe, p.resource, p.action) == nil {
			return true
		}
	}
	return false
}

// mayRead reports whether the caller may read category's settings.
func (f moduleSettingsFunctions) mayRead(ctx context.Context, category string) bool {
	if f.allowed(ctx, settingsAdminRead) {
		return true
	}
	return f.allowed(ctx, moduleSettingsAccessByCategory[category].read)
}

// mayWrite reports whether the caller may save category's settings: the
// module's configure permission, or both settings edit and create.
func (f moduleSettingsFunctions) mayWrite(ctx context.Context, category string) bool {
	if f.allowed(ctx, moduleSettingsAccessByCategory[category].write) {
		return true
	}
	return f.allowed(ctx, settingsAdminWrite[:1]) && f.allowed(ctx, settingsAdminWrite[1:])
}

func (f moduleSettingsFunctions) get(ctx context.Context, req ModuleSettingsRequest) (*ModuleSettingsResponse, error) {
	category, err := normalizeSettingsCategory(req.Category)
	if err != nil {
		return nil, err
	}
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	if !f.mayRead(ctx, category) {
		return nil, apperr.Forbidden("insufficient permissions")
	}
	rows, err := f.rows(ctx, scope, category)
	if err != nil {
		return nil, err
	}
	return &ModuleSettingsResponse{Category: category, Rows: rows, CanWrite: f.mayWrite(ctx, category)}, nil
}

// rows lists the company's rows of category, without encrypted values.
func (f moduleSettingsFunctions) rows(ctx context.Context, scope tenant.Scope, category string) ([]map[string]any, error) {
	svc := f.service()
	if svc == nil {
		return nil, apperr.Internal("module settings are unavailable", nil)
	}
	filters := map[string]any{
		"category":     category,
		"tenant_id":    scope.TenantID,
		"company_id":   scope.CompanyID,
		"deleted_at":   nil,
		"__skip_total": true,
	}
	listed, _, err := svc.List(ctx, filters, maxModuleSettingsRows, 0)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(listed))
	for _, row := range listed {
		if conv.ToBool(row["is_encrypted"]) {
			continue
		}
		if strings.TrimSpace(conv.AsString(row["company_id"])) != scope.CompanyID {
			continue
		}
		out = append(out, map[string]any{
			"id":            row["id"],
			"category":      category,
			"setting_key":   row["setting_key"],
			"setting_value": row["setting_value"],
			"data_type":     row["data_type"],
		})
	}
	return out, nil
}

var moduleSettingDataTypes = map[string]bool{"boolean": true, "number": true, "json": true, "string": true}

func (f moduleSettingsFunctions) save(ctx context.Context, req SaveModuleSettingsRequest) (*ModuleSettingsResponse, error) {
	category, err := normalizeSettingsCategory(req.Category)
	if err != nil {
		return nil, err
	}
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	if !f.mayWrite(ctx, category) {
		return nil, apperr.Forbidden("you cannot change these settings")
	}
	if !savedSettingsCategories[category] {
		return nil, apperr.Validation("unknown settings module")
	}
	if len(req.Values) == 0 {
		return f.get(ctx, ModuleSettingsRequest{Category: category})
	}
	if len(req.Values) > 100 {
		return nil, apperr.Validation("save at most 100 settings at once")
	}
	for _, value := range req.Values {
		key := strings.TrimSpace(value.Key)
		if key == "" || len(key) > 128 {
			return nil, apperr.Validation("a setting needs a key")
		}
		if !json.Valid([]byte(value.Value)) {
			return nil, apperr.Validation("setting " + key + " has an unreadable value")
		}
		dataType := strings.TrimSpace(value.DataType)
		if dataType != "" && !moduleSettingDataTypes[dataType] {
			return nil, apperr.Validation("setting " + key + " has an unknown type")
		}
	}
	write := func(ctx context.Context) error {
		existing, err := f.rows(ctx, scope, category)
		if err != nil {
			return err
		}
		idByKey := make(map[string]string, len(existing))
		for _, row := range existing {
			idByKey[strings.TrimSpace(conv.AsString(row["setting_key"]))] = conv.AsString(row["id"])
		}
		if err := checkBatchDrawerTenders(category, existing, req.Values); err != nil {
			return err
		}
		if err := checkBatchBarcodePrefixes(category, existing, req.Values); err != nil {
			return err
		}
		if err := checkBatchReminderDays(category, existing, req.Values); err != nil {
			return err
		}
		ctx = context.WithValue(ctx, batchPrefixesChecked{}, true)
		svc := f.service()
		for _, value := range switchesOnFirst(req.Values) {
			key := strings.TrimSpace(value.Key)
			dataType := strings.TrimSpace(value.DataType)
			if dataType == "" {
				dataType = "string"
			}
			if id := idByKey[key]; id != "" {
				if _, err := svc.Update(ctx, id, map[string]any{"setting_value": value.Value}); err != nil {
					return err
				}
				continue
			}
			created, err := svc.Create(ctx, map[string]any{
				"category":      category,
				"setting_key":   key,
				"setting_value": value.Value,
				"data_type":     dataType,
				"tenant_id":     scope.TenantID,
				"company_id":    scope.CompanyID,
			})
			if err != nil {
				return err
			}
			idByKey[key] = conv.AsString(created["id"])
		}
		return nil
	}
	var err2 error
	if f.tx != nil {
		err2 = f.tx.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error { return write(txCtx) })
	} else {
		err2 = write(ctx)
	}
	if err2 != nil {
		// Two saves that both add the same new key: the second one meets the
		// unique index. Nothing of it was written; the page reloads and retries.
		var pgErr *pgconn.PgError
		if errors.As(err2, &pgErr) && pgErr.Code == "23505" {
			return nil, apperr.Conflict("these settings were changed a moment ago; reload and save again")
		}
		return nil, err2
	}
	return f.get(ctx, ModuleSettingsRequest{Category: category})
}

// checkBatchDrawerTenders refuses a POS save that leaves both cash and card
// off once the batch is applied over the saved rows.
func checkBatchDrawerTenders(category string, existing []map[string]any, values []ModuleSettingValue) error {
	if category != possettings.Category {
		return nil
	}
	on := map[string]bool{possettings.KeyAcceptCash: true, possettings.KeyAcceptCard: true}
	for _, row := range existing {
		key := strings.TrimSpace(conv.AsString(row["setting_key"]))
		if _, ok := on[key]; ok {
			on[key] = possettings.SettingOn(row["setting_value"])
		}
	}
	for _, v := range values {
		key := strings.TrimSpace(v.Key)
		if _, ok := on[key]; ok {
			on[key] = possettings.SettingOn(v.Value)
		}
	}
	if !on[possettings.KeyAcceptCash] && !on[possettings.KeyAcceptCard] {
		return apperr.Validation(possettings.ErrNoDrawerTender.Error())
	}
	return nil
}

// checkBatchReminderDays refuses a save that leaves a reminder to late payers
// starting no later than the one before it.
func checkBatchReminderDays(category string, existing []map[string]any, values []ModuleSettingValue) error {
	if category != collectionsettings.Category {
		return nil
	}
	saved := make(map[string]any, len(existing)+len(values))
	for _, row := range existing {
		saved[strings.TrimSpace(conv.AsString(row["setting_key"]))] = row["setting_value"]
	}
	for _, v := range values {
		saved[strings.TrimSpace(v.Key)] = v.Value
	}
	return collectionsettings.ValidateDays(saved)
}

// checkBatchBarcodePrefixes refuses an inventory save after which the
// in-store barcode prefix and the weighed-item prefix start alike, judged on
// the batch applied over the saved rows (a save may change both).
func checkBatchBarcodePrefixes(category string, existing []map[string]any, values []ModuleSettingValue) error {
	if category != inventorysettings.InventoryCategory {
		return nil
	}
	prefixes := map[string]string{}
	touched := false
	for _, row := range existing {
		if key := strings.TrimSpace(conv.AsString(row["setting_key"])); inventorysettings.IsBarcodePrefixKey(key) {
			prefixes[key] = settingText(row["setting_value"])
		}
	}
	for _, v := range values {
		if key := strings.TrimSpace(v.Key); inventorysettings.IsBarcodePrefixKey(key) {
			prefixes[key] = settingText(v.Value)
			touched = true
		}
	}
	if !touched {
		return nil
	}
	if err := inventorysettings.CheckBarcodePrefixes(prefixes[inventorysettings.KeyBarcodePrefix], prefixes[inventorysettings.KeyWeightedBarcodePrefix]); err != nil {
		return apperr.Validation(err.Error())
	}
	return nil
}

// switchesOnFirst writes the switches a batch turns on before the ones it
// turns off, so a save that swaps cash for card never passes through a state
// the per-row check refuses (both off).
func switchesOnFirst(values []ModuleSettingValue) []ModuleSettingValue {
	out := make([]ModuleSettingValue, 0, len(values))
	var off []ModuleSettingValue
	for _, v := range values {
		if strings.TrimSpace(v.Value) == "false" {
			off = append(off, v)
			continue
		}
		out = append(out, v)
	}
	return append(out, off...)
}
