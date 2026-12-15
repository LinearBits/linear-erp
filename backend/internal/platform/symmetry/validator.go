// Package symmetry validates the platform's plugin architecture invariants at
// boot time. A violation is a programmer error and must abort startup immediately
// to prevent silent misconfiguration from reaching production.
package symmetry

import (
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Violation describes a single symmetry invariant that was broken.
type Violation struct {
	Rule   string // short identifier, e.g. "MISSING_CAPABILITY"
	Plugin string // plugin ID involved, if applicable
	Detail string // human-readable description
}

func (v Violation) Error() string {
	if v.Plugin != "" {
		return fmt.Sprintf("[%s] plugin=%s: %s", v.Rule, v.Plugin, v.Detail)
	}
	return fmt.Sprintf("[%s] %s", v.Rule, v.Detail)
}

// Report collects zero or more violations found during validation.
type Report struct {
	Violations []Violation
}

// OK returns true when no violations were found.
func (r *Report) OK() bool { return len(r.Violations) == 0 }

// Error returns a single concatenated error string listing all violations.
// Returns "" when OK().
func (r *Report) Error() string {
	if r.OK() {
		return ""
	}
	msgs := make([]string, len(r.Violations))
	for i, v := range r.Violations {
		msgs[i] = v.Error()
	}
	return "symmetry violations:\n  " + strings.Join(msgs, "\n  ")
}

// Validate runs all symmetry checks against the provided plugin host and service
// registry. It returns a Report describing every violation found; call
// report.OK() to test for a clean result.
//
// Checks performed:
//  1. Every manifest-declared capability provider is registered in the service
//     registry.
//  2. Every manifest-declared capability requirement is satisfiable (provided
//     by at least one other plugin that is registered in the host).
//  3. No two plugins declare overlapping route prefixes (conflict detection).
//  4. No two plugins declare the same function name (conflict detection).
//  5. All manifests pass Manifest.Validate() (catches regressions after merge).
func Validate(host *pluginkit.Host, reg pluginkit.ServiceRegistry) *Report {
	report := &Report{}

	if host == nil {
		report.Violations = append(report.Violations, Violation{
			Rule:   "NO_HOST",
			Detail: "pluginkit.Host is nil — plugin system not initialized",
		})
		return report
	}

	manifests := host.Manifests()

	// 1. All manifests pass structural validation.
	for _, m := range manifests {
		if err := m.Validate(); err != nil {
			report.Violations = append(report.Violations, Violation{
				Rule:   "INVALID_MANIFEST",
				Plugin: m.ID,
				Detail: err.Error(),
			})
		}
	}

	// 2. Capability provider is registered.
	if reg != nil {
		for _, m := range manifests {
			for _, cap := range m.Provides {
				capStr := string(cap)
				if !reg.Has(capStr) {
					report.Violations = append(report.Violations, Violation{
						Rule:   "MISSING_CAPABILITY",
						Plugin: m.ID,
						Detail: fmt.Sprintf("declares capability %q in Provides but nothing is registered in the service registry for it", capStr),
					})
				}
			}
		}
	}

	// 2b. Every Requires capability is satisfiable by an in-set provider.
	for _, m := range manifests {
		for _, req := range m.Requires {
			capStr := string(req)
			if _, ok := host.Provider(req); ok {
				continue
			}
			report.Violations = append(report.Violations, Violation{
				Rule:   "UNSATISFIED_REQUIREMENT",
				Plugin: m.ID,
				Detail: fmt.Sprintf("requires capability %q which no in-set plugin provides", capStr),
			})
		}
	}

	// 3. Route conflict detection (placeholder-normalized shape).
	routeOwner := make(map[string]string)
	for _, m := range manifests {
		for _, route := range append(m.Routes, m.PublicRoutes...) {
			key := pluginkit.NormalizeRouteShape(route)
			if existing, conflict := routeOwner[key]; conflict && existing != m.ID {
				report.Violations = append(report.Violations, Violation{
					Rule:   "ROUTE_CONFLICT",
					Plugin: m.ID,
					Detail: fmt.Sprintf("route %q (shape %q) already declared by plugin %q", route, key, existing),
				})
				continue
			}
			routeOwner[key] = m.ID
		}
	}

	// 4. Function name conflict detection.
	fnOwner := make(map[string]string)
	for _, m := range manifests {
		for _, fn := range m.Functions {
			if existing, conflict := fnOwner[fn]; conflict && existing != m.ID {
				report.Violations = append(report.Violations, Violation{
					Rule:   "FUNCTION_CONFLICT",
					Plugin: m.ID,
					Detail: fmt.Sprintf("function %q already declared by plugin %q", fn, existing),
				})
				continue
			}
			fnOwner[fn] = m.ID
		}
	}

	// Sort violations for deterministic output in tests and logs.
	sort.Slice(report.Violations, func(i, j int) bool {
		if report.Violations[i].Rule != report.Violations[j].Rule {
			return report.Violations[i].Rule < report.Violations[j].Rule
		}
		return report.Violations[i].Plugin < report.Violations[j].Plugin
	})

	return report
}

// MustValidate runs Validate and logs every violation. It DOES NOT panic or
// os.Exit because plugins may legitimately not register every capability in all
// test environments. The caller decides whether to treat violations as fatal.
//
// In production, the composition root should call:
//
//	if report := symmetry.Validate(host, reg); !report.OK() {
//	    logging.InfraEvent(logging.RootContext("platform", "symmetry"), slog.LevelError, "symmetry.validation_failed", logging.ErrorAttr(report), slog.String("failure_location", "symmetry.MustValidate"))
//	    os.Exit(1)
//	}
func MustValidate(host *pluginkit.Host, reg pluginkit.ServiceRegistry) *Report {
	report := Validate(host, reg)
	if !report.OK() {
		for _, v := range report.Violations {
			logging.InfraEvent(
				logging.RootContext("platform", "symmetry"),
				slog.LevelError, "symmetry.violation_found",
				slog.String("module", "symmetry"),
				slog.String("operation", "must_validate"),
				slog.String("failure_location", "symmetry.MustValidate"),
				slog.String("rule", v.Rule),
				slog.String("plugin", v.Plugin),
				slog.String("detail", v.Detail),
			)
		}
	}
	return report
}
