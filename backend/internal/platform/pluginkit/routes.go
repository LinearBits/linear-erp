package pluginkit

import (
	"fmt"
	"strings"
)

// NormalizeRouteShape rewrites every "{param}" segment to "{}" so route prefixes
// differing only in placeholder names compare equal. Exported for symmetry
// validation and registry collision detection.
func NormalizeRouteShape(route string) string {
	segs := routeSegments(route)
	for i, s := range segs {
		if isRoutePlaceholder(s) {
			segs[i] = "{}"
		}
	}
	if len(segs) == 0 {
		return "/"
	}
	return "/" + strings.Join(segs, "/")
}

// ValidateManifestRouteOwnership checks that every declared route prefix is
// indexed on the host and resolves back to the declaring plugin via RouteOwner.
// This is a boot-time parity guard between manifest catalogue routes and the
// host's route ownership index (not a chi walk of mounted handlers).
func ValidateManifestRouteOwnership(h *Host) []string {
	if h == nil {
		return []string{"plugin host is nil"}
	}
	var problems []string
	for _, m := range h.Manifests() {
		for _, route := range manifestRoutes(m) {
			route = strings.TrimSpace(route)
			if route == "" {
				problems = append(problems, fmt.Sprintf("plugin %q declares empty route prefix", m.ID))
				continue
			}
			probe := route
			if !strings.HasSuffix(probe, "/") {
				probe += "/"
			}
			owner, ok := h.RouteOwner(probe)
			if !ok || owner != m.ID {
				problems = append(problems, fmt.Sprintf("plugin %q route %q not owned by manifest (owner=%q ok=%v)", m.ID, route, owner, ok))
			}
		}
	}
	return problems
}

func validateManifestRoutes(m Manifest) error {
	seen := make(map[string]string, len(m.Routes)+len(m.PublicRoutes))
	for _, route := range manifestRoutes(m) {
		trimmed := strings.TrimSpace(route)
		if trimmed == "" {
			return fmt.Errorf("plugin %q: route prefix must not be empty", m.ID)
		}
		if trimmed != route {
			return fmt.Errorf("plugin %q: route %q must not have surrounding whitespace", m.ID, route)
		}
		if !strings.HasPrefix(route, "/") {
			return fmt.Errorf("plugin %q: route %q must start with /", m.ID, route)
		}
		shape := NormalizeRouteShape(route)
		if existing, ok := seen[shape]; ok {
			return fmt.Errorf("plugin %q: duplicate route shape %q conflicts with %q", m.ID, route, existing)
		}
		seen[shape] = route
	}
	return nil
}

func manifestRoutes(m Manifest) []string {
	routes := make([]string, 0, len(m.Routes)+len(m.PublicRoutes))
	routes = append(routes, m.Routes...)
	routes = append(routes, m.PublicRoutes...)
	return routes
}
