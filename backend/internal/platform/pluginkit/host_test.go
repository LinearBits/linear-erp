package pluginkit

import (
	"context"
	"strings"
	"testing"
)

func mf(id string, deps []string, provides, requires []Capability) Manifest {
	return Manifest{ID: id, Version: "1.0.0", Title: id, DependsOn: deps, Provides: provides, Requires: requires}
}

func TestManifestValidate(t *testing.T) {
	cases := []struct {
		name    string
		m       Manifest
		wantErr bool
	}{
		{"ok", Manifest{ID: "pos", Version: "1.0.0", Title: "POS"}, false},
		{"missing id", Manifest{Version: "1.0.0", Title: "x"}, true},
		{"bad id", Manifest{ID: "POS-1", Version: "1.0.0", Title: "x"}, true},
		{"missing version", Manifest{ID: "pos", Title: "x"}, true},
		{"missing title", Manifest{ID: "pos", Version: "1.0.0"}, true},
		{"blank title", Manifest{ID: "pos", Version: "1.0.0", Title: "  "}, true},
		{"title whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: " POS"}, true},
		{"description whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Description: " details "}, true},
		{"catalog status whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", CatalogStatus: " beta"}, true},
		{"bad catalog status", Manifest{ID: "pos", Version: "1.0.0", Title: "x", CatalogStatus: "unknown"}, true},
		{"self dep", Manifest{ID: "pos", Version: "1.0.0", Title: "x", DependsOn: []string{"pos"}}, true},
		{"empty dep", Manifest{ID: "pos", Version: "1.0.0", Title: "x", DependsOn: []string{""}}, true},
		{"bad dep id", Manifest{ID: "pos", Version: "1.0.0", Title: "x", DependsOn: []string{"Sales"}}, true},
		{"dep whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", DependsOn: []string{" sales"}}, true},
		{"empty conflict", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Conflicts: []string{""}}, true},
		{"conflict whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Conflicts: []string{" sales"}}, true},
		{"empty require", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Requires: []Capability{""}}, true},
		{"require whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Requires: []Capability{" inventory.stock"}}, true},
		{"empty provide", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Provides: []Capability{""}}, true},
		{"provide whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Provides: []Capability{" inventory.stock"}}, true},
		{"perm no actions", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Permissions: []Permission{{Resource: "pos"}}}, true},
		{"perm resource whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Permissions: []Permission{{Resource: " pos", Actions: []string{"view"}}}}, true},
		{"perm empty action", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Permissions: []Permission{{Resource: "pos", Actions: []string{""}}}}, true},
		{"perm action whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Permissions: []Permission{{Resource: "pos", Actions: []string{" view"}}}}, true},
		{"perm duplicate action", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Permissions: []Permission{{Resource: "pos", Actions: []string{"view", "view"}}}}, true},
		{"entity no table", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Entities: []Entity{{Name: "Register"}}}, true},
		{"entity name whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Entities: []Entity{{Name: " Register", Table: "registers"}}}, true},
		{"entity table whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Entities: []Entity{{Name: "Register", Table: " registers"}}}, true},
		{"entity restricted empty field", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Entities: []Entity{{Name: "Register", Table: "registers", RestrictedFields: []string{""}}}}, true},
		{"entity filter whitespace field", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Entities: []Entity{{Name: "Register", Table: "registers", AllowedFilterFields: []string{" status"}}}}, true},
		{"entity sort duplicate field", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Entities: []Entity{{Name: "Register", Table: "registers", AllowedSortFields: []string{"created_at", "created_at"}}}}, true},
		{"event publish empty", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Events: Events{Publishes: []string{""}}}, true},
		{"event publish whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Events: Events{Publishes: []string{" sale.created"}}}, true},
		{"event publish duplicate", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Events: Events{Publishes: []string{"sale.created", "sale.created"}}}, true},
		{"event publish wildcard", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Events: Events{Publishes: []string{"*"}}}, true},
		{"event subscribe wildcard ok", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Events: Events{Subscribes: []string{"*"}}}, false},
		{"empty function", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Functions: []string{""}}, true},
		{"function whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Functions: []string{" sharedFn"}}, true},
		{"duplicate function", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Functions: []string{"sharedFn", "sharedFn"}}, true},
		{"empty route", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Routes: []string{""}}, true},
		{"relative route", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Routes: []string{"pos/registers"}}, true},
		{"route whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Routes: []string{" /pos"}}, true},
		{"duplicate route shape", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Routes: []string{"/pos/{id}"}, PublicRoutes: []string{"/pos/{posID}"}}, true},
		{"command whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: " sync"}}}, true},
		{"command duplicate", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: "sync"}, {Name: "sync"}}}, true},
		{"command permission whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: "sync", RequiredPermission: " Order:view"}}}, true},
		{"command permission missing separator", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: "sync", RequiredPermission: "OrderView"}}}, true},
		{"command permission empty action", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: "sync", RequiredPermission: "Order:"}}}, true},
		{"command permission action whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: "sync", RequiredPermission: "Order: view"}}}, true},
		{"command permission ok", Manifest{ID: "pos", Version: "1.0.0", Title: "x", Commands: []CommandSpec{{Name: "sync", RequiredPermission: "Order:view"}}}, false},
		{"config key whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: " POS_URL", Type: "url"}}}, true},
		{"config duplicate key", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: "POS_URL", Type: "url"}, {Key: "POS_URL", Type: "url"}}}, true},
		{"config default whitespace", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: "POS_TIMEOUT", Type: "int", Default: " 30"}}}, true},
		{"config int default invalid", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: "POS_TIMEOUT", Type: "int", Default: "soon"}}}, true},
		{"config bool default invalid", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: "POS_ENABLED", Type: "bool", Default: "sometimes"}}}, true},
		{"config url default invalid", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: "POS_URL", Type: "url", Default: "/relative"}}}, true},
		{"config typed defaults ok", Manifest{ID: "pos", Version: "1.0.0", Title: "x", ConfigSchema: []ConfigSchemaField{{Key: "POS_TIMEOUT", Type: "int", Default: "30"}, {Key: "POS_ENABLED", Type: "bool", Default: "true"}, {Key: "POS_URL", Type: "url", Default: "https://pos.example.com"}}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.m.Validate(); (err != nil) != c.wantErr {
				t.Fatalf("Validate() err=%v wantErr=%v", err, c.wantErr)
			}
		})
	}
}

func TestHostTopoOrder(t *testing.T) {
	h, err := NewHost([]Manifest{
		mf("pos", []string{"sales", "inventory"}, nil, nil),
		mf("sales", []string{"catalog"}, nil, nil),
		mf("inventory", []string{"catalog"}, nil, nil),
		mf("catalog", nil, nil, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	order := h.Order()
	pos := indexOf(order, "pos")
	for _, dep := range []string{"sales", "inventory", "catalog"} {
		if indexOf(order, dep) > pos {
			t.Fatalf("dependency %q must come before pos; order=%v", dep, order)
		}
	}
}

func TestHostMissingDependency(t *testing.T) {
	if _, err := NewHost([]Manifest{mf("pos", []string{"ghost"}, nil, nil)}); err == nil {
		t.Fatal("expected error for missing dependency")
	}
}

func TestHostDependsOnVersion(t *testing.T) {
	dep := Manifest{ID: "sales", Version: "1.2.0", Title: "Sales"}
	mkDependent := func(min string) Manifest {
		return Manifest{
			ID: "pos", Version: "1.0.0", Title: "POS",
			DependsOn:        []string{"sales"},
			DependsOnVersion: map[string]string{"sales": min},
		}
	}
	cases := []struct {
		name    string
		min     string
		wantErr bool
	}{
		{"exact match", "1.2.0", false},
		{"lower min satisfied", "1.1.9", false},
		{"major lower satisfied", "0.9.0", false},
		{"patch too high", "1.2.1", true},
		{"minor too high", "1.3.0", true},
		{"major too high", "2.0.0", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewHost([]Manifest{dep, mkDependent(c.min)})
			if (err != nil) != c.wantErr {
				t.Fatalf("NewHost() err=%v wantErr=%v", err, c.wantErr)
			}
		})
	}
}

func TestManifestValidate_DependsOnVersionErrorsAreDeterministic(t *testing.T) {
	err := (Manifest{
		ID:               "pos",
		Version:          "1.0.0",
		Title:            "POS",
		DependsOn:        []string{"sales"},
		DependsOnVersion: map[string]string{"z_missing": "", "a_missing": ""},
	}).Validate()
	if err == nil {
		t.Fatal("expected DependsOnVersion validation error")
	}
	if !strings.Contains(err.Error(), `DependsOnVersion references "a_missing"`) {
		t.Fatalf("unexpected first DependsOnVersion error: %v", err)
	}
}

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.0.0", "1.0.0", 0},
		{"1.2.0", "1.1.9", 1},
		{"1.2.0", "1.3.0", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.0-beta", "1.0.0", -1}, // pre-release ranks below release
		{"1.0.0", "1.0.0-beta", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},     // alphanumeric identifiers compare in ASCII order
		{"1.0.0-rc.2", "1.0.0-rc.10", -1},     // numeric identifiers compare numerically (semver §11)
		{"1.0.0-rc.10", "1.0.0-rc.beta", -1},  // numeric ranks below alphanumeric
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},  // shorter identifier list ranks lower
		{"1.0.0-alpha.1", "1.0.0-alpha.1", 0}, // equal pre-releases
		{"1.0.0+build", "1.0.0", 0},           // build metadata ignored
	}
	for _, c := range cases {
		if got := compareSemver(c.a, c.b); got != c.want {
			t.Fatalf("compareSemver(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestHostCycleDetected_ReadableError(t *testing.T) {
	_, err := NewHost([]Manifest{
		mf("a", []string{"b"}, nil, nil),
		mf("b", []string{"a"}, nil, nil),
	})
	if err == nil {
		t.Fatal("expected cycle error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected readable cycle message, got: %v", err)
	}
	if !strings.Contains(err.Error(), "a -> b -> a") {
		t.Fatalf("expected cycle path in error, got: %v", err)
	}
}

func TestHostMountAtRootAndTenantRoutesCoexist(t *testing.T) {
	h, err := NewHost([]Manifest{
		{
			ID: "auth", Version: "1.0.0", Title: "Auth", Core: true,
			MountAtRoot: true, Routes: []string{"/auth/login"},
		},
		{
			ID: "crm", Version: "1.0.0", Title: "CRM",
			Routes: []string{"/crm/leads"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if owner, ok := h.RouteOwner("/auth/login"); !ok || owner != "auth" {
		t.Fatalf("MountAtRoot route owner = %q ok=%v", owner, ok)
	}
	if owner, ok := h.RouteOwner("/crm/leads"); !ok || owner != "crm" {
		t.Fatalf("tenant route owner = %q ok=%v", owner, ok)
	}
}

func TestHostRejectsRouteCollisionAcrossPublicAndPrivateRoutes(t *testing.T) {
	_, err := NewHost([]Manifest{
		{ID: "private_plugin", Version: "1.0.0", Title: "Private Plugin", Routes: []string{"/conflict/{id}"}},
		{ID: "public_plugin", Version: "1.0.0", Title: "Public Plugin", PublicRoutes: []string{"/conflict/{otherID}"}},
	})
	if err == nil {
		t.Fatal("expected public/private route collision")
	}
	if !strings.Contains(err.Error(), "route") {
		t.Fatalf("expected route collision error, got %v", err)
	}
}

func TestHostCycleDetected(t *testing.T) {
	_, err := NewHost([]Manifest{
		mf("a", []string{"b"}, nil, nil),
		mf("b", []string{"a"}, nil, nil),
	})
	if err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestHostCapabilityEdgeSkipsMixedDependencyCycle(t *testing.T) {
	h, err := NewHost([]Manifest{
		mf("auth", nil, []Capability{"auth.authorization"}, []Capability{"system.lookup"}),
		mf("system", []string{"sales"}, []Capability{"system.lookup"}, nil),
		mf("sales", nil, nil, []Capability{"auth.authorization"}),
	})
	if err != nil {
		t.Fatalf("mixed DependsOn/Requires cycle should retain the hard dependency and skip soft ordering edges: %v", err)
	}
	if indexOf(h.Order(), "sales") > indexOf(h.Order(), "system") {
		t.Fatalf("hard dependency must be preserved; order=%v", h.Order())
	}
}

func TestHostCapabilitySatisfaction(t *testing.T) {
	_, err := NewHost([]Manifest{
		mf("pos", nil, nil, []Capability{"inventory.stock"}),
		mf("inventory", nil, []Capability{"inventory.stock"}, nil),
	})
	if err != nil {
		t.Fatalf("expected satisfied capability, got %v", err)
	}

	if _, err := NewHost([]Manifest{mf("pos", nil, nil, []Capability{"inventory.stock"})}); err == nil {
		t.Fatal("expected unsatisfied capability error")
	}
}

func TestHostDuplicateCapabilityProvider(t *testing.T) {
	_, err := NewHost([]Manifest{
		mf("a", nil, []Capability{"x.y"}, nil),
		mf("b", nil, []Capability{"x.y"}, nil),
	})
	if err == nil {
		t.Fatal("expected duplicate capability provider error")
	}
}

type fakeReader map[string]map[string]bool

func (f fakeReader) EnabledPlugins(_ context.Context, tenantID string) (map[string]bool, error) {
	return f[tenantID], nil
}

func (f fakeReader) CompanyEnabledPlugins(_ context.Context, _, _ string) (map[string]bool, error) {
	return nil, nil
}

func TestHostIsEnabled(t *testing.T) {
	h, err := NewHost([]Manifest{
		{ID: "auth", Version: "1.0.0", Title: "Auth", Core: true},
		{ID: "pos", Version: "1.0.0", Title: "POS", EnabledByDefault: true},
		{ID: "beta", Version: "1.0.0", Title: "Beta", EnabledByDefault: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	reader := fakeReader{
		"t1": {"pos": false, "beta": true},
	}

	check := func(tenant, id string, want bool) {
		t.Helper()
		got, err := h.IsEnabled(ctx, reader, tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("IsEnabled(%s,%s)=%v want %v", tenant, id, got, want)
		}
	}

	check("t1", "auth", true)  // core => always on, even if reader silent
	check("t1", "pos", false)  // explicit tenant override off
	check("t1", "beta", true)  // explicit tenant override on
	check("t2", "pos", true)   // no row => EnabledByDefault true
	check("t2", "beta", false) // no row => EnabledByDefault false
	check("", "pos", false)    // empty tenant => fail-closed (disabled)
}

func TestHostIsEnabled_PromotedCatalogOptIn(t *testing.T) {
	h, err := NewHost([]Manifest{
		{ID: "bookings", Version: "1.0.0", Title: "Bookings", CatalogStatus: "promoted", EnabledByDefault: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.IsEnabled(context.Background(), fakeReader{}, "t-fresh", "bookings")
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Fatal("promoted plugin must be opt-in for fresh tenants despite EnabledByDefault:true")
	}
}

func TestHostValidateEnabledSet(t *testing.T) {
	// pos requires inventory.stock, provided by inventory. core is always on but
	// has no requirements of its own here.
	h, err := NewHost([]Manifest{
		{ID: "core", Version: "1.0.0", Title: "Core", Core: true},
		mf("pos", nil, nil, []Capability{"inventory.stock"}),
		mf("inventory", nil, []Capability{"inventory.stock"}, nil),
		mf("standalone", nil, nil, nil),
	})
	if err != nil {
		t.Fatal(err)
	}

	// All enabled => consistent.
	if err := h.ValidateEnabledSet(func(string) bool { return true }); err != nil {
		t.Fatalf("all-enabled set should be valid, got %v", err)
	}

	// pos enabled but its provider inventory disabled => rejected.
	enabled := map[string]bool{"pos": true, "inventory": false, "standalone": true}
	if err := h.ValidateEnabledSet(func(id string) bool { return enabled[id] }); err == nil {
		t.Fatal("expected error: pos enabled without its provider inventory")
	}

	// Disabling pos as well removes the dependent => consistent again.
	enabled = map[string]bool{"pos": false, "inventory": false, "standalone": true}
	if err := h.ValidateEnabledSet(func(id string) bool { return enabled[id] }); err != nil {
		t.Fatalf("disabling the dependent should be valid, got %v", err)
	}
}

func TestHostValidateEnabledSetCoreAlwaysOn(t *testing.T) {
	// core is always-on AND requires inventory.stock; disabling its provider must
	// be rejected even though isEnabled reports core as off.
	h, err := NewHost([]Manifest{
		{ID: "core", Version: "1.0.0", Title: "Core", Core: true, Requires: []Capability{"inventory.stock"}},
		mf("inventory", nil, []Capability{"inventory.stock"}, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	enabled := map[string]bool{"core": false, "inventory": false}
	if err := h.ValidateEnabledSet(func(id string) bool { return enabled[id] }); err == nil {
		t.Fatal("expected error: always-on core still requires inventory.stock")
	}
}

func TestHostDuplicateEntityNameFatal(t *testing.T) {
	_, err := NewHost([]Manifest{
		{ID: "a", Version: "1.0.0", Title: "A", Entities: []Entity{{Name: "Product", Table: "products"}}},
		{ID: "b", Version: "1.0.0", Title: "B", Entities: []Entity{{Name: "Product", Table: "products"}}},
	})
	if err == nil {
		t.Fatal("expected duplicate entity name to fail host construction")
	}
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}
