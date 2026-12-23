package pluginkit

// SurfaceCatalog classifies plugins by catalogue surface while preserving a
// package-level default for existing callers.
type SurfaceCatalog struct {
	platformIDs map[string]struct{}
}

// NewSurfaceCatalog creates a plugin-surface classifier from explicit IDs.
func NewSurfaceCatalog(platformIDs ...string) *SurfaceCatalog {
	ids := make(map[string]struct{}, len(platformIDs))
	for _, id := range platformIDs {
		ids[id] = struct{}{}
	}
	return &SurfaceCatalog{platformIDs: ids}
}

var defaultSurfaceCatalog = NewSurfaceCatalog(
	"ai",
	"apikeys",
	"attachments",
	"edge_functions",
	"export",
	"observability",
	"platformadmin",
	"system",
	"templates",
	"webhooks",
)

// DefaultSurfaceCatalog returns the process-wide plugin surface classifier.
func DefaultSurfaceCatalog() *SurfaceCatalog {
	return defaultSurfaceCatalog
}

// IsPlatformSurfacePlugin reports whether id is infra/dev surface only.
func IsPlatformSurfacePlugin(id string) bool {
	return DefaultSurfaceCatalog().IsPlatform(id)
}

// IsPlatform reports whether id is infra/dev surface only.
func (c *SurfaceCatalog) IsPlatform(id string) bool {
	if c == nil {
		return false
	}
	_, ok := c.platformIDs[id]
	return ok
}

// FilterManifestsBySurface filters catalogue manifests by ?surface= query param.
// surface: "" (all), "tenant" (exclude infra), "platform" (infra only).
func FilterManifestsBySurface(manifests []Manifest, surface string) []Manifest {
	return DefaultSurfaceCatalog().FilterManifests(manifests, surface)
}

// FilterManifests filters manifests by the requested catalogue surface.
func (c *SurfaceCatalog) FilterManifests(manifests []Manifest, surface string) []Manifest {
	switch surface {
	case "tenant":
		out := make([]Manifest, 0, len(manifests))
		for _, m := range manifests {
			if !c.IsPlatform(m.ID) {
				out = append(out, m)
			}
		}
		return out
	case "platform":
		out := make([]Manifest, 0, len(manifests))
		for _, m := range manifests {
			if c.IsPlatform(m.ID) {
				out = append(out, m)
			}
		}
		return out
	default:
		out := make([]Manifest, len(manifests))
		copy(out, manifests)
		return out
	}
}

// FilterOrderBySurface filters host order to match FilterManifestsBySurface results.
func FilterOrderBySurface(order []string, surface string) []string {
	return DefaultSurfaceCatalog().FilterOrder(order, surface)
}

// FilterOrder filters plugin order by the requested catalogue surface.
func (c *SurfaceCatalog) FilterOrder(order []string, surface string) []string {
	out := make([]string, 0, len(order))
	for _, id := range order {
		isInfra := c.IsPlatform(id)
		switch surface {
		case "tenant":
			if !isInfra {
				out = append(out, id)
			}
		case "platform":
			if isInfra {
				out = append(out, id)
			}
		default:
			out = append(out, id)
		}
	}
	return out
}
