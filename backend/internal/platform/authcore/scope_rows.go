package authcore

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Record scope types (roles.data_scope). DataScopeLocations shows the records
// of the branches named on the person's assignment.
const (
	DataScopeOwn       = "own"
	DataScopeLocations = "locations"
	DataScopeCompany   = "company"
	DataScopeAll       = "all"
)

// rowTest is one condition a record must meet: the column holds one of values,
// or is not set (empty). also names other columns the same fact may be kept
// in on a loaded row.
type rowTest struct {
	field  string
	also   []string
	values []string
	empty  bool
}

func (t rowTest) passes(record map[string]any) bool {
	got := scopeRecordString(record, append([]string{t.field}, t.also...)...)
	if t.empty {
		return got == ""
	}
	return got != "" && slices.Contains(t.values, got)
}

// rowRule is what one role shows of an entity: every record, the company's
// records, or the records that meet every test of at least one alternative.
type rowRule struct {
	every   bool
	company bool
	alts    [][]rowTest
}

func onlyWhere(tests ...rowTest) rowRule { return rowRule{alts: [][]rowTest{tests}} }

func noRows() rowRule { return onlyWhere(rowTest{field: "id", values: []string{noRecordID}}) }

// width orders rules for a caller none of whose roles covers the record: the
// narrowest then stands.
func (r rowRule) width() int {
	switch {
	case r.every:
		return 3
	case r.company:
		return 2
	case len(r.alts) > 1:
		return 1
	}
	return 0
}

// scopedEntity is an entity as the registry spells it (key), the same in lower
// case (name), and as the permission catalog names it (canon): several
// entities can share one permission. figures marks plugincaps.SaleFigures.
type scopedEntity struct {
	key     string
	name    string
	canon   string
	figures bool
}

func scopedEntityFor(entityKey string) scopedEntity {
	if entityKey == plugincaps.SaleFigures {
		return scopedEntity{key: "Sale", name: "sale", canon: "sale", figures: true}
	}
	name := strings.ToLower(strings.TrimSpace(entityKey))
	return scopedEntity{key: entityKey, name: strings.ReplaceAll(name, "_", ""), canon: NormalizeResource(name)}
}

// callerRowRule combines the caller's roles for one action on an entity's
// records. Only the roles that cover it count, each with its own record
// scope: a role that sees the whole company does not widen a record type, or
// an action, that another role gives for the caller's own records.
func callerRowRule(ctx context.Context, scope tenant.Scope, e scopedEntity) rowRule {
	grants := scope.Grants()
	if len(grants) < 2 {
		silent := plugincaps.WithSilentPermissionCheck(ctx)
		return grantRowRule(ctx, scope, scope.MainGrant(), e, func(resource string, action Action) bool {
			return CheckPermission(silent, resource, action) == nil
		})
	}
	covering, sure := coveringGrants(ctx, grants, e, recordAction(ctx))
	rules := grantRowRules(ctx, scope, covering, e)
	if !sure {
		return slices.MinFunc(rules, func(a, b rowRule) int { return a.width() - b.width() })
	}
	return unionRowRules(rules)
}

// coveringGrants are the roles whose record scope applies to action on the
// entity: those that both allow it and opened the running function, else those
// that allow it, else those that opened the function (one that reads the
// records without asking for their own permission). sure is false when no
// role answers for it, and the narrowest of them all then stands.
func coveringGrants(ctx context.Context, grants []tenant.RoleGrant, e scopedEntity, action Action) (covering []tenant.RoleGrant, sure bool) {
	allowing := grantsAllowing(ctx, grants, e, action)
	var opened []tenant.RoleGrant
	if gate := plugincaps.GateFrom(ctx); gate.Resource != "" {
		for _, g := range grants {
			if grantHas(ctx, g, gate.Resource, Action(gate.Action)) {
				opened = append(opened, g)
			}
		}
	}
	var both []tenant.RoleGrant
	for _, g := range allowing {
		if slices.ContainsFunc(opened, g.Same) {
			both = append(both, g)
		}
	}
	for _, set := range [][]tenant.RoleGrant{both, allowing, opened} {
		if len(set) > 0 {
			return set, true
		}
	}
	return grants, false
}

func grantRowRules(ctx context.Context, scope tenant.Scope, grants []tenant.RoleGrant, e scopedEntity) []rowRule {
	rules := make([]rowRule, len(grants))
	for i, g := range grants {
		rules[i] = grantRowRule(ctx, scope, g, e, func(resource string, action Action) bool {
			return grantHas(ctx, g, resource, action)
		})
	}
	return rules
}

func unionRowRules(rules []rowRule) rowRule {
	var out rowRule
	for _, r := range rules {
		if r.every {
			return r
		}
		out.company = out.company || r.company
		for _, alt := range r.alts {
			if !slices.ContainsFunc(out.alts, func(have []rowTest) bool { return sameTests(have, alt) }) {
				out.alts = append(out.alts, alt)
			}
		}
	}
	if out.company {
		out.alts = nil
	}
	return out
}

func sameTests(a, b []rowTest) bool {
	return slices.EqualFunc(a, b, func(x, y rowTest) bool {
		return x.field == y.field && x.empty == y.empty && slices.Equal(x.values, y.values)
	})
}

// recordAction is the action a record is judged for
// (plugincaps.WithRecordAction): reading, unless the caller says otherwise.
func recordAction(ctx context.Context) Action {
	if action := plugincaps.RecordAction(ctx); action != "" {
		return NormalizeAction(action)
	}
	return ActionView
}

func grantHas(ctx context.Context, g tenant.RoleGrant, resource string, action Action) bool {
	res, err := resolveRolePermission(ctx, subjectFromGrant(g), resource, action)
	return err == nil && res.Allowed
}

// grantsAllowing are the roles that allow action on the entity, by its own
// resource or a parent that opens it. Sales figures need the sale grant
// itself: the till grant that opens the sales list does not open the takings.
func grantsAllowing(ctx context.Context, grants []tenant.RoleGrant, e scopedEntity, action Action) []tenant.RoleGrant {
	resources := []string{e.canon}
	if !e.figures {
		resources = append(resources, entitypolicy.ParentPermissionResources(e.key)...)
	}
	var out []tenant.RoleGrant
	for _, g := range grants {
		if slices.ContainsFunc(resources, func(r string) bool { return grantHas(ctx, g, r, action) }) {
			out = append(out, g)
		}
	}
	return out
}

// grantRowRule is what one role shows of an entity's records. can answers
// whether that role allows an action, for the self-service entities a role
// without authority over them sees only its own of.
func grantRowRule(ctx context.Context, scope tenant.Scope, g tenant.RoleGrant, e scopedEntity, can func(string, Action) bool) rowRule {
	// A notification is its recipient's inbox, for every role: an admin's
	// bell holds the admin's notifications, not the whole company's.
	if e.canon == "notification" {
		return onlyWhere(rowTest{field: "auth_user_id", values: []string{ownerValue(scope.UserID)}})
	}
	if tenant.IsTenantAdminRole(g.Role) {
		return rowRule{every: true}
	}
	rule := rowRule{every: true}
	if test, ok := ownRecordsOnly(ctx, scope, e.canon, can); ok {
		rule = onlyWhere(test)
	} else if kind, alsoOwn := grantScopeType(ctx, g, scope.TenantID); scopeTypeApplies(e, kind, alsoOwn) {
		rule = scopeTypeRule(scope, e, kind)
	}
	return withinBranches(ctx, scope, g, e, rule)
}

// scopeTypeApplies reports whether a role's record scope narrows the entity:
// always the ones a built-in own-records role is held to, and for an
// own-records role the further record types its administrator chose.
func scopeTypeApplies(e scopedEntity, kind string, alsoOwn []string) bool {
	return e.figures || DataScopeEntityEnabled(e.canon) ||
		(kind == DataScopeOwn && ownScopeEntities[e.name] && slices.Contains(alsoOwn, e.name))
}

func scopeTypeRule(scope tenant.Scope, e scopedEntity, kind string) rowRule {
	switch kind {
	case "", DataScopeAll:
		return rowRule{every: true}
	case DataScopeCompany, DataScopeLocations:
		if e.figures || !entitypolicy.IsCompanyScoped(e.key) {
			return rowRule{every: true}
		}
		if scope.CompanyID == "" {
			// A company-scoped role with no company in the session sees
			// nothing.
			return noRows()
		}
		return rowRule{company: true}
	case DataScopeOwn:
		if userID := strings.TrimSpace(scope.UserID); userID != "" {
			return onlyWhere(rowTest{field: "created_by", also: []string{"created_by_id", "user_id"}, values: []string{userID}})
		}
	}
	// An unknown scope type is a misconfigured role: it sees nothing rather
	// than everything.
	return noRows()
}

// apply adds the rule to a list's filters.
func (r rowRule) apply(scope tenant.Scope, filters map[string]any) map[string]any {
	if r.every {
		return filters
	}
	out := make(map[string]any, len(filters)+1)
	for k, v := range filters {
		out[k] = v
	}
	if r.company {
		out["company_id"] = scope.CompanyID
		return out
	}
	if len(r.alts) == 1 && len(r.alts[0]) == 1 && len(r.alts[0][0].values) == 1 {
		test := r.alts[0][0]
		value := test.values[0]
		// A list that names ids keeps naming them: it gets the caller's row
		// when it asks for it and nothing when it asks for other rows.
		if test.field == "id" && !idFilterAdmits(filters["id"], value) {
			value = noRecordID
		}
		out[test.field] = value
		return out
	}
	alternatives := make(entitypolicy.RowAlternatives, len(r.alts))
	for i, alt := range r.alts {
		row := make(map[string]any, len(alt))
		for _, test := range alt {
			switch {
			case test.empty:
				row[test.field] = nil
			case len(test.values) == 0:
				row["id"] = noRecordID
			case len(test.values) == 1:
				row[test.field] = test.values[0]
			default:
				in := make([]any, len(test.values))
				for j, v := range test.values {
					in[j] = v
				}
				row[test.field] = map[string]any{"$in": in}
			}
		}
		alternatives[i] = row
	}
	out[entitypolicy.RowAlternativesKey] = alternatives
	return out
}

func (r rowRule) passes(scope tenant.Scope, record map[string]any) bool {
	if r.every {
		return true
	}
	if r.company {
		return scope.CompanyID != "" && scopeRecordString(record, "company_id") == scope.CompanyID
	}
	return slices.ContainsFunc(r.alts, func(alt []rowTest) bool {
		return !slices.ContainsFunc(alt, func(t rowTest) bool { return !t.passes(record) })
	})
}

// columns are the ones a row must carry for the rule to be judged on
// it.
func (r rowRule) columns() []string {
	var out []string
	add := func(c string) {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	if r.company {
		add("company_id")
	}
	for _, alt := range r.alts {
		for _, test := range alt {
			add(test.field)
			for _, c := range test.also {
				add(c)
			}
		}
	}
	slices.Sort(out)
	return out
}
