package authcore

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// readOnlySuffix marks the fields a role reads but does not write in
// roles.field_permissions: {"product:edit": {"cost_price": false}}. A field it
// may not read either is under the record type alone.
const readOnlySuffix = ":edit"

// RoleFieldRule keeps one field of a record type from a role: hidden, or shown
// and not to be changed.
type RoleFieldRule struct {
	Resource string
	Field    string
	ReadOnly bool
}

// RoleActionRule is something a role never allows, whatever its permissions
// say. Resource "*" is every record type.
type RoleActionRule struct {
	Resource string
	Action   string
}

// RoleRules are the rules an administrator sets on a custom role beside its
// permissions: whose records it reaches, which fields it keeps, and what it
// never allows.
type RoleRules struct {
	// Scope is DataScopeCompany, DataScopeLocations or DataScopeOwn.
	Scope string
	// OwnRecords are the record types a role on its own records is held to,
	// beyond those every such role is.
	OwnRecords []string
	Fields     []RoleFieldRule
	Never      []RoleActionRule
}

// OwnScopeRecords are the record types OwnRecords may name.
func OwnScopeRecords() []string {
	out := make([]string, 0, len(ownScopeEntities))
	for entity := range ownScopeEntities {
		out = append(out, entity)
	}
	slices.Sort(out)
	return out
}

var (
	ruleFieldPattern = regexp.MustCompile(`^(custom_fields\.)?[a-z][a-z0-9_]{0,62}$`)
	ruleActions      = []Action{
		ActionView, ActionCreate, ActionEdit, ActionDelete, ActionApprove, ActionExport, ActionImport, ActionManage,
		ActionVoid, ActionAccess, ActionConfigure, ActionReceive, ActionAssign, ActionArchive, ActionRestore, ActionPublish,
	}
	// fixedFields hold a record together: a role that cannot see or send them
	// cannot use the record at all.
	fixedFields = map[string]bool{
		"id": true, "tenant_id": true, "company_id": true, "created_by": true, "created_by_id": true,
		"created_at": true, "updated_at": true, "raw_payload": true, "metadata": true, "status": true,
	}
)

// NormalizeRoleRules checks the rules and returns them in the form they are
// stored in: canonical names, each rule once.
func NormalizeRoleRules(rules RoleRules) (RoleRules, error) {
	out := RoleRules{Scope: strings.ToLower(strings.TrimSpace(rules.Scope))}
	switch out.Scope {
	case "":
		out.Scope = DataScopeCompany
	case DataScopeCompany, DataScopeLocations, DataScopeOwn:
	default:
		return out, ruleError("data_scope", "choose whose records the role reaches: the whole company, chosen branches, or its own")
	}
	for _, name := range rules.OwnRecords {
		entity := scopedEntityFor(name).name
		if !ownScopeEntities[entity] {
			return out, ruleError("data_scope", fmt.Sprintf("a role cannot be held to its own %q records", name))
		}
		if !slices.Contains(out.OwnRecords, entity) {
			out.OwnRecords = append(out.OwnRecords, entity)
		}
	}
	if len(out.OwnRecords) > 0 && out.Scope != DataScopeOwn {
		return out, ruleError("data_scope", "record types are chosen only for a role on its own records")
	}
	slices.Sort(out.OwnRecords)
	for _, rule := range rules.Fields {
		rule.Resource, rule.Field = NormalizeResource(rule.Resource), strings.ToLower(strings.TrimSpace(rule.Field))
		if !knownRuleResource(rule.Resource) {
			return out, ruleError("field_rules", fmt.Sprintf("%q is not a record type", rule.Resource))
		}
		if !ruleFieldPattern.MatchString(rule.Field) || fixedFields[rule.Field] {
			return out, ruleError("field_rules", fmt.Sprintf("the field %q of %s cannot be kept from a role", rule.Field, rule.Resource))
		}
		same := slices.IndexFunc(out.Fields, func(have RoleFieldRule) bool {
			return have.Resource == rule.Resource && have.Field == rule.Field
		})
		switch {
		case same < 0:
			out.Fields = append(out.Fields, rule)
		case !rule.ReadOnly:
			// Hidden is the stricter of the two.
			out.Fields[same].ReadOnly = false
		}
	}
	for _, rule := range rules.Never {
		rule.Resource = strings.TrimSpace(rule.Resource)
		if rule.Resource != "*" {
			rule.Resource = NormalizeResource(rule.Resource)
		}
		action := NormalizeAction(strings.TrimSpace(rule.Action))
		if rule.Resource != "*" && !knownRuleResource(rule.Resource) {
			return out, ruleError("restrictions", fmt.Sprintf("%q is not a record type", rule.Resource))
		}
		if !slices.Contains(ruleActions, action) {
			return out, ruleError("restrictions", fmt.Sprintf("%q is not an action a role can be refused", rule.Action))
		}
		rule.Action = string(action)
		if !slices.Contains(out.Never, rule) {
			out.Never = append(out.Never, rule)
		}
	}
	sortRoleRules(&out)
	return out, nil
}

func ruleError(field, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": field})
}

func sortRoleRules(rules *RoleRules) {
	slices.SortFunc(rules.Fields, func(a, b RoleFieldRule) int {
		return strings.Compare(a.Resource+"|"+a.Field, b.Resource+"|"+b.Field)
	})
	slices.SortFunc(rules.Never, func(a, b RoleActionRule) int {
		return strings.Compare(a.Resource+"|"+a.Action, b.Resource+"|"+b.Action)
	})
}

// knownRuleResource reports whether a rule on resource can match anything: a
// name of the permission catalog, or a registered entity.
func knownRuleResource(resource string) bool {
	if resource == "" {
		return false
	}
	for _, canon := range generatedResourceAliases {
		if canon == resource {
			return true
		}
	}
	roleRegistryMu.RLock()
	defer roleRegistryMu.RUnlock()
	for _, role := range roleRegistry {
		if _, named := role.Permissions[resource]; named {
			return true
		}
	}
	return entitypolicy.HasBehavior(resource)
}

// RoleRulesOf reads the rules stored on a roles row.
func RoleRulesOf(row map[string]any) (RoleRules, error) {
	rules := RoleRules{Scope: DataScopeCompany}
	raw, err := ruleColumn(row["data_scope"])
	if err != nil {
		return rules, err
	}
	if len(raw) > 0 {
		scope, err := parseRoleDataScope(raw)
		if err != nil {
			return rules, err
		}
		if kind := strings.ToLower(strings.TrimSpace(conv.AsString(scope["type"]))); kind != "" {
			rules.Scope = kind
		}
		rules.OwnRecords = conv.AsStringList(scope["records"])
	}
	if raw, err = ruleColumn(row["field_permissions"]); err != nil {
		return rules, err
	}
	if len(raw) > 0 {
		fields, err := parseFieldPermissions(raw)
		if err != nil {
			return rules, fmt.Errorf("parse role field_permissions: %w", err)
		}
		for resource, names := range fields {
			resource, readOnly := strings.CutSuffix(resource, readOnlySuffix)
			for field, allowed := range names {
				if !allowed && (!readOnly || !isHiddenIn(fields, resource, field)) {
					rules.Fields = append(rules.Fields, RoleFieldRule{Resource: resource, Field: field, ReadOnly: readOnly})
				}
			}
		}
	}
	if raw, err = ruleColumn(row["restrictions"]); err != nil {
		return rules, err
	}
	if len(raw) > 0 {
		var stored map[string]any
		if err := json.Unmarshal(raw, &stored); err != nil {
			return rules, fmt.Errorf("parse role restrictions: %w", err)
		}
		deny, _ := stored["deny"].(map[string]any)
		for resource, value := range deny {
			actions, _ := restrictionActions(value)
			for _, action := range actions {
				rules.Never = append(rules.Never, RoleActionRule{Resource: resource, Action: action})
			}
		}
	}
	sortRoleRules(&rules)
	return rules, nil
}

func isHiddenIn(fields map[string]map[string]bool, resource, field string) bool {
	allowed, named := fields[resource][field]
	return named && !allowed
}

// ruleColumn is a JSON column of a roles row as bytes, however the repository
// read it.
func ruleColumn(v any) ([]byte, error) {
	switch raw := v.(type) {
	case nil:
		return nil, nil
	case []byte:
		return raw, nil
	case string:
		return []byte(strings.TrimSpace(raw)), nil
	}
	raw, err := json.Marshal(v)
	if string(raw) == "null" {
		return nil, err
	}
	return raw, err
}

// Columns are the rules as the roles table stores them; every column is set, so
// a rule that was removed is removed there.
func (r RoleRules) Columns() (map[string]any, error) {
	out := map[string]any{"data_scope": nil, "field_permissions": map[string]any{}, "restrictions": map[string]any{}}
	if r.Scope != "" && r.Scope != DataScopeCompany {
		scope := map[string]any{"type": r.Scope}
		if len(r.OwnRecords) > 0 {
			scope["records"] = r.OwnRecords
		}
		// data_scope is a text column.
		raw, err := json.Marshal(scope)
		if err != nil {
			return nil, err
		}
		out["data_scope"] = string(raw)
	}
	if len(r.Fields) > 0 {
		fields := map[string]any{}
		for _, rule := range r.Fields {
			key := rule.Resource
			if rule.ReadOnly {
				key += readOnlySuffix
			}
			names, _ := fields[key].(map[string]any)
			if names == nil {
				names = map[string]any{}
				fields[key] = names
			}
			names[rule.Field] = false
		}
		out["field_permissions"] = fields
	}
	if len(r.Never) > 0 {
		deny := map[string]any{}
		for _, rule := range r.Never {
			actions, _ := deny[rule.Resource].([]string)
			deny[rule.Resource] = append(actions, rule.Action)
		}
		out["restrictions"] = map[string]any{"deny": deny}
	}
	return out, nil
}

// RefuseWiderRules refuses a role that reaches further than the caller's own
// roles do: a caller held to their own records may not hand out a role over
// everybody's, nor one that shows or lets change a field kept from them. The
// permissions themselves are checked one by one before this; gives says which
// the role has.
func RefuseWiderRules(ctx context.Context, rules RoleRules, gives func(resource string, action Action) bool) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	for _, entity := range ownScopeCandidates() {
		for _, action := range []Action{ActionView, ActionEdit} {
			if !gives(entity, action) || !heldToOwnRecords(ctx, scope, entity, action) {
				continue
			}
			if rules.Scope != DataScopeOwn || (!DataScopeEntityEnabled(entity) && !slices.Contains(rules.OwnRecords, entity)) {
				return apperr.Forbidden(fmt.Sprintf("Your own role covers only your own %s records, so this role has to as well.", entity))
			}
		}
	}
	keeps := func(resource, field string, readOnlyIsEnough bool) bool {
		return slices.ContainsFunc(rules.Fields, func(r RoleFieldRule) bool {
			return r.Resource == resource && r.Field == field && (readOnlyIsEnough || !r.ReadOnly)
		})
	}
	for resource, fields := range HiddenFields(ctx) {
		for _, field := range fields {
			if !keeps(resource, field, false) {
				return apperr.Forbidden(fmt.Sprintf("Your own role hides %s on %s, so this role has to hide it too.", field, resource))
			}
		}
	}
	for resource, fields := range ReadOnlyFields(ctx) {
		for _, field := range fields {
			if !keeps(resource, field, true) {
				return apperr.Forbidden(fmt.Sprintf("Your own role may not change %s on %s, so this role may not either.", field, resource))
			}
		}
	}
	return nil
}

// ownScopeCandidates are the record types a role can be held to its own
// records of: those every own-records role is, and those one can name.
func ownScopeCandidates() []string {
	out := OwnScopeRecords()
	for entity := range generatedDataScopeEntities {
		out = append(out, entity)
	}
	slices.Sort(out)
	return out
}

// heldToOwnRecords reports whether the caller has action on entity, and only
// for their own records.
func heldToOwnRecords(ctx context.Context, scope tenant.Scope, entity string, action Action) bool {
	e := scopedEntityFor(entity)
	grants := grantsAllowing(ctx, scope.Grants(), e, action)
	for _, g := range grants {
		kind, alsoOwn := grantScopeType(ctx, g, scope.TenantID)
		if kind != DataScopeOwn || (!DataScopeEntityEnabled(e.canon) && !slices.Contains(alsoOwn, e.name)) {
			return false
		}
	}
	return len(grants) > 0
}
