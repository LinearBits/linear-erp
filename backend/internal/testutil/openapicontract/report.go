package openapicontract

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// OperationResult is one operation's outcome, recorded for the report.
type OperationResult struct {
	Operation      string  `json:"operation"`
	EntityName     string  `json:"entityName,omitempty"`
	ReadOnlyEntity bool    `json:"readOnlyEntity,omitempty"`
	StatusCode     int     `json:"statusCode"`
	Outcome        Outcome `json:"outcome"`
	Detail         string  `json:"detail,omitempty"`
}

// ModuleResult aggregates outcomes for every operation attributed to one module.
type ModuleResult struct {
	Module     string            `json:"module"`
	Pass       int               `json:"pass"`
	Soft       int               `json:"soft"`
	Hard       int               `json:"hard"`
	Skipped    int               `json:"skipped"`
	Failures   []OperationResult `json:"failures,omitempty"`
	Skips      []OperationResult `json:"skips,omitempty"`
	Operations []OperationResult `json:"operations,omitempty"`
}

// Total is the number of operations actually exercised (excludes skipped).
func (m *ModuleResult) Total() int { return m.Pass + m.Soft + m.Hard }

// Report aggregates ModuleResults keyed by module ID, plus totals.
type Report struct {
	Modules map[string]*ModuleResult `json:"modules"`
	// spec, when set, enables optional response-body schema validation on PASS
	// paths during Record (see ValidateResponseBody). Not serialized.
	spec *Spec
}

// NewReport returns an empty Report.
func NewReport() *Report {
	return &Report{Modules: map[string]*ModuleResult{}}
}

func (r *Report) moduleResult(module string) *ModuleResult {
	mr, ok := r.Modules[module]
	if !ok {
		mr = &ModuleResult{Module: module}
		r.Modules[module] = mr
	}
	return mr
}

// SetSpec attaches the OpenAPI spec used for optional response-body schema
// validation during Record. Nil disables validation (unit tests).
func (r *Report) SetSpec(spec *Spec) {
	if r != nil {
		r.spec = spec
	}
}

// RecordSkipped records an intentionally-skipped operation (denylist,
// read-safe gating). Skipped operations don't count toward coverage.
func (r *Report) RecordSkipped(module string, op Operation, reason string) {
	entry := OperationResult{
		Operation:      op.Method + " " + op.PathTemplate,
		EntityName:     op.EntityName,
		ReadOnlyEntity: op.ReadOnlyEntity,
		Outcome:        OutcomeSkipped,
		Detail:         reason,
	}
	mr := r.moduleResult(module)
	mr.Skipped++
	mr.Skips = append(mr.Skips, entry)
}

// HardFailures returns every HARD OperationResult across all modules,
// prefixed with their owning module, in stable module-then-operation order.
func (r *Report) HardFailures() []string {
	var out []string
	for _, module := range r.sortedModules() {
		mr := r.Modules[module]
		for _, f := range mr.Failures {
			out = append(out, fmt.Sprintf("[%s] %s -> %d (%s)", module, f.Operation, f.StatusCode, f.Detail))
		}
	}
	return out
}

// ZeroCoverageModules returns modules that had every operation skipped (no
// exercised operations at all) — a coverage gap the plan treats as HARD.
// This only catches modules that appear in the report at all; a module with
// no attributed operations whatsoever never appears here — see
// RequiredModuleCoverageGaps for the check that actually enforces "every
// module is covered".
func (r *Report) ZeroCoverageModules() []string {
	var out []string
	for _, module := range r.sortedModules() {
		mr := r.Modules[module]
		if mr.Total() == 0 && mr.Skipped > 0 {
			out = append(out, module)
		}
	}
	return out
}

// ManifestInfo is the subset of a plugin manifest's shape needed to decide
// whether it is expected to have OpenAPI-exercisable coverage. Kept as a
// narrow struct (rather than importing pluginkit.Manifest) so this package
// stays decoupled from pluginkit, matching the ModuleOwner interface
// pattern used by ModuleMap.
type ManifestInfo struct {
	ID    string
	Core  bool
	Empty bool // true when the manifest declares no routes/functions/entities/commands/events/capabilities
}

// RequiredModuleIDs returns the manifest IDs that are expected to have at
// least one exercised OpenAPI operation: every manifest except intentional
// non-product/empty ones. Empty-stub manifests (already logged separately
// at boot — see app.emptyStubManifestIDs) are excluded because Expand() can
// never produce an operation for them; excludeIDs additionally removes
// dev-only scaffolding (e.g. the "test" module) that the caller knows has
// no real OpenAPI surface worth gating on.
func RequiredModuleIDs(manifests []ManifestInfo, excludeIDs ...string) []string {
	exclude := make(map[string]bool, len(excludeIDs))
	for _, id := range excludeIDs {
		exclude[id] = true
	}
	out := make([]string, 0, len(manifests))
	for _, m := range manifests {
		if m.Empty || exclude[m.ID] {
			continue
		}
		out = append(out, m.ID)
	}
	sort.Strings(out)
	return out
}

// RequiredModuleCoverageGaps returns every ID in requiredModuleIDs without a
// classified or intentionally skipped operation — including modules that
// never appear in r.Modules at all because no expanded operation ever mapped
// to them. Skipped operations count here because read-safe live runs must not
// report write-only modules as undocumented.
func (r *Report) RequiredModuleCoverageGaps(requiredModuleIDs []string) []string {
	var out []string
	for _, id := range requiredModuleIDs {
		mr, ok := r.Modules[id]
		if !ok || (mr.Total() == 0 && mr.Skipped == 0) {
			out = append(out, id)
		}
	}
	return out
}

func (r *Report) sortedModules() []string {
	modules := make([]string, 0, len(r.Modules))
	for m := range r.Modules {
		modules = append(modules, m)
	}
	sort.Strings(modules)
	return modules
}

// Summary renders a human-readable per-module pass/soft/hard/skipped table.
func (r *Report) Summary() string {
	var b strings.Builder
	totalPass, totalSoft, totalHard, totalSkipped := 0, 0, 0, 0
	fmt.Fprintf(&b, "%-30s %6s %6s %6s %8s\n", "MODULE", "PASS", "SOFT", "HARD", "SKIPPED")
	for _, module := range r.sortedModules() {
		mr := r.Modules[module]
		fmt.Fprintf(&b, "%-30s %6d %6d %6d %8d\n", module, mr.Pass, mr.Soft, mr.Hard, mr.Skipped)
		totalPass += mr.Pass
		totalSoft += mr.Soft
		totalHard += mr.Hard
		totalSkipped += mr.Skipped
	}
	fmt.Fprintf(&b, "%-30s %6d %6d %6d %8d\n", "TOTAL", totalPass, totalSoft, totalHard, totalSkipped)
	return b.String()
}

// TotalSkipped returns the number of intentionally skipped operations across
// all modules.
func (r *Report) TotalSkipped() int {
	if r == nil {
		return 0
	}
	n := 0
	for _, mr := range r.Modules {
		n += mr.Skipped
	}
	return n
}

// SkippedOperations returns every skipped operation with its reason, prefixed
// by module, in stable order.
func (r *Report) SkippedOperations() []string {
	if r == nil {
		return nil
	}
	var out []string
	for _, module := range r.sortedModules() {
		mr := r.Modules[module]
		for _, s := range mr.Skips {
			out = append(out, fmt.Sprintf("[%s] %s (%s)", module, s.Operation, s.Detail))
		}
	}
	return out
}

func (r *Report) WriteJSON(path string) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal openapi contract report: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("write openapi contract report %s: %w", path, err)
	}
	return nil
}

// Gate returns an error describing every HARD failure and zero-coverage
// module, or nil when the run is clean. Intended for tb.Fatal/t.Error at the
// end of a contract test.
func (r *Report) Gate() error {
	var problems []string
	problems = append(problems, r.HardFailures()...)
	for _, m := range r.ZeroCoverageModules() {
		problems = append(problems, fmt.Sprintf("[%s] module has zero exercised operations", m))
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("openapi contract violations (%d):\n%s", len(problems), strings.Join(problems, "\n"))
}

// GateWithRequiredModules is Gate plus a manifest-completeness check:
// every ID in requiredModuleIDs (build via RequiredModuleIDs) must have at
// least one exercised operation, whether or not it ever appeared in the
// report. This is the check callers should use to actually enforce "every
// module is covered" — Gate alone only catches modules already present
// with only-skipped operations.
func (r *Report) GateWithRequiredModules(requiredModuleIDs []string) error {
	var problems []string
	problems = append(problems, r.HardFailures()...)
	for _, m := range r.RequiredModuleCoverageGaps(requiredModuleIDs) {
		problems = append(problems, fmt.Sprintf("[%s] required module has zero exercised operations", m))
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("openapi contract violations (%d):\n%s", len(problems), strings.Join(problems, "\n"))
}

// GateWithRequiredModulesAndSoftCeilingFor is GateWithRequiredModules plus an
// optional soft-failure ceiling. When maxSoftPct > 0, the run fails if the
// overall Soft/(Pass+Soft+Hard)*100 exceeds maxSoftPct, or if any module with
// Total()>10 has Soft/Total*100 above the ceiling. maxSoftPct <= 0 skips the
// soft check. The ceiling is scoped to softCeilingModules when non-empty
// (used to ratchet auth/finance/inventory/sales/pos without failing on
// high-soft sparse modules like pos_session).
func (r *Report) GateWithRequiredModulesAndSoftCeilingFor(requiredModuleIDs []string, maxSoftPct float64, softCeilingModules []string) error {
	var problems []string
	problems = append(problems, r.HardFailures()...)
	for _, m := range r.RequiredModuleCoverageGaps(requiredModuleIDs) {
		problems = append(problems, fmt.Sprintf("[%s] required module has zero exercised operations", m))
	}
	if maxSoftPct > 0 {
		problems = append(problems, r.softCeilingViolationsForModules(maxSoftPct, softCeilingModules)...)
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("openapi contract violations (%d):\n%s", len(problems), strings.Join(problems, "\n"))
}

// softCeilingViolationsForModules reports module soft-ceiling violations,
// scoped to moduleIDs when non-nil/non-empty.
func (r *Report) softCeilingViolationsForModules(maxSoftPct float64, moduleIDs []string) []string {
	var problems []string
	totalPass, totalSoft, totalHard := 0, 0, 0
	var overCeiling []string
	allow := toModuleSet(moduleIDs)
	for _, module := range r.sortedModules() {
		if len(allow) > 0 && !allow[module] {
			continue
		}
		mr := r.Modules[module]
		totalPass += mr.Pass
		totalSoft += mr.Soft
		totalHard += mr.Hard
		if mr.Total() > 10 {
			pct := float64(mr.Soft) / float64(mr.Total()) * 100
			if pct > maxSoftPct {
				overCeiling = append(overCeiling, fmt.Sprintf("%s (%.1f%% soft)", module, pct))
			}
		}
	}
	total := totalPass + totalSoft + totalHard
	if total > 0 {
		overallPct := float64(totalSoft) / float64(total) * 100
		if overallPct > maxSoftPct {
			msg := fmt.Sprintf("soft rate %.1f%% exceeds ceiling %.1f%%", overallPct, maxSoftPct)
			if len(overCeiling) > 0 {
				msg += "; modules over ceiling: " + strings.Join(overCeiling, ", ")
			}
			problems = append(problems, msg)
		}
	}
	if len(overCeiling) > 0 && (total == 0 || float64(totalSoft)/float64(total)*100 <= maxSoftPct) {
		problems = append(problems, "modules over soft ceiling "+fmt.Sprintf("%.1f%%: %s", maxSoftPct, strings.Join(overCeiling, ", ")))
	}
	return problems
}

func toModuleSet(ids []string) map[string]bool {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// ManifestSurface is the subset of a plugin manifest needed to decide whether
// it is expected to have OpenAPI-exercisable coverage. Kept as a narrow
// struct so this package stays decoupled from pluginkit.
type ManifestSurface struct {
	ID           string
	Core         bool
	Routes       int
	PublicRoutes int
	Functions    int
	Commands     int
	Entities     int
	Publishes    int
	Subscribes   int
	Provides     int
}

// ManifestInfosFrom converts manifest surfaces into ManifestInfo values for
// RequiredModuleIDs. Callers map pluginkit.Manifest (or equivalent) into
// ManifestSurface; Empty is true when the surface declares no
// routes/functions/entities/commands/events/capabilities.
func ManifestInfosFrom(surfaces []ManifestSurface) []ManifestInfo {
	out := make([]ManifestInfo, 0, len(surfaces))
	for _, s := range surfaces {
		out = append(out, ManifestInfo{
			ID:   s.ID,
			Core: s.Core,
			Empty: s.Routes == 0 && s.PublicRoutes == 0 && s.Functions == 0 &&
				s.Commands == 0 && s.Entities == 0 &&
				s.Publishes == 0 && s.Subscribes == 0 &&
				s.Provides == 0,
		})
	}
	return out
}
