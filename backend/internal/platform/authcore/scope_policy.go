package authcore

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DataScope describes record-level visibility for a role.
type DataScope struct {
	Type string `json:"type"`
}

// ApplyDataScopeToFilters injects server-side record-scope predicates for list/get.
func ApplyDataScopeToFilters(
	ctx context.Context,
	entityKey string,
	filters map[string]any,
) map[string]any {
	if filters == nil {
		filters = map[string]any{}
	}
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		out := make(map[string]any, len(filters)+1)
		for k, v := range filters {
			out[k] = v
		}
		field := tenant.CustomerScopeField(entityKey)
		if field == "" || strings.TrimSpace(scope.CustomerID) == "" || scope.CustomerScopeValue(entityKey) == "" {
			out["id"] = "00000000-0000-0000-0000-000000000000"
		} else {
			out[field] = scope.CustomerScopeValue(entityKey)
		}
		return out
	}
	canon := NormalizeResource(strings.ToLower(strings.TrimSpace(entityKey)))
	if field, owner, ok := ownRecordsOnly(ctx, scope, canon); ok {
		out := make(map[string]any, len(filters)+1)
		for k, v := range filters {
			out[k] = v
		}
		// A list that names ids keeps naming them: it gets the caller's row
		// when it asks for it and nothing when it asks for other rows.
		if field == "id" && !idFilterAdmits(filters["id"], owner) {
			owner = "00000000-0000-0000-0000-000000000000"
		}
		out[field] = owner
		return out
	}
	if !DataScopeEntityEnabled(canon) {
		return filters
	}

	if tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return filters
	}

	dataScope := resolveDataScopeType(ctx, scope)
	if dataScope == "" || dataScope == "all" {
		return filters
	}

	out := make(map[string]any, len(filters)+1)
	for k, v := range filters {
		out[k] = v
	}

	switch dataScope {
	case "company":
		if entitypolicy.IsCompanyScoped(entityKey) {
			if scope.CompanyID != "" {
				out["company_id"] = scope.CompanyID
			} else {
				// A company-scoped role with no company in the session sees
				// nothing, as a get by id already answers (PassesDataScope).
				out["id"] = noRecordID
			}
		}
	case "own":
		userID := strings.TrimSpace(scope.UserID)
		if userID != "" {
			out["created_by"] = userID
		} else {
			out["id"] = noRecordID
		}
	default:
		// An unknown scope type is a misconfigured role: it sees nothing
		// rather than everything.
		out["id"] = noRecordID
	}

	return out
}

// noRecordID is an id no record has: a filter on it matches nothing.
const noRecordID = "00000000-0000-0000-0000-000000000000"

// ownRecordsOnly names the self-service entities: a caller without the
// authority over them sees only their own. Expense claims: without
// expense:approve (manager, accountant, admins), the claims they filed
// (created_by). Payslips: without payrollrun:view (payroll staff), their own
// pay (employee_id is the session's employee). Companies: without
// company:edit, the company the session is bound to. Leave and time records:
// without authority over people's (see managesPeoplesLeaveAndTime), their
// own. It returns the field and the value a record must have.
func ownRecordsOnly(ctx context.Context, scope tenant.Scope, canon string) (field, owner string, ok bool) {
	// A notification is its recipient's inbox, for every role: an admin's
	// bell holds the admin's notifications, not the whole company's.
	if canon == "notification" {
		return "auth_user_id", ownerValue(scope.UserID), true
	}
	if tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return "", "", false
	}
	switch canon {
	case "company":
		// company:view is the navigation grant every staff role holds. It is
		// not a view of the tenant's other companies: those are listed for a
		// role that edits companies and for a user with a role in several.
		id := strings.TrimSpace(scope.CompanyID)
		if id == "" || tokenNamesAnotherCompany(ctx, id) ||
			CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "company", ActionEdit) == nil {
			return "", "", false
		}
		return "id", id, true
	case "expense":
		if HasPermissionCtx(ctx, "expense", ActionApprove) {
			return "", "", false
		}
		return "created_by", ownerValue(scope.UserID), true
	case "payslip":
		if HasPermissionCtx(ctx, "payrollrun", ActionView) {
			return "", "", false
		}
		return "employee_id", ownerValue(scope.EmployeeID), true
	case "cashiersession":
		if SeesEveryTillSession(ctx) {
			return "", "", false
		}
		return "cashier_id", ownerValue(scope.EmployeeID), true
	}
	if hrOwnRecordEntities[canon] && !managesPeoplesLeaveAndTime(ctx, canon) {
		return "employee_id", ownerValue(scope.EmployeeID), true
	}
	return "", "", false
}

// SeesEveryTillSession reports whether the caller oversees the tills
// (pos:admin, a manager, or pos:approve, a supervisor). Everyone else, a
// cashier, sees only the sessions they worked: the session list, the session
// details and the end-of-day report all read CashierSession through this.
func SeesEveryTillSession(ctx context.Context) bool {
	silent := plugincaps.WithSilentPermissionCheck(ctx)
	return CheckPermission(silent, "pos", ActionAdmin) == nil || CheckPermission(silent, "pos", ActionApprove) == nil
}

// tokenNamesAnotherCompany reports whether the session token lists a company
// other than id among those the user has a role in.
func tokenNamesAnotherCompany(ctx context.Context, id string) bool {
	claims, _ := ctx.Value(ClaimsContextKey).(*Claims)
	if claims == nil {
		return false
	}
	for _, c := range claims.Companies {
		if other := strings.TrimSpace(c.ID); other != "" && other != id {
			return true
		}
	}
	return false
}

// idFilterAdmits reports whether a client filter on id (none, one id, or an
// $in list) asks for id.
func idFilterAdmits(filter any, id string) bool {
	switch v := filter.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == id
	case map[string]any:
		in, _ := v["$in"].([]any)
		for _, candidate := range in {
			if s, ok := candidate.(string); ok && strings.TrimSpace(s) == id {
				return true
			}
		}
	}
	return false
}

// ownerValue is the value an own-records filter matches; a caller without
// one matches nothing. The placeholder is no id (ids are UUIDs) and has to be
// text Postgres accepts as a parameter: a NUL byte failed the whole query.
func ownerValue(id string) string {
	if id = strings.TrimSpace(id); id != "" {
		return id
	}
	return "-no-owner-"
}

func resolveDataScopeType(ctx context.Context, scope tenant.Scope) string {
	if scope.IsCustomer() {
		return "customer"
	}
	if policy := LoadRolePolicyForScope(ctx, scope.RoleID, scope.Role, scope.TenantID); policy != nil {
		if policy.DataScope != nil {
			if t, ok := policy.DataScope["type"].(string); ok {
				t = strings.ToLower(strings.TrimSpace(t))
				if t != "" {
					return t
				}
			}
		}
	}
	if scope.RoleID != "" {
		return "company"
	}
	switch strings.ToLower(strings.TrimSpace(scope.Role)) {
	case "sales_rep", "cashier", "employee":
		return "own"
	case "viewer", "read_only", "customer":
		return "company"
	default:
		return "company"
	}
}

// ResolveDataScopeTypeForBootstrap exposes data scope type for bootstrap payloads.
func ResolveDataScopeTypeForBootstrap(ctx context.Context, scope tenant.Scope) string {
	return resolveDataScopeType(ctx, scope)
}

// DataScopeType is the caller's row data scope type, as ApplyDataScopeToFilters
// applies it to the data-scope entities: "customer" for portal callers, "all"
// for admins, otherwise the role's type ("company", "own", ...).
func DataScopeType(ctx context.Context) string {
	scope := tenant.FromContext(ctx)
	if !scope.IsCustomer() && (tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role)) {
		return "all"
	}
	return resolveDataScopeType(ctx, scope)
}

func scopeRecordString(record map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := record[k]; ok && v != nil {
			return strings.TrimSpace(asScopeString(v))
		}
	}
	return ""
}

func asScopeString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

// PassesDataScope checks whether a fetched record is visible under the caller's data scope.
func PassesDataScope(ctx context.Context, entityKey string, record map[string]any) bool {
	if record == nil {
		return false
	}
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		field := tenant.CustomerScopeField(entityKey)
		return field != "" && strings.TrimSpace(scope.CustomerID) != "" &&
			scope.CustomerScopeValue(entityKey) != "" && scopeRecordString(record, field) == scope.CustomerScopeValue(entityKey)
	}
	canon := NormalizeResource(strings.ToLower(strings.TrimSpace(entityKey)))
	if field, owner, ok := ownRecordsOnly(ctx, scope, canon); ok {
		if field == "created_by" {
			return scopeRecordString(record, "created_by", "created_by_id") == owner
		}
		// The sender of a notification (a mention, an assignment, a workflow
		// run, or an automation with no user) wrote the row for someone else;
		// the write stands, the list stays the inbox.
		if canon == "notification" && scopeRecordString(record, "created_by", "created_by_id") == strings.TrimSpace(scope.UserID) {
			return true
		}
		return scopeRecordString(record, field) == owner
	}
	if !DataScopeEntityEnabled(canon) {
		return true
	}

	if tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return true
	}

	dataScope := resolveDataScopeType(ctx, scope)
	switch dataScope {
	case "", "all":
		return true
	case "company":
		if scope.CompanyID == "" {
			return false
		}
		return scopeRecordString(record, "company_id") == scope.CompanyID
	case "own":
		userID := strings.TrimSpace(scope.UserID)
		if userID == "" {
			return false
		}
		return scopeRecordString(record, "created_by", "created_by_id", "user_id") == userID
	default:
		return false
	}
}

// StripUnpermittedFields removes fields the role cannot write per field_permissions policy.
func StripUnpermittedFields(
	ctx context.Context,
	entityKey string,
	data map[string]any,
	action Action,
) map[string]any {
	if data == nil {
		return data
	}
	if action != ActionCreate && action != ActionEdit {
		return data
	}

	scope := tenant.FromContext(ctx)
	if tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return data
	}

	policy := LoadRolePolicyForScope(ctx, scope.RoleID, scope.Role, scope.TenantID)
	if policy == nil || len(policy.FieldPermissions) == 0 {
		return data
	}

	canon := NormalizeResource(strings.ToLower(strings.TrimSpace(entityKey)))
	fieldPerms, ok := policy.FieldPermissions[canon]
	if !ok || len(fieldPerms) == 0 {
		return data
	}

	out := make(map[string]any, len(data))
	for k, v := range data {
		if allowed, exists := fieldPerms[k]; exists && !allowed {
			continue
		}
		out[k] = v
	}
	return out
}

// ReadableSearchFields restricts a text match to fields visible to the caller.
// An empty selection would restore repository defaults, so use ID when every
// requested field is restricted.
func ReadableSearchFields(ctx context.Context, entityKey string, fields []string) []string {
	probe := make(map[string]any, len(fields))
	for _, field := range fields {
		probe[field] = true
	}
	visible := StripReadRestrictedFields(ctx, entityKey, probe)
	if len(visible) == len(probe) {
		return fields
	}
	readable := slices.DeleteFunc(slices.Clone(fields), func(field string) bool {
		_, ok := visible[field]
		return !ok
	})
	if len(readable) == 0 {
		return []string{"id"}
	}
	return readable
}

// StripReadRestrictedFields removes fields the caller's role cannot view,
// based on field_permissions in the role policy where the field is explicitly
// set to false. This should be applied to entity rows returned by Get/List
// endpoints. Admins and platform roles bypass all restrictions.
func StripReadRestrictedFields(
	ctx context.Context,
	entityKey string,
	record map[string]any,
) map[string]any {
	if record == nil {
		return record
	}
	scope := tenant.FromContext(ctx)
	if tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return record
	}
	canon := NormalizeResource(strings.ToLower(strings.TrimSpace(entityKey)))
	switch canon {
	case "employee":
		record = stripEmployeeCompensation(ctx, scope, record)
	case "vendor":
		if !HasPermissionCtx(ctx, "vendorbank", ActionView) {
			record = withoutFields(record, entitypolicy.VendorBankFields)
		}
	}
	policy := LoadRolePolicyForScope(ctx, scope.RoleID, scope.Role, scope.TenantID)
	if policy == nil || len(policy.FieldPermissions) == 0 {
		return record
	}
	fieldPerms, ok := policy.FieldPermissions[canon]
	if !ok || len(fieldPerms) == 0 {
		return record
	}
	hidden := func(field string) bool {
		allowed, exists := fieldPerms[field]
		return exists && !allowed
	}
	out := make(map[string]any, len(record))
	for k, v := range record {
		if hidden(k) {
			continue
		}
		out[k] = v
	}
	stripNestedFields(out, hidden)
	return out
}

// nestedRecordColumns are the JSON columns that hold a copy of a record's
// own fields (raw_payload is the model a repository wrote; metadata may echo
// it). A field hidden from a role must be hidden there too.
var nestedRecordColumns = []string{"raw_payload", "metadata"}

// stripNestedFields removes the hidden fields from the JSON copies of the
// record in out, copying each nested object it changes.
func stripNestedFields(out map[string]any, hidden func(string) bool) {
	for _, col := range nestedRecordColumns {
		nested, ok := out[col].(map[string]any)
		if !ok {
			continue
		}
		var clean map[string]any
		for k := range nested {
			if !hidden(k) {
				continue
			}
			if clean == nil {
				clean = make(map[string]any, len(nested))
				for nk, nv := range nested {
					clean[nk] = nv
				}
			}
			delete(clean, k)
		}
		if clean != nil {
			out[col] = clean
		}
	}
}

func stripEmployeeCompensation(ctx context.Context, scope tenant.Scope, record map[string]any) map[string]any {
	own := (scope.EmployeeID != "" && scopeRecordString(record, "id") == scope.EmployeeID) ||
		(scope.UserID != "" && scopeRecordString(record, "user_id") == scope.UserID)
	if own || HasPermissionCtx(ctx, "employeecompensation", ActionView) {
		return record
	}
	return withoutFields(record, entitypolicy.EmployeeCompensationFields)
}

// withoutFields copies record without fields, in its JSON copies too.
func withoutFields(record map[string]any, fields []string) map[string]any {
	out := make(map[string]any, len(record))
	for k, v := range record {
		out[k] = v
	}
	for _, f := range fields {
		delete(out, f)
	}
	stripNestedFields(out, func(field string) bool { return slices.Contains(fields, field) })
	return out
}
