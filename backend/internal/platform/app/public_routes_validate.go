package app

import (
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// validatePublicRouteReconciliation checks that every manifest PublicRoutes entry
// is indexed on the host and does not share a normalized shape with a private
// Routes entry owned by a different pluginkit. Public routes are mounted via
// mountPublicModuleRoutes → Module.RegisterPublicRoutes
// (see routes.go); this validator catches catalogue drift before traffic hits
// ungated or mis-attributed paths.
func validatePublicRouteReconciliation(host *pluginkit.Host) []string {
	if host == nil {
		return []string{"plugin host is nil"}
	}
	privateShapeOwner := make(map[string]string)
	for _, m := range host.Manifests() {
		for _, route := range m.Routes {
			privateShapeOwner[pluginkit.NormalizeRouteShape(route)] = m.ID
		}
	}
	var problems []string
	for _, m := range host.Manifests() {
		for _, route := range m.PublicRoutes {
			shape := pluginkit.NormalizeRouteShape(route)
			if owner, ok := privateShapeOwner[shape]; ok && owner != m.ID {
				problems = append(problems, fmt.Sprintf("plugin %q public route %q collides with private route shape owned by %q", m.ID, route, owner))
			}
			probe := route
			if probe != "" && probe[len(probe)-1] != '/' {
				probe += "/"
			}
			owner, ok := host.RouteOwner(probe)
			if !ok || owner != m.ID {
				problems = append(problems, fmt.Sprintf("plugin %q public route %q not owned in host index (owner=%q ok=%v)", m.ID, route, owner, ok))
			}
		}
	}
	return problems
}
