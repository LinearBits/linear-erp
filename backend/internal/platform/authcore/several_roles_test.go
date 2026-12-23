package authcore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// testRole is a role as its administrator set it up: a custom one is keyed by
// id, a tenant's own row of a built-in role by its type.
type testRole struct {
	dataScope    string
	records      []string
	fields       map[string]map[string]bool
	restrictions map[string]any
	grants       map[string]map[string]bool
}

type fakeRows struct {
	rows [][]any
	at   int
}

func (r *fakeRows) Next() bool   { r.at++; return r.at <= len(r.rows) }
func (r *fakeRows) Close() error { return nil }
func (r *fakeRows) Err() error   { return nil }
func (r *fakeRows) Scan(dest ...any) error {
	for i, v := range r.rows[r.at-1] {
		switch d := dest[i].(type) {
		case *string:
			*d = v.(string)
		case *bool:
			*d = v.(bool)
		case *[]byte:
			*d = v.([]byte)
		}
	}
	return nil
}

// fakeRoleDB answers the two role loaders from roles.
type fakeRoleDB map[string]testRole

func (db fakeRoleDB) QueryContext(_ context.Context, query string, args ...any) (Rows, error) {
	key, _ := args[0].(string)
	if strings.Contains(query, "FROM role_permissions") {
		rows := &fakeRows{}
		for resource, actions := range db[key].grants {
			for action, granted := range actions {
				rows.rows = append(rows.rows, []any{resource, action, granted})
			}
		}
		return rows, nil
	}
	if strings.Contains(query, "base_role_type = $2") {
		key, _ = args[1].(string)
	}
	role, ok := db[key]
	if !ok {
		return &fakeRows{}, nil
	}
	raw := func(v any, empty bool) []byte {
		if empty {
			return nil
		}
		out, _ := json.Marshal(v)
		return out
	}
	return &fakeRows{rows: [][]any{{
		raw(map[string]any{"type": role.dataScope, "records": role.records}, role.dataScope == ""),
		raw(role.fields, role.fields == nil),
		raw(role.restrictions, role.restrictions == nil),
	}}}, nil
}

func useRoles(t *testing.T, roles fakeRoleDB) {
	t.Helper()
	policies, custom, abac := getRolePolicyLoader(), getCustomRoleLoader(), getABACEvaluator()
	t.Cleanup(func() {
		SetRolePolicyLoader(policies)
		SetCustomRoleLoader(custom)
		SetABACEvaluator(abac)
	})
	SetRolePolicyLoader(NewRolePolicyLoader(roles))
	SetCustomRoleLoader(NewCustomRoleLoader(roles))
	SetABACEvaluator(NewRolePolicyABACEvaluator())
}

type fakeRegisters map[string][]string

func (f fakeRegisters) RegisterWarehouse(_ context.Context, _, _, registerID string) (string, bool, error) {
	for warehouse, registers := range f {
		if slices.Contains(registers, registerID) {
			return warehouse, true, nil
		}
	}
	return "", false, nil
}

func (f fakeRegisters) RegistersIn(_ context.Context, _, _ string, warehouses []string) ([]string, error) {
	var out []string
	for _, w := range warehouses {
		out = append(out, f[w]...)
	}
	return out, nil
}

func useRegisters(t *testing.T, byWarehouse map[string][]string) {
	t.Helper()
	t.Cleanup(func() { SetBranchRegisters(nil) })
	SetBranchRegisters(func(context.Context) (plugincaps.POSRegistersPort, error) { return fakeRegisters(byWarehouse), nil })
}

func grantOf(role string) tenant.RoleGrant { return tenant.RoleGrant{Role: role, CompanyID: "c1"} }

func customGrant(id, base string) tenant.RoleGrant {
	return tenant.RoleGrant{Role: base, RoleID: id, BaseRoleType: base, CompanyID: "c1"}
}

func inBranches(g tenant.RoleGrant, warehouses ...string) tenant.RoleGrant {
	g.WarehouseIDs = warehouses
	return g
}

// withRoles is u1 (employee e1) in company c1 of tenant t1 with these roles.
func withRoles(main tenant.RoleGrant, others ...tenant.RoleGrant) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "e1",
		Role: main.Role, RoleID: main.RoleID, BaseRoleType: main.BaseRoleType,
		Held: tenant.Held(main.WarehouseIDs, others),
	})
}

func can(ctx context.Context, resource string, action Action) bool {
	return CheckPermission(ctx, resource, action) == nil
}

func TestSeveralRolesAllowWhatAnyOneAllows(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	cashier := withRoles(grantOf("cashier"))
	both := withRoles(grantOf("accountant"), grantOf("cashier"))
	for _, tc := range []struct {
		resource string
		action   Action
		alone    bool
		both     bool
	}{
		{"sale", ActionCreate, true, true},
		{"journalentry", ActionCreate, false, true},
		{"expense", ActionApprove, false, true},
		// Neither role: two roles are not a third one.
		{"sale", ActionVoid, false, false},
		{"stockadjustment", ActionCreate, false, false},
		{"accesscontrol", ActionManage, false, false},
	} {
		if got := can(cashier, tc.resource, tc.action); got != tc.alone {
			t.Errorf("cashier %s:%s = %t, want %t", tc.resource, tc.action, got, tc.alone)
		}
		if got := can(both, tc.resource, tc.action); got != tc.both {
			t.Errorf("cashier who is also accountant %s:%s = %t, want %t", tc.resource, tc.action, got, tc.both)
		}
	}
}

func TestRolesOfAnotherCompanyOrKindDoNotAddUp(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	elsewhere := grantOf("accountant")
	elsewhere.CompanyID = "c2"
	if can(withRoles(grantOf("cashier"), elsewhere), "journalentry", ActionView) {
		t.Error("a role given in another company opens this one")
	}
	everywhere := grantOf("accountant")
	everywhere.CompanyID = ""
	if !can(withRoles(grantOf("cashier"), everywhere), "journalentry", ActionView) {
		t.Error("a role that covers every company does not open this one")
	}
	for _, alone := range []string{"customer", "api_key", "setup_admin", "platform_admin", "pos_admin", "pos_supervisor", "pos_user"} {
		if got := len(tenant.GrantsIn(tenant.RoleGrant{Role: alone}, []tenant.RoleGrant{grantOf("manager")}, "c1")); got != 1 {
			t.Errorf("a %s session was given a further staff role", alone)
		}
		if got := len(tenant.GrantsIn(grantOf("cashier"), []tenant.RoleGrant{{Role: alone}}, "c1")); got != 1 {
			t.Errorf("a cashier was given the %s session role", alone)
		}
	}
	if can(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Held: tenant.Held(nil, []tenant.RoleGrant{grantOf("manager")})}), "sale", ActionView) {
		t.Error("a caller without a main role was let in by a further one")
	}
}

// The roles in a token are not combined with those of a scope someone else put
// in the context.
func TestTokenRolesAreNotMixedWithTheScopes(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	ctx := withRoles(grantOf("cashier"), grantOf("accountant"))
	ctx = context.WithValue(ctx, ClaimsContextKey, &Claims{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	if can(ctx, "journalentry", ActionView) {
		t.Error("the token names one role, and the scope's further role was used with it")
	}
	ctx = context.WithValue(withRoles(grantOf("cashier")), ClaimsContextKey, &Claims{
		UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "cashier", OtherRoles: []tenant.RoleGrant{grantOf("accountant")},
	})
	if !can(ctx, "journalentry", ActionView) {
		t.Error("the token's further role was not used")
	}
}

func TestAnAPIKeyKeepsToItsScopes(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	held := []tenant.RoleGrant{grantOf("manager")}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "api_key", Held: tenant.Held(nil, held)})
	ctx = context.WithValue(ctx, ClaimsContextKey, &Claims{TenantID: "t1", CompanyID: "c1", Role: "api_key", APIScopes: []string{"read:customer"}, OtherRoles: held})
	if can(ctx, "sale", ActionView) || !can(ctx, "customer", ActionView) {
		t.Error("a key answers to its scopes, not to the roles of whoever made it")
	}
}

func TestWhatOneRoleNeverAllowsNoOtherRoleAllows(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"no-customers": {restrictions: map[string]any{"deny": map[string]any{"customer": []string{"edit"}}}},
		"clerk":        {grants: map[string]map[string]bool{"customer": {"edit": false}}},
	})
	restricted := customGrant("no-customers", "supervisor")
	for name, ctx := range map[string]context.Context{
		"on its own":                                 withRoles(restricted),
		"beside one that does not allow it":          withRoles(restricted, grantOf("cashier")),
		"beside one that switches it off":            withRoles(restricted, customGrant("clerk", "sales_rep")),
		"beside one that allows it":                  withRoles(restricted, grantOf("sales_rep")),
		"beside a stronger one that allows it":       withRoles(grantOf("manager"), restricted),
		"held second, the other one named the first": withRoles(grantOf("sales_rep"), restricted),
	} {
		if can(ctx, "customer", ActionEdit) {
			t.Errorf("the restriction does not hold %s", name)
		}
	}
	both := withRoles(restricted, grantOf("sales_rep"))
	if !can(both, "customer", ActionView) || !can(both, "customer", ActionCreate) {
		t.Error("the restriction took away an action it does not name")
	}
	if limits, err := CheckPermissionWithLimits(both, "customer", ActionEdit); err == nil {
		t.Errorf("the limits of a forbidden action are %+v", limits)
	}
	if AuthorityRole(both, "customer", ActionEdit) != "" {
		t.Error("a forbidden action still lends its role's rank")
	}
	if !can(withRoles(grantOf("tenant_admin"), restricted), "customer", ActionEdit) {
		t.Error("a workspace administrator is held to the rule of a role they also hold")
	}
}

func TestARestrictionThatCannotBeReadDeniesEverything(t *testing.T) {
	useRoles(t, fakeRoleDB{"broken": {restrictions: map[string]any{"only": "mornings"}}})
	broken := customGrant("broken", "manager")
	for _, ctx := range []context.Context{withRoles(broken), withRoles(broken, grantOf("cashier"))} {
		if can(ctx, "expense", ActionApprove) || can(ctx, "sale", ActionCreate) {
			t.Error("nobody can say what the restriction forbids, and it was allowed")
		}
	}
}

func TestLimitsAreTheMostGenerousOfTheRolesThatAllowTheAction(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	limits := func(ctx context.Context, resource string, action Action) RoleLimits {
		t.Helper()
		l, err := CheckPermissionWithLimits(ctx, resource, action)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	supervisor, cashier, manager := GetRoleLimits("supervisor"), GetRoleLimits("cashier"), GetRoleLimits("manager")

	l := limits(withRoles(grantOf("supervisor"), grantOf("cashier")), "sale", ActionCreate)
	if l.MaxDiscountPercent != max(supervisor.MaxDiscountPercent, cashier.MaxDiscountPercent) || !l.CanRefund || l.MaxRefundAmount != supervisor.MaxRefundAmount {
		t.Errorf("supervisor and cashier: %+v", l)
	}
	if l := limits(withRoles(grantOf("manager"), grantOf("supervisor")), "sale", ActionVoid); l.MaxRefundAmount != manager.MaxRefundAmount || l.MaxDiscountPercent != manager.MaxDiscountPercent {
		t.Errorf("manager's unlimited refund was replaced: %+v", l)
	}

	// The accountant does not sell, so only the cashier's cap counts at the
	// till; an accountant's zero refund maximum is no "no limit" either.
	l = limits(withRoles(grantOf("accountant"), grantOf("cashier")), "sale", ActionCreate)
	if l.MaxDiscountPercent != cashier.MaxDiscountPercent || l.CanRefund || !slices.Equal(l.Roles, []string{"cashier"}) {
		t.Errorf("accountant and cashier selling: %+v", l)
	}
	// The inventory manager's stock powers do not come with the till role's
	// permission.
	l = limits(withRoles(grantOf("inventory_manager"), grantOf("cashier")), "sale", ActionCreate)
	if l.CanAdjustStock || l.CanApproveOrders {
		t.Errorf("limits of a role that does not allow the action were used: %+v", l)
	}
}

func rows(ctx context.Context, entity string) map[string]any {
	return ApplyDataScopeToFilters(ctx, entity, nil)
}

func TestRecordScopeIsJudgedPerRole(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	// A sales rep sees their own invoices; the inventory manager role covers
	// the whole company and does not open invoices at all.
	rep := withRoles(grantOf("inventory_manager"), grantOf("sales_rep"))
	mine := map[string]any{"company_id": "c1", "created_by": "u1"}
	theirs := map[string]any{"company_id": "c1", "created_by": "u2"}
	if got := rows(rep, "Invoice"); got["created_by"] != "u1" {
		t.Errorf("the wide role of another record type widened invoices: %v", got)
	}
	if !PassesDataScope(rep, "Invoice", mine) || PassesDataScope(rep, "Invoice", theirs) {
		t.Error("a colleague's invoice is in reach through a role that does not open invoices")
	}
	// An accountant does read every invoice of the company.
	if got := rows(withRoles(grantOf("accountant"), grantOf("sales_rep")), "Invoice"); got["company_id"] != "c1" || got["created_by"] != nil {
		t.Errorf("an accountant who also sells sees %v, want the company's invoices", got)
	}
	// In another company neither role does.
	if PassesDataScope(withRoles(grantOf("accountant"), grantOf("sales_rep")), "Invoice", map[string]any{"company_id": "c2", "created_by": "u2"}) {
		t.Error("an invoice of another company is in reach")
	}
}

// An own-records role keeps seeing every customer unless its administrator
// chose customers too, and only record types that name their creator count.
func TestOwnRecordsCoverTheRecordTypesChosen(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"orders":    {dataScope: DataScopeOwn},
		"customers": {dataScope: DataScopeOwn, records: []string{"customer", "product"}},
	})
	theirs := map[string]any{"company_id": "c1", "created_by": "u2"}
	for role, sees := range map[string]map[string]bool{
		"orders":    {"SalesOrder": false, "Customer": true, "Product": true},
		"customers": {"SalesOrder": false, "Customer": false, "Product": true},
	} {
		for entity, want := range sees {
			if got := PassesDataScope(withRoles(customGrant(role, "sales_rep")), entity, theirs); got != want {
				t.Errorf("the %s role sees a colleague's %s = %t, want %t", role, entity, got, want)
			}
		}
	}
}

func TestRecordScopeIsJudgedPerAction(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"reader": {dataScope: DataScopeCompany, grants: map[string]map[string]bool{"customer": {"view": true, "edit": false, "create": false, "delete": false}}},
		"writer": {dataScope: DataScopeOwn, records: []string{"customer"}},
	})
	ctx := withRoles(customGrant("reader", "viewer"), customGrant("writer", "sales_rep"))
	theirs := map[string]any{"company_id": "c1", "created_by": "u2"}
	if !PassesDataScope(ctx, "Customer", theirs) {
		t.Error("the reading role shows the company's customers")
	}
	if PassesDataScope(plugincaps.WithRecordAction(ctx, string(ActionEdit)), "Customer", theirs) {
		t.Error("a role that only reads widened what the other role may edit")
	}
	if !PassesDataScope(plugincaps.WithRecordAction(ctx, string(ActionEdit)), "Customer", map[string]any{"company_id": "c1", "created_by": "u1"}) {
		t.Error("their own customer cannot be edited")
	}
}

// A function that reads records under its own permission reads what the roles
// that opened it show.
func TestRecordScopeFollowsTheFunctionsPermission(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	ctx := withRoles(grantOf("accountant"), grantOf("sales_rep"))
	// Only the sales rep edits customers' orders: the accountant's company
	// scope does not come along into that function.
	gated := plugincaps.WithGate(ctx, plugincaps.Gate{Resource: "salesorder", Action: string(ActionEdit)})
	if got := rows(gated, "Invoice"); got["created_by"] != "u1" {
		t.Errorf("inside a sales function the rep's invoices are %v, want their own", got)
	}
	gated = plugincaps.WithGate(ctx, plugincaps.Gate{Resource: "journalentry", Action: string(ActionView)})
	if got := rows(gated, "Invoice"); got["created_by"] != nil {
		t.Errorf("inside a ledger function the invoices are %v, want the company's", got)
	}
}

func TestWhenNoRoleAnswersTheNarrowestScopeStands(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	ctx := withRoles(grantOf("inventory_manager"), grantOf("cashier"))
	if can(ctx, "salesorder", ActionView) {
		t.Fatal("the fixture needs a record type neither role opens")
	}
	if got := rows(ctx, "SalesOrder"); got["created_by"] != "u1" {
		t.Errorf("sales orders nobody opened: %v, want the narrowest scope", got)
	}
}

func TestSelfServiceRecordsOpenOnlyThroughTheRoleWithAuthority(t *testing.T) {
	useRoles(t, fakeRoleDB{})
	filed := map[string]any{"company_id": "c1", "created_by": "u2"}
	if PassesDataScope(withRoles(grantOf("supervisor"), grantOf("sales_rep")), "Expense", filed) {
		t.Error("two roles that only file claims see a colleague's")
	}
	if !PassesDataScope(withRoles(grantOf("accountant"), grantOf("sales_rep")), "Expense", filed) {
		t.Error("an accountant does not see the claims they approve")
	}
	if PassesDataScope(withRoles(grantOf("accountant"), grantOf("sales_rep")), "Notification", map[string]any{"auth_user_id": "u2"}) {
		t.Error("somebody else's notifications are in reach")
	}
}

func hiddenCost() testRole {
	return testRole{fields: map[string]map[string]bool{"product": {"cost_price": false}}}
}

func TestAHiddenFieldShowsOnlyThroughARoleThatOpensTheRecord(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"no-cost":  hiddenCost(),
		"also-no":  hiddenCost(),
		"own-only": {dataScope: DataScopeOwn, records: []string{"customer"}, grants: map[string]map[string]bool{"customer": {"view": true, "edit": true}}},
		"no-phone": {fields: map[string]map[string]bool{"customer": {"phone": false}}},
	})
	product := map[string]any{"id": "p1", "company_id": "c1", "name": "Tea", "cost_price": 3}
	shows := func(ctx context.Context, entity string, record map[string]any, field string) bool {
		_, has := StripReadRestrictedFields(ctx, entity, record)[field]
		return has
	}
	noCost := customGrant("no-cost", "cashier")
	if shows(withRoles(noCost), "Product", product, "cost_price") {
		t.Fatal("the field is not hidden for the role on its own")
	}
	if shows(withRoles(noCost, customGrant("also-no", "sales_rep")), "Product", product, "cost_price") {
		t.Error("two roles that both hide the cost show it")
	}
	if !shows(withRoles(grantOf("inventory_staff"), noCost), "Product", product, "cost_price") {
		t.Error("a role that opens products and hides nothing does not show the cost")
	}
	// The employee role does not open products, so it does not lift the rule.
	if shows(withRoles(noCost, grantOf("employee")), "Product", product, "cost_price") {
		t.Error("a role that does not open products showed the cost")
	}
	if got := HiddenFields(withRoles(noCost, grantOf("employee")))["product"]; !slices.Equal(got, []string{"cost_price"}) {
		t.Errorf("the screens are told to hide %v, want the cost", got)
	}
	if got := HiddenFields(withRoles(grantOf("inventory_staff"), noCost))["product"]; len(got) != 0 {
		t.Errorf("the screens are told to hide %v, want nothing", got)
	}

	// A role that shows phones on a person's own customers does not show them
	// on everybody's.
	ctx := withRoles(customGrant("no-phone", "supervisor"), customGrant("own-only", "sales_rep"))
	own := map[string]any{"id": "x", "company_id": "c1", "created_by": "u1", "phone": "1"}
	other := map[string]any{"id": "y", "company_id": "c1", "created_by": "u2", "phone": "2"}
	if !shows(ctx, "Customer", own, "phone") || shows(ctx, "Customer", other, "phone") {
		t.Errorf("own customer's phone shown = %t, a colleague's = %t; want only their own", shows(ctx, "Customer", own, "phone"), shows(ctx, "Customer", other, "phone"))
	}
	if got := ReadableSearchFields(ctx, "Customer", []string{"full_name", "phone"}); !slices.Equal(got, []string{"full_name"}) {
		t.Errorf("a search may use %v: the phone would tell which colleague's customer it is", got)
	}
}

func TestAFieldCannotBeWrittenThroughARoleThatOnlyReads(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"no-price": {fields: map[string]map[string]bool{"product": {"unit_price": false}}},
	})
	// The cashier role reads products and hides nothing, but does not edit
	// them: the price stays closed for the edit the other role allows.
	ctx := withRoles(customGrant("no-price", "inventory_staff"), grantOf("cashier"))
	patch := StripUnpermittedFields(ctx, "Product", map[string]any{"name": "Tea", "unit_price": 1}, ActionEdit)
	if _, has := patch["unit_price"]; has || patch["name"] != "Tea" {
		t.Errorf("the edit kept %v", patch)
	}
}

func TestBranchesAreJudgedPerRole(t *testing.T) {
	useRoles(t, fakeRoleDB{"locations": {dataScope: DataScopeLocations}})
	useRegisters(t, map[string][]string{"w1": {"r1"}, "w2": {"r2"}})
	stock := func(id string) map[string]any { return map[string]any{"company_id": "c1", "warehouse_id": id} }

	one := withRoles(inBranches(grantOf("inventory_staff"), "w1"))
	if !PassesDataScope(one, "StockLevel", stock("w1")) || PassesDataScope(one, "StockLevel", stock("w2")) {
		t.Error("a role held to one branch does not stay in it")
	}
	// The cashier role covers every branch and does not open stock.
	mixed := withRoles(inBranches(grantOf("inventory_staff"), "w1"), grantOf("cashier"))
	if PassesDataScope(mixed, "StockTransfer", map[string]any{"company_id": "c1", "from_warehouse_id": "w2", "to_warehouse_id": "w3", "created_by": "u2"}) {
		t.Error("a role without branches widened a record type it does not open")
	}
	two := withRoles(inBranches(grantOf("inventory_manager"), "w1"), inBranches(grantOf("inventory_staff"), "w2"))
	if !PassesDataScope(two, "StockLevel", stock("w1")) || !PassesDataScope(two, "StockLevel", stock("w2")) || PassesDataScope(two, "StockLevel", stock("w3")) {
		t.Error("two branch roles do not reach the branches of both and no more")
	}
	filter := rows(two, "StockLevel")
	if _, ok := filter[entitypolicy.RowAlternativesKey].(entitypolicy.RowAlternatives); !ok {
		t.Errorf("the list of two branch roles is filtered by %v", filter)
	}

	// The till's records follow the register's branch.
	till := withRoles(inBranches(grantOf("supervisor"), "w1"))
	if !PassesDataScope(till, "Sale", map[string]any{"company_id": "c1", "register_id": "r1"}) ||
		PassesDataScope(till, "Sale", map[string]any{"company_id": "c1", "register_id": "r2", "created_by": "u2"}) {
		t.Error("sales are not held to the registers of the branch")
	}

	// "Chosen branches" with none chosen is no branch, not every one.
	none := withRoles(customGrant("locations", "inventory_staff"))
	if PassesDataScope(none, "StockLevel", stock("w1")) {
		t.Error("a role for chosen branches with none chosen shows stock")
	}
	if ids, limited := BranchLimit(none, "stocklevel", ActionView); !limited || len(ids) != 0 {
		t.Errorf("its limit is %v, %t", ids, limited)
	}
	if _, limited := BranchLimit(withRoles(inBranches(grantOf("tenant_admin"), "w1")), "stocklevel", ActionView); limited {
		t.Error("a workspace administrator is held to a branch")
	}
	if got := DataScopeType(one, "stocklevel"); got != DataScopeLocations {
		t.Errorf("the scope of a branch role is %q", got)
	}
}

func TestEffectivePermissionsAddUpWithoutLeaking(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"narrow": {grants: map[string]map[string]bool{"customer": {"view": false, "edit": false, "create": true}}},
		"closed": {restrictions: map[string]any{"deny": map[string]any{"customer": []string{"edit"}}}},
	})
	for name, ctx := range map[string]context.Context{
		"cashier and accountant": withRoles(grantOf("accountant"), grantOf("cashier")),
		"admin and narrow":       withRoles(customGrant("narrow", "company_admin"), customGrant("narrow", "cashier")),
		"restricted and cashier": withRoles(customGrant("closed", "supervisor"), grantOf("cashier")),
		"restricted and rep":     withRoles(customGrant("closed", "supervisor"), grantOf("sales_rep")),
		"rep and restricted all": withRoles(grantOf("company_admin"), customGrant("closed", "supervisor")),
		"admin and restricted":   withRoles(grantOf("tenant_admin"), customGrant("closed", "supervisor")),
		"company admin and rep":  withRoles(grantOf("company_admin"), grantOf("sales_rep")),
	} {
		perms := EffectivePermissions(ctx, tenant.FromContext(ctx))
		for _, resource := range []string{"customer", "sale", "journalentry", "stockadjustment", "accesscontrol", "expense"} {
			row, named := perms[resource]
			if !named {
				row = perms["*"]
			}
			for _, action := range []Action{ActionView, ActionCreate, ActionEdit, ActionDelete, ActionApprove, ActionVoid} {
				if shown, allowed := rowAllows(row, string(action)), can(ctx, resource, action); shown != allowed {
					t.Errorf("%s: the screens are told %s:%s = %t, the server answers %t", name, resource, action, shown, allowed)
				}
			}
		}
	}
}

func TestAuthorityIsNotBorrowedFromAnotherRole(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"people-desk": {grants: map[string]map[string]bool{"accesscontrol": {"view": true, "manage": true}}},
	})
	// A supervisor does not manage access; the cashier-based role that does
	// cannot rank as the supervisor.
	ctx := withRoles(grantOf("supervisor"), customGrant("people-desk", "cashier"))
	if !can(ctx, "accesscontrol", ActionManage) {
		t.Fatal("the second role manages access")
	}
	if got := AuthorityRole(ctx, "accesscontrol", ActionManage); got != "cashier" {
		t.Errorf("managing access ranks as %q, want the role that allows it", got)
	}
	if got := AuthorityRole(withRoles(grantOf("supervisor"), grantOf("cashier")), "accesscontrol", ActionManage); got != "" {
		t.Errorf("no role manages access, and %q answered for it", got)
	}
}

// A copy of a hidden field is hidden from reading, whatever its own rule says,
// and a write still carries it.
func TestACopyOfAHiddenFieldIsHidden(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"blind": {fields: map[string]map[string]bool{"customer": {"email": false}, "ticketcomments": {"email_to": true, "body": true}}, grants: map[string]map[string]bool{"ticketcomments": {"view": true, "create": true}}},
		"other": {fields: map[string]map[string]bool{"customer": {"phone": false}, "vendor": {"email": true}}, grants: map[string]map[string]bool{"ticketcomments": {"view": true}}},
	})
	comment := map[string]any{"body": "hello", "email_to": "mona@example.com"}
	order := map[string]any{"id": "po1", "raw_payload": map[string]any{"last_email": map[string]any{"to": "a@b.c"}, "note": "x"}}
	blind, other := withRoles(customGrant("blind", "employee")), withRoles(customGrant("other", "employee"))
	if got := StripReadRestrictedFields(blind, "TicketComment", comment); got["email_to"] != nil || got["body"] != "hello" {
		t.Fatalf("a blind role reads %v", got)
	}
	if got := StripUnpermittedFields(blind, "TicketComment", comment, ActionCreate); got["email_to"] == nil {
		t.Fatalf("the reply lost where it goes: %v", got)
	}
	if got := HiddenFields(blind); !slices.Equal(got["ticketcomments"], []string{"email_to"}) || got["purchaseorder"] != nil {
		t.Fatalf("hidden for the screens: %v", got)
	}
	if got := ReadOnlyFields(blind)["ticketcomments"]; got != nil {
		t.Fatalf("read only for the screens: %v", got)
	}
	if got := StripReadRestrictedFields(other, "ticket_comment", comment); got["email_to"] == nil {
		t.Fatalf("another role lost the address: %v", got)
	}
	if got := StripReadRestrictedFields(other, "PurchaseOrder", order)["raw_payload"].(map[string]any); got["last_email"] == nil {
		t.Fatalf("another role lost the order's address: %v", got)
	}
}
