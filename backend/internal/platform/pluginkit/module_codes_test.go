package pluginkit

import "testing"

func TestModuleCodeFor(t *testing.T) {
	tests := map[string]string{
		"finance":                 "accounting",
		"dashboard":               "core_dashboard",
		"platform_admin_entities": "platform_admin",
		"knowledge":               "knowledge_management",
		"singletons":              "core",
		"platformadmin":           "platform_admin",
		"sales":                   "sales",
		"accounting":              "accounting",
		"core_dashboard":          "core_dashboard",
		"platform_admin":          "platform_admin",
		"":                        "",
	}
	for in, want := range tests {
		if got := ModuleCodeFor(in); got != want {
			t.Errorf("ModuleCodeFor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPluginIDForModuleCode(t *testing.T) {
	tests := map[string]string{
		"accounting":              "finance",
		"core_dashboard":          "dashboard",
		"platform_admin":          "platform_admin_entities",
		"knowledge_management":    "knowledge", // the knowledge plugin owns it
		"core":                    "core",
		"sales":                   "sales",
		"finance":                 "finance",
		"platform_admin_entities": "platform_admin_entities",
		"":                        "",
	}
	for in, want := range tests {
		if got := PluginIDForModuleCode(in); got != want {
			t.Errorf("PluginIDForModuleCode(%q) = %q, want %q", in, got, want)
		}
	}
}
