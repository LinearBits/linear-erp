package pluginkit

import (
	"strings"
)

func (h *Host) RouteOwner(normalizedPath string) (string, bool) {
	if h.routeByPlugin == nil {
		return "", false
	}
	pathSegs := routeSegments(normalizedPath)
	bestScore := -1
	bestOwner := ""
	for prefix, owner := range h.routeByPlugin {
		prefSegs := routeSegments(prefix)
		if len(prefSegs) == 0 || len(prefSegs) > len(pathSegs) {
			continue
		}
		literal, matched := 0, true
		for i, seg := range prefSegs {
			if isRoutePlaceholder(seg) {
				continue // {param} matches any one segment
			}
			if pathSegs[i] != seg {
				matched = false
				break
			}
			literal++
		}
		if !matched {
			continue
		}
		// Most segments consumed wins; ties broken by most literal segments,
		// then deterministically by owner ID so map-iteration order can never
		// decide which plugin gates an ambiguous path.
		score := len(prefSegs)*1000 + literal
		if score > bestScore || (score == bestScore && owner < bestOwner) {
			bestScore = score
			bestOwner = owner
		}
	}
	if bestOwner != "" {
		return bestOwner, true
	}
	return "", false
}

// routeSegments splits an absolute path into its non-empty segments.
func routeSegments(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// isRoutePlaceholder reports whether a route segment is a chi placeholder like "{id}".
func isRoutePlaceholder(seg string) bool {
	return len(seg) >= 2 && seg[0] == '{' && seg[len(seg)-1] == '}'
}

// compareSemver compares two semantic versions, returning -1, 0 or +1. It
// compares the major.minor.patch triple first; on a tie it applies the semver
// pre-release rules — a version WITH a pre-release ranks BELOW the same version
// without one (1.2.0-beta < 1.2.0), and two pre-releases compare per semver §11
// (dot-separated identifiers; numeric identifiers compare numerically and rank
// below alphanumeric ones, so 1.2.0-rc.2 < 1.2.0-rc.10 < 1.2.0-rc.beta).
// An optional leading "v" and any "+build" metadata are ignored. Both inputs are
// assumed to have passed Manifest.Validate (semverPattern).
