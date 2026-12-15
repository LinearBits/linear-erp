package entityplugin_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestBuildPromotedManifestHonorsSpecManifestFields(t *testing.T) {
	capProvide := pluginkit.Capability("cap.provide")
	capRequire := pluginkit.Capability("cap.require")

	m := entityplugin.BuildPromotedManifest(entityplugin.Spec{
		ID:               "demo",
		Title:            "Demo",
		Description:      "Demo plugin",
		CatalogStatus:    "production",
		Core:             true,
		EnabledByDefault: true,
		Routes:           []string{"/demo"},
		Provides:         []pluginkit.Capability{capProvide},
		Requires:         []pluginkit.Capability{capRequire},
		Entities: []entityplugin.EntitySpec{
			{
				Name:                "DemoEntity",
				Table:               "demo_entities",
				PolicyFlags:         pluginkit.FlagStandardIsolation,
				AllowedFilterFields: []string{"status"},
			},
			{
				Name:        "DemoChild",
				Table:       "demo_children",
				PolicyFlags: pluginkit.FlagStandardIsolation,
			},
		},
		Functions: []string{"runDemo"},
	})

	if !m.Core {
		t.Fatal("expected Core=true")
	}
	if m.CatalogStatus != "production" {
		t.Fatalf("CatalogStatus = %q, want production", m.CatalogStatus)
	}
	if !m.EnabledByDefault {
		t.Fatal("expected EnabledByDefault=true")
	}
	if len(m.Routes) != 1 || m.Routes[0] != "/demo" {
		t.Fatalf("Routes = %#v, want [/demo]", m.Routes)
	}
	if len(m.Provides) != 1 || m.Provides[0] != capProvide {
		t.Fatalf("Provides = %#v, want [%v]", m.Provides, capProvide)
	}
	if len(m.Requires) != 1 || m.Requires[0] != capRequire {
		t.Fatalf("Requires = %#v, want [%v]", m.Requires, capRequire)
	}
	if len(m.Functions) != 1 || m.Functions[0] != "runDemo" {
		t.Fatalf("Functions = %#v, want [runDemo]", m.Functions)
	}
	if len(m.Entities) != 2 {
		t.Fatalf("Entities len = %d, want 2", len(m.Entities))
	}
	if m.Entities[1].Name != "DemoChild" {
		t.Fatalf("second entity = %q, want DemoChild", m.Entities[1].Name)
	}

	wantPerms := map[string]bool{
		"demo_entity": false,
		"demo_child":  false,
	}
	for _, p := range m.Permissions {
		if _, ok := wantPerms[p.Resource]; ok {
			wantPerms[p.Resource] = true
		}
	}
	for resource, found := range wantPerms {
		if !found {
			t.Fatalf("missing permission resource %q", resource)
		}
	}
}
