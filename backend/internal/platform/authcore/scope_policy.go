package authcore

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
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
		entityKey = scopedEntityFor(entityKey).key
		field := tenant.CustomerScopeField(entityKey)
		if field == "" || strings.TrimSpace(scope.CustomerID) == "" || scope.CustomerScopeValue(entityKey) == "" {
			out["id"] = noRecordID
		} else {
			out[field] = scope.CustomerScopeValue(entityKey)
		}
		return out
	}
	return callerRowRule(ctx, scope, scopedEntityFor(entityKey)).apply(scope, filters)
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
// own. Identity papers and contracts: without employeedocument:approve, their
// own. can answers for the one role being judged.
func ownRecordsOnly(ctx context.Context, scope tenant.Scope, canon string, can func(string, Action) bool) (rowTest, bool) {
	switch canon {
	case "company":
		// company:view is the navigation grant every staff role holds. It is
		// not a view of the tenant's other companies: those are listed for a
		// role that edits companies and for a user with a role in several.
		id := strings.TrimSpace(scope.CompanyID)
		if id == "" || tokenNamesAnotherCompany(ctx, id) || can("company", ActionEdit) {
			return rowTest{}, false
		}
		return rowTest{field: "id", values: []string{id}}, true
	case "expense":
		if can("expense", ActionApprove) || keyReads(ctx, scope, canon) {
			return rowTest{}, false
		}
		return rowTest{field: "created_by", also: []string{"created_by_id"}, values: []string{ownerValue(scope.UserID)}}, true
	case "payslip":
		if can("payrollrun", ActionView) {
			return rowTest{}, false
		}
		return rowTest{field: "employee_id", values: []string{ownerValue(scope.EmployeeID)}}, true
	case "employeedocument", "employmentcontract":
		// Identity papers and contracts are read by whoever handles them and by
		// the employee they are about.
		if can("employeedocument", ActionApprove) {
			return rowTest{}, false
		}
		return rowTest{field: "employee_id", values: []string{ownerValue(scope.EmployeeID)}}, true
	case "cashiersession":
		if can("pos", ActionAdmin) || can("pos", ActionApprove) || keyReads(ctx, scope, canon) {
			return rowTest{}, false
		}
		return rowTest{field: "cashier_id", values: []string{ownerValue(scope.EmployeeID)}}, true
	}
	if hrOwnRecordEntities[canon] && !managesPeoplesLeaveAndTime(canon, can) {
		return rowTest{field: "employee_id", values: []string{ownerValue(scope.EmployeeID)}}, true
	}
	return rowTest{}, false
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

// grantScopeType is the record scope type of one role, and the further record
// types (ownScopeEntities) an administrator holds an own-records role to.
func grantScopeType(ctx context.Context, g tenant.RoleGrant, tenantID string) (kind string, alsoOwn []string) {
	if policy := LoadRolePolicyForScope(ctx, g.RoleID, g.Role, tenantID); policy != nil {
		if t, ok := policy.DataScope["type"].(string); ok {
			if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
				return t, conv.AsStringList(policy.DataScope["records"])
			}
		}
	}
	if g.RoleID != "" {
		return DataScopeCompany, nil
	}
	switch strings.ToLower(strings.TrimSpace(g.Role)) {
	case "sales_rep", "cashier", "employee":
		return DataScopeOwn, nil
	}
	return DataScopeCompany, nil
}

// ResolveDataScopeTypeForBootstrap exposes data scope type for bootstrap payloads.
func ResolveDataScopeTypeForBootstrap(ctx context.Context, scope tenant.Scope) string {
	return DataScopeType(tenant.WithScope(ctx, scope), "")
}

// DataScopeType is how much of the company the caller's records of resource
// cover: "customer" for portal callers, "all" for admins, otherwise the widest
// type among the roles that let them see it ("company", "locations" for chosen
// branches, "own"). An empty resource asks about the permission the running
// function was opened with, or about the roles as a whole outside one.
func DataScopeType(ctx context.Context, resource string) string {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		return "customer"
	}
	grants := scope.Grants()
	if len(grants) == 0 {
		grants = []tenant.RoleGrant{scope.MainGrant()}
	}
	widest := true
	if len(grants) > 1 {
		if resource == "" {
			resource = plugincaps.GateFrom(ctx).Resource
		}
		if resource != "" {
			grants, widest = coveringGrants(ctx, grants, scopedEntityFor(resource), ActionView)
		}
	}
	best, bestWidth := "", -1
	for _, g := range grants {
		kind := grantCoverage(ctx, g, scope.TenantID)
		width := dataScopeWidth[kind]
		if bestWidth < 0 || (widest && width > bestWidth) || (!widest && width < bestWidth) {
			best, bestWidth = kind, width
		}
	}
	return best
}

var dataScopeWidth = map[string]int{DataScopeOwn: 1, DataScopeLocations: 2, DataScopeCompany: 3, DataScopeAll: 4}

func grantCoverage(ctx context.Context, g tenant.RoleGrant, tenantID string) string {
	if tenant.IsTenantAdminRole(g.Role) {
		return DataScopeAll
	}
	kind, _ := grantScopeType(ctx, g, tenantID)
	if kind == DataScopeCompany || kind == DataScopeAll {
		if _, limited := grantBranches(ctx, g, tenantID); limited {
			return DataScopeLocations
		}
	}
	return kind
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
	e := scopedEntityFor(entityKey)
	// The sender of a notification (a mention, an assignment, a workflow
	// run, or an automation with no user) wrote the row for someone else;
	// the write stands, the list stays the inbox.
	if e.canon == "notification" && scopeRecordString(record, "created_by", "created_by_id") == strings.TrimSpace(scope.UserID) {
		return true
	}
	return callerRowRule(ctx, scope, e).passes(scope, record)
}

// DataScopeColumns lists the columns PassesDataScope reads off a row of the
// entity for this caller; a list has to select them for its rows to pass. It
// is empty for a caller who sees every row.
func DataScopeColumns(ctx context.Context, entityKey string) []string {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		if field := tenant.CustomerScopeField(entityKey); field != "" {
			return []string{field}
		}
		return nil
	}
	return callerRowRule(ctx, scope, scopedEntityFor(entityKey)).columns()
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

	// A patch says nothing about whose record it changes, whatever columns it
	// names; a new record is judged on what it is about to be.
	var record map[string]any
	if action == ActionCreate {
		record = data
	}
	if tenant.FromContext(ctx).IsCustomer() {
		data = withoutCustomFields(data)
	}
	hidden := hiddenFields(ctx, tenant.FromContext(ctx), entityKey, action, record)
	if hidden == nil {
		return data
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		if !hidden(k) {
			out[k] = v
		}
	}
	if values, ok := out[customfields.Column]; ok {
		out[customfields.Column] = withoutHiddenCustomFields(values, hidden)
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
// set to false (see hiddenFields for several roles). This should be applied to entity rows returned by Get/List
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
	// What a company notes on its records in fields of its own is for its
	// staff, not for the customer who reads their order in the portal.
	if scope.IsCustomer() {
		record = withoutCustomFields(record)
	}
	canon := NormalizeResource(strings.ToLower(strings.TrimSpace(entityKey)))
	switch canon {
	case "employee":
		record = stripEmployeeCompensation(ctx, scope, record)
	case "vendor":
		if !HasPermissionCtx(ctx, "vendorbank", ActionView) {
			record = withoutFields(record, entitypolicy.VendorBankFields)
		}
	case "auditlog", "auditlogs":
		record = readableAuditEntry(ctx, record)
	}
	hidden := hiddenFields(ctx, scope, entityKey, ActionView, record)
	if hidden == nil {
		return record
	}
	out := make(map[string]any, len(record))
	for k, v := range record {
		if hidden(k) {
			continue
		}
		out[k] = v
	}
	if values, ok := out[customfields.Column]; ok {
		out[customfields.Column] = withoutHiddenCustomFields(values, hidden)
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
