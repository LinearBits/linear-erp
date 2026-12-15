package openapicontract

import "strings"

// ModuleOwner resolves the plugin/module ID that owns a given concrete
// Operation. It is satisfied by *pluginkit.Host (EntityOwner/FunctionOwner/
// RouteOwner) — kept as a narrow interface here so this package does not
// need to import pluginkit's full surface.
type ModuleOwner interface {
	EntityOwner(name string) (string, bool)
	FunctionOwner(fnName string) (string, bool)
	RouteOwner(normalizedPath string) (string, bool)
}

// ModuleMap resolves the owning module for every expanded Operation.
type ModuleMap struct {
	host ModuleOwner
}

// NewModuleMap wraps a ModuleOwner (typically *pluginkit.Host) for operation
// ownership lookups.
func NewModuleMap(host ModuleOwner) *ModuleMap {
	return &ModuleMap{host: host}
}

// unownedModule is the bucket used for operations that don't map to a
// declared plugin manifest (core/legacy platform routes such as auth,
// bootstrap, files, uploads, health).
const unownedModule = "_unowned"

// Owner returns the module ID that owns op, defaulting to unownedModule when
// no manifest declares it (this still counts toward op coverage; it just
// isn't attributed to a specific plugin).
func (m *ModuleMap) Owner(op Operation) string {
	if m == nil || m.host == nil {
		return unownedModule
	}
	switch op.Kind {
	case KindEntity:
		if id, ok := m.host.EntityOwner(op.EntityName); ok {
			return id
		}
	case KindFunction:
		if id, ok := m.host.FunctionOwner(op.FunctionName); ok {
			return id
		}
	default:
		if id, ok := m.host.RouteOwner(stripAPIPrefix(op.PathTemplate)); ok {
			return id
		}
	}
	return unownedModule
}

// stripAPIPrefix drops the "/api/v1", "/api/v1/public" and "/api/platform"
// mount prefixes so the remaining path matches the route prefixes declared in
// plugin manifests (e.g. manifest.Routes = []string{"/customers"}), as
// production's app.StripAPIPrefix does.
func stripAPIPrefix(path string) string {
	for _, prefix := range []string{"/api/v1/public", "/api/v1", "/api/platform", "/api"} {
		if rest, ok := cutPrefix(path, prefix); ok {
			return rest
		}
	}
	return path
}

func cutPrefix(s, prefix string) (string, bool) {
	if !strings.HasPrefix(s, prefix) {
		return s, false
	}
	rest := s[len(prefix):]
	if rest == "" {
		return "/", true
	}
	if rest[0] != '/' {
		return s, false
	}
	return rest, true
}
