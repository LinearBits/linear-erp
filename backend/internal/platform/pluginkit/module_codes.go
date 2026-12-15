package pluginkit

import "strings"

// pluginToModuleCode maps backend plugin IDs to canonical modules.code values
// seeded in modules.json when the UI catalogue uses a different code.
var pluginToModuleCode = map[string]string{
	"finance":                 "accounting",
	"dashboard":               "core_dashboard",
	"platform_admin_entities": "platform_admin",
	// The knowledge plugin owns the catalogue's knowledge_management module:
	// both ways, so a tenant_modules row for it switches the plugin.
	"knowledge": "knowledge_management",
}

// pluginIDToModuleCodeAlias is the frontend catalogue aliases that share a
// modules.code with a different plugin registry id. ModuleCodeFor consults
// these; PluginIDForModuleCode does not invert them (that would collide with
// the canonical registry id, e.g. platform_admin_entities / core).
var pluginIDToModuleCodeAlias = map[string]string{
	"singletons":    "core",
	"platformadmin": "platform_admin",
}

// moduleCodeToPlugin is the inverse of pluginToModuleCode, built once at init so
// the reverse lookup is deterministic. A panic here is a developer error: two
// plugin IDs mapped to the same modules.code would make the inverse ambiguous.
var moduleCodeToPlugin = func() map[string]string {
	out := make(map[string]string, len(pluginToModuleCode))
	for pluginID, code := range pluginToModuleCode {
		if existing, dup := out[code]; dup {
			panic("plugin: duplicate modules.code " + code + " mapped from both " + existing + " and " + pluginID)
		}
		out[code] = pluginID
	}
	return out
}()

// ModuleCodeFor returns the modules.code row associated with a plugin ID.
func ModuleCodeFor(pluginID string) string {
	id := strings.TrimSpace(pluginID)
	if id == "" {
		return ""
	}
	if code, ok := pluginToModuleCode[id]; ok {
		return code
	}
	if code, ok := pluginIDToModuleCodeAlias[id]; ok {
		return code
	}

	return id
}

// PluginIDForModuleCode returns the plugin registry ID for a modules.code value.
// A code with no explicit mapping is returned verbatim (the plugin ID and the
// modules.code coincide for most plugins).
func PluginIDForModuleCode(moduleCode string) string {
	code := strings.TrimSpace(moduleCode)
	if code == "" {
		return ""
	}
	if pluginID, ok := moduleCodeToPlugin[code]; ok {
		return pluginID
	}
	return code
}
