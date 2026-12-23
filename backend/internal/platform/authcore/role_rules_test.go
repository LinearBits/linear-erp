package authcore

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRoleRulesAreStoredAndReadBackAlike(t *testing.T) {
	rules, err := NormalizeRoleRules(RoleRules{
		Scope: " Own ", OwnRecords: []string{"Customer", "goods_receipt", "customer"},
		Fields: []RoleFieldRule{
			{Resource: "products", Field: "cost_price", ReadOnly: true},
			{Resource: "customer", Field: "Credit_Limit"},
			{Resource: "customer", Field: "phone", ReadOnly: true},
			{Resource: "customer", Field: "phone"},
		},
		Never: []RoleActionRule{{Resource: "*", Action: "delete"}, {Resource: "invoices", Action: "update"}, {Resource: "invoice", Action: "edit"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := RoleRules{
		Scope: "own", OwnRecords: []string{"customer", "goodsreceipt"},
		Fields: []RoleFieldRule{
			{Resource: "customer", Field: "credit_limit"}, {Resource: "customer", Field: "phone"},
			{Resource: "product", Field: "cost_price", ReadOnly: true},
		},
		Never: []RoleActionRule{{Resource: "*", Action: "delete"}, {Resource: "invoice", Action: "edit"}},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Fatalf("rules = %+v\nwant    %+v", rules, want)
	}
	columns, err := rules.Columns()
	if err != nil {
		t.Fatal(err)
	}
	if _, isText := columns["data_scope"].(string); !isText {
		t.Errorf("data_scope is a text column, got %T", columns["data_scope"])
	}
	// As the repository reads them: text, and decoded JSON.
	for _, column := range []string{"field_permissions", "restrictions"} {
		raw, _ := json.Marshal(columns[column])
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		columns[column] = decoded
	}
	back, err := RoleRulesOf(columns)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, want) {
		t.Fatalf("read back %+v\nwant      %+v", back, want)
	}
}

func TestARoleWithoutRulesStoresNone(t *testing.T) {
	rules, err := NormalizeRoleRules(RoleRules{})
	if err != nil {
		t.Fatal(err)
	}
	columns, err := rules.Columns()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"data_scope": nil, "field_permissions": map[string]any{}, "restrictions": map[string]any{}}
	if !reflect.DeepEqual(columns, want) {
		t.Fatalf("columns = %#v", columns)
	}
	for _, row := range []map[string]any{columns, {}, {"data_scope": "", "field_permissions": nil}} {
		back, err := RoleRulesOf(row)
		if err != nil || back.Scope != DataScopeCompany || len(back.Fields)+len(back.Never)+len(back.OwnRecords) != 0 {
			t.Errorf("%v reads as %+v, err %v", row, back, err)
		}
	}
	if back, err := RoleRulesOf(map[string]any{"data_scope": "own"}); err != nil || back.Scope != DataScopeOwn {
		t.Errorf("a bare scope reads as %+v, err %v", back, err)
	}
}

func TestRoleRulesThatCannotWorkAreRefused(t *testing.T) {
	for name, rules := range map[string]RoleRules{
		"every company":              {Scope: "all"},
		"an unknown scope":           {Scope: "team"},
		"records without own":        {Scope: "company", OwnRecords: []string{"customer"}},
		"own records nobody signs":   {Scope: "own", OwnRecords: []string{"account"}},
		"an unknown record type":     {Fields: []RoleFieldRule{{Resource: "nonsense", Field: "cost"}}},
		"no record type":             {Fields: []RoleFieldRule{{Field: "cost"}}},
		"the company of a record":    {Fields: []RoleFieldRule{{Resource: "product", Field: "company_id"}}},
		"the id of a record":         {Fields: []RoleFieldRule{{Resource: "product", Field: "ID"}}},
		"a field that is not one":    {Fields: []RoleFieldRule{{Resource: "product", Field: "a b; drop"}}},
		"an action nobody has":       {Never: []RoleActionRule{{Resource: "product", Action: "explode"}}},
		"every action":               {Never: []RoleActionRule{{Resource: "*", Action: "*"}}},
		"an action on nothing known": {Never: []RoleActionRule{{Resource: "nonsense", Action: "delete"}}},
	} {
		if _, err := NormalizeRoleRules(rules); err == nil || !strings.Contains(err.Error(), "validation_error") {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

func TestAReadOnlyFieldIsShownAndNotWritten(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"r1": {
			grants: map[string]map[string]bool{"product": {"view": true, "edit": true, "create": true}},
			fields: map[string]map[string]bool{"product:edit": {"cost_price": false}, "product": {"min_price": false}},
		},
		"r2": {grants: map[string]map[string]bool{"product": {"view": true, "edit": true}}},
		"r3": {grants: map[string]map[string]bool{"product": {"view": true}}},
	})
	record := map[string]any{"id": "p1", "name": "Mug", "cost_price": 3, "min_price": 4}
	reader := withRoles(customGrant("r1", "employee"))
	if got := StripReadRestrictedFields(reader, "Product", record); got["cost_price"] != 3 || got["min_price"] != nil {
		t.Errorf("reading: %v", got)
	}
	for _, action := range []Action{ActionCreate, ActionEdit} {
		if got := StripUnpermittedFields(reader, "Product", record, action); got["cost_price"] != nil || got["min_price"] != nil || got["name"] != "Mug" {
			t.Errorf("%s: %v", action, got)
		}
	}
	if hidden, locked := HiddenFields(reader), ReadOnlyFields(reader); !reflect.DeepEqual(hidden, map[string][]string{"product": {"min_price"}}) ||
		!reflect.DeepEqual(locked, map[string][]string{"product": {"cost_price"}}) {
		t.Errorf("hidden = %v, read only = %v", hidden, locked)
	}

	// Another role that edits products lets the field be changed; one that
	// only reads them does not.
	if got := StripUnpermittedFields(withRoles(customGrant("r1", "employee"), customGrant("r2", "employee")), "Product", record, ActionEdit); got["cost_price"] != 3 {
		t.Errorf("with a role that edits it: %v", got)
	}
	if got := StripUnpermittedFields(withRoles(customGrant("r1", "employee"), customGrant("r3", "employee")), "Product", record, ActionEdit); got["cost_price"] != nil {
		t.Errorf("a role that only reads products let the cost be changed: %v", got)
	}
}

func TestNobodyGivesARoleThatReachesFurtherThanTheirs(t *testing.T) {
	useRoles(t, fakeRoleDB{
		"own": {
			dataScope: "own", records: []string{"customer"},
			grants: map[string]map[string]bool{"customer": {"view": true}, "purchaseorder": {"view": true}, "salesorder": {"view": true}},
		},
		"nocost": {
			grants: map[string]map[string]bool{"product": {"view": true, "edit": true}},
			fields: map[string]map[string]bool{"product": {"cost_price": false}, "product:edit": {"price": false}},
		},
		"wide": {grants: map[string]map[string]bool{"customer": {"view": true}}},
	})
	view := func(resource string) func(string, Action) bool {
		return func(r string, action Action) bool { return r == resource && action == ActionView }
	}
	noCost := []RoleFieldRule{{Resource: "product", Field: "cost_price"}, {Resource: "product", Field: "price", ReadOnly: true}}
	for name, tc := range map[string]struct {
		grants  []string
		rules   RoleRules
		gives   func(string, Action) bool
		refused string
	}{
		"everybody's customers":            {[]string{"own"}, RoleRules{Scope: "company"}, view("customer"), "own customer records"},
		"own records, customers left out":  {[]string{"own"}, RoleRules{Scope: "own"}, view("customer"), "own customer records"},
		"own records, customers too":       {[]string{"own"}, RoleRules{Scope: "own", OwnRecords: []string{"customer"}}, view("customer"), ""},
		"everybody's orders":               {[]string{"own"}, RoleRules{Scope: "company"}, view("salesorder"), "own salesorder records"},
		"what they see all of":             {[]string{"own"}, RoleRules{Scope: "company"}, view("purchaseorder"), ""},
		"another role sees every customer": {[]string{"own", "wide"}, RoleRules{Scope: "company"}, view("customer"), ""},
		"but not every order":              {[]string{"own", "wide"}, RoleRules{Scope: "company"}, view("salesorder"), "own salesorder records"},
		"a role that shows the cost":       {[]string{"nocost"}, RoleRules{Fields: noCost[1:]}, view("product"), "hides cost_price"},
		"a role that only locks the cost":  {[]string{"nocost"}, RoleRules{Fields: []RoleFieldRule{{Resource: "product", Field: "cost_price", ReadOnly: true}, noCost[1]}}, view("product"), "hides cost_price"},
		"a role that sets the price":       {[]string{"nocost"}, RoleRules{Fields: noCost[:1]}, view("product"), "may not change price"},
		"a role as narrow as theirs":       {[]string{"nocost"}, RoleRules{Fields: noCost}, view("product"), ""},
	} {
		held := make([]tenant.RoleGrant, 0, len(tc.grants))
		for _, id := range tc.grants {
			held = append(held, customGrant(id, "employee"))
		}
		err := RefuseWiderRules(withRoles(held[0], held[1:]...), tc.rules, tc.gives)
		if tc.refused == "" && err != nil || tc.refused != "" && (!apperr.IsForbidden(err) || !strings.Contains(err.Error(), tc.refused)) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.refused)
		}
	}
	if err := RefuseWiderRules(withRoles(grantOf("tenant_admin")), RoleRules{Scope: "company"}, view("customer")); err != nil {
		t.Errorf("the owner: %v", err)
	}
	if !slices.Contains(OwnScopeRecords(), "customer") {
		t.Error("customers are not among the record types an own-records role can name")
	}
}
