package authcore

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// hiddenFields answers which fields of an entity the caller may not read (or,
// for a create or edit, write). Nil means none.
//
// With several roles a field one of them hides shows only through another
// that allows the same action on the same record: a role whose own scope does
// not reach the record is left out, so one that shows costs on a person's own
// orders does not show them on everybody's. When it cannot be told that any
// role reaches the record, a field one of them hides stays hidden.
//
// A till session also keeps hidden what the roles of the person who signed in
// hide.
func hiddenFields(ctx context.Context, scope tenant.Scope, entityKey string, action Action, record map[string]any) func(string) bool {
	hidden := hiddenByRoles(ctx, scope, entityKey, action, record)
	person, ok := scope.PersonScope()
	if !ok {
		return hidden
	}
	own := hiddenByRoles(ctx, person, entityKey, action, record)
	if hidden == nil || own == nil {
		if hidden == nil {
			return own
		}
		return hidden
	}
	return func(field string) bool { return hidden(field) || own(field) }
}

func hiddenByRoles(ctx context.Context, scope tenant.Scope, entityKey string, action Action, record map[string]any) func(string) bool {
	if tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	e := scopedEntityFor(entityKey)
	grants := scope.Grants()
	if len(grants) == 0 {
		grants = []tenant.RoleGrant{scope.MainGrant()}
	}
	rules := make([]map[string]bool, len(grants))
	restricted := false
	for i, g := range grants {
		if policy := LoadRolePolicyForScope(ctx, g.RoleID, g.Role, scope.TenantID); policy != nil {
			rules[i] = policy.fieldRules(e.canon, action)
			restricted = restricted || slices.Contains(valuesOf(rules[i]), false)
		}
	}
	if !restricted {
		return nil
	}
	hides := func(rule map[string]bool, field string) bool {
		allowed, named := rule[field]
		if !named && strings.HasPrefix(field, customfields.Prefix) {
			allowed, named = rule[customfields.Column]
		}
		return named && !allowed
	}
	if len(grants) == 1 {
		return func(field string) bool { return hides(rules[0], field) }
	}
	var allowing []int
	if covering, sure := coveringGrants(ctx, grants, e, action); sure {
		for i, g := range grants {
			if slices.ContainsFunc(covering, g.Same) {
				allowing = append(allowing, i)
			}
		}
	}
	showing := allowing
	if len(allowing) > 1 {
		showing = slices.DeleteFunc(slices.Clone(allowing), func(i int) bool {
			return !grantRowRules(ctx, scope, grants[i:i+1], e)[0].reaches(scope, record, action)
		})
	}
	if len(showing) == 0 {
		candidates := allowing
		if len(candidates) == 0 {
			candidates = allIndexes(len(grants))
		}
		return func(field string) bool {
			return slices.ContainsFunc(candidates, func(i int) bool { return hides(rules[i], field) })
		}
	}
	return func(field string) bool {
		return !slices.ContainsFunc(showing, func(i int) bool { return !hides(rules[i], field) })
	}
}

// fieldRules are the role's rules on the fields of a record type for action: a
// write is also held to the fields it shows but does not let change, and a read
// to the copies of what it hides elsewhere.
func (p *RolePolicy) fieldRules(canon string, action Action) map[string]bool {
	hidden, readOnly := p.FieldPermissions[canon], p.FieldPermissions[canon+readOnlySuffix]
	if action != ActionCreate && action != ActionEdit {
		return p.withCopies(canon, hidden)
	}
	if len(readOnly) == 0 {
		return hidden
	}
	merged := maps.Clone(readOnly)
	for field, allowed := range hidden {
		if was, named := merged[field]; !named || was {
			merged[field] = allowed
		}
	}
	return merged
}

// reaches reports whether the role's scope takes in the record a field is read
// from or written to. A list of field names, or a patch, does not carry the
// columns a narrower scope reads, and is then not in reach; a new record is
// its creator's own.
func (r rowRule) reaches(scope tenant.Scope, record map[string]any, action Action) bool {
	if r.every {
		return true
	}
	if r.company {
		company := scopeRecordString(record, "company_id")
		return company == "" || company == scope.CompanyID
	}
	return slices.ContainsFunc(r.alts, func(alt []rowTest) bool {
		return !slices.ContainsFunc(alt, func(t rowTest) bool {
			if t.field == "company_id" && scopeRecordString(record, "company_id") == "" {
				return false
			}
			if action == ActionCreate && t.field == "created_by" {
				return false
			}
			return !t.passes(record)
		})
	})
}

func allIndexes(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func valuesOf(m map[string]bool) []bool {
	out := make([]bool, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// MayWriteField reports whether the caller's roles let them set field on a
// record of entityKey they create or edit (action).
func MayWriteField(ctx context.Context, entityKey, field string, action Action) bool {
	hidden := hiddenFields(ctx, tenant.FromContext(ctx), entityKey, action, nil)
	return hidden == nil || !hidden(field)
}

// MayCreateWith is MayWriteField for a new record, in the shape the entity
// repository takes it (SetCreateAccess).
func MayCreateWith(ctx context.Context, entityKey, field string) bool {
	return MayWriteField(ctx, entityKey, field, ActionCreate)
}

// VisibleCustomFields are the ones of fields the caller's screens show: of the
// record types they may open, without those their roles hide. Portal customers
// have none.
func VisibleCustomFields(ctx context.Context, fields customfields.Fields) customfields.Fields {
	scope := tenant.FromContext(ctx)
	out := customfields.Fields{}
	if scope.IsCustomer() {
		return out
	}
	quiet := plugincaps.WithSilentPermissionCheck(ctx)
	hides := map[string]func(string) bool{}
	for _, f := range fields {
		hidden, asked := hides[f.Entity]
		if !asked {
			hidden = hiddenFields(ctx, scope, f.Entity, ActionView, nil)
			if CheckPermission(quiet, f.Entity, ActionView) != nil {
				hidden = func(string) bool { return true }
			}
			hides[f.Entity] = hidden
		}
		if hidden == nil || !hidden(f.Name()) {
			out = append(out, f)
		}
	}
	return out
}

// withoutCustomFields copies record without the company's own fields.
func withoutCustomFields(record map[string]any) map[string]any {
	out := maps.Clone(record)
	maps.DeleteFunc(out, func(field string, _ any) bool {
		return field == customfields.Column || strings.HasPrefix(field, customfields.Prefix)
	})
	return out
}

// withoutHiddenCustomFields copies values, what a record or a payload has in
// custom_fields, without the ones hidden names.
func withoutHiddenCustomFields(values any, hidden func(string) bool) any {
	fields, ok := values.(map[string]any)
	if !ok {
		return values
	}
	out := make(map[string]any, len(fields))
	for key, value := range fields {
		if !hidden(customfields.Prefix + key) {
			out[key] = value
		}
	}
	return out
}

// HiddenFields lists, for the session's screens, the fields each entity hides
// from the caller when reading, whatever record they appear on.
func HiddenFields(ctx context.Context) map[string][]string {
	return keptFields(ctx, ActionView)
}

// ReadOnlyFields lists the fields each entity shows the caller but does not
// let them change.
func ReadOnlyFields(ctx context.Context) map[string][]string {
	hidden := HiddenFields(ctx)
	out := map[string][]string{}
	for entity, fields := range keptFields(ctx, ActionEdit) {
		for _, field := range fields {
			if !slices.Contains(hidden[entity], field) {
				out[entity] = append(out[entity], field)
			}
		}
	}
	return out
}

func keptFields(ctx context.Context, action Action) map[string][]string {
	scope := tenant.FromContext(ctx)
	if tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	named := map[string][]string{}
	name := func(entity, field string) {
		if !slices.Contains(named[entity], field) {
			named[entity] = append(named[entity], field)
		}
	}
	if action == ActionView {
		for entity, copies := range copiedFields {
			for field := range copies {
				name(entity, field)
			}
		}
	}
	grants := scope.Grants()
	if person, ok := scope.PersonScope(); ok {
		grants = append(grants, person.Grants()...)
	}
	for _, g := range grants {
		policy := LoadRolePolicyForScope(ctx, g.RoleID, g.Role, scope.TenantID)
		if policy == nil {
			continue
		}
		for key, fields := range policy.FieldPermissions {
			entity := strings.TrimSuffix(key, readOnlySuffix)
			for field, allowed := range fields {
				if !allowed {
					name(entity, field)
				}
			}
		}
	}
	out := map[string][]string{}
	for entity, fields := range named {
		hidden := hiddenFields(ctx, scope, entity, action, nil)
		if hidden == nil {
			continue
		}
		for _, field := range fields {
			if hidden(field) {
				out[entity] = append(out[entity], field)
			}
		}
		slices.Sort(out[entity])
		if len(out[entity]) == 0 {
			delete(out, entity)
		}
	}
	return out
}
