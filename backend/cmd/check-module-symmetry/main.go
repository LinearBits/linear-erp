package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type tierConfig struct {
	Version int `json:"version"`
	Tiers   map[string]struct {
		Required   []string `json:"required"`
		Optional   []string `json:"optional"`
		HTTPStrict bool     `json:"http_strict"`
	} `json:"tiers"`
	Modules              map[string]string   `json:"modules"`
	HTTPStrictModules    []string            `json:"http_strict_modules"`
	PromotionCandidates  []string            `json:"promotion_candidates"`
	DeferredCapabilities []string            `json:"deferred_capabilities"`
	HandlerAuthAllowlist map[string][]string `json:"handler_auth_allowlist"`
}

type baselineFile struct {
	Version    int         `json:"version"`
	Violations []violation `json:"violations"`
}

type violation struct {
	Module string `json:"module"`
	Rule   string `json:"rule"`
	Detail string `json:"detail"`
}

func main() {
	root := flag.String("root", ".", "backend module root")
	tiersPath := flag.String("tiers", "internal/platform/symmetry/module_tiers.json", "tier config path relative to root")
	baselinePath := flag.String("baseline", "internal/platform/symmetry/baseline.json", "baseline violations path relative to root")
	updateBaseline := flag.Bool("update-baseline", false, "write current violations to baseline (grandfather mode)")
	flag.Parse()

	cfg, err := loadTiers(filepath.Join(*root, *tiersPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "load tiers: %v\n", err)
		os.Exit(1)
	}

	baseline, err := loadBaseline(filepath.Join(*root, *baselinePath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "load baseline: %v\n", err)
		os.Exit(1)
	}

	modulesDir := filepath.Join(*root, "internal/modules")
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read modules: %v\n", err)
		os.Exit(1)
	}

	var violations []violation

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		modPath := filepath.Join(modulesDir, name)
		tier := cfg.Modules[name]
		if tier == "" {
			violations = append(violations, violation{Module: name, Rule: "tier.unclassified", Detail: "module missing from module_tiers.json"})
			continue
		}
		violations = append(violations, checkTierLayout(name, modPath, tier, cfg.Tiers[tier])...)
		violations = append(violations, checkPortNaming(name, modPath, tier)...)
		violations = append(violations, checkFunctionsPlacement(name, modPath, tier)...)
		if isHTTPStrict(name, cfg) {
			routesPath := filepath.Join(modPath, "handlers", "http", "routes.go")
			if !fileExists(routesPath) {
				fmt.Printf("  WARN [%s] HTTP-strict module missing handlers/http/routes.go\n", name)
			}
			violations = append(violations, checkHandlerSymmetry(name, modPath, cfg)...)
		}
		if tier == "pure-entity" && contains(cfg.PromotionCandidates, name) {
			if !fileExists(filepath.Join(modPath, "module.go")) {
				fmt.Printf("  WARN [%s] promotion candidate — consider promoted-entity tier with service/validation.go\n", name)
			}
		}
	}

	violations = append(violations, checkDeadCapabilities(*root, cfg.DeferredCapabilities)...)

	sort.Slice(violations, func(i, j int) bool {
		if violations[i].Module != violations[j].Module {
			return violations[i].Module < violations[j].Module
		}
		if violations[i].Rule != violations[j].Rule {
			return violations[i].Rule < violations[j].Rule
		}
		return violations[i].Detail < violations[j].Detail
	})

	if *updateBaseline {
		out := baselineFile{Version: 1, Violations: violations}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "marshal baseline: %v\n", err)
			os.Exit(1)
		}
		//nolint:gosec // G306: baseline JSON committed to git uses 0644.
		if err := os.WriteFile(filepath.Join(*root, *baselinePath), append(data, '\n'), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write baseline: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Updated baseline with %d violation(s)\n", len(violations))
		return
	}

	newViolations := diffViolations(violations, baseline.Violations)
	printReport(violations, newViolations)

	if len(newViolations) > 0 {
		fmt.Fprintf(os.Stderr, "\nFAIL: %d new symmetry violation(s) not in baseline\n", len(newViolations))
		os.Exit(1)
	}
	fmt.Printf("\nOK: module symmetry check passed (%d total, all baselined or resolved)\n", len(violations))
}

func checkTierLayout(module, modPath, tier string, spec struct {
	Required   []string `json:"required"`
	Optional   []string `json:"optional"`
	HTTPStrict bool     `json:"http_strict"`
}) []violation {
	if tier == "exception" {
		return nil
	}
	var out []violation
	for _, req := range spec.Required {
		if !pathRequirementMet(modPath, req) {
			out = append(out, violation{
				Module: module,
				Rule:   "tier.layout",
				Detail: fmt.Sprintf("tier %q requires %q", tier, req),
			})
		}
	}
	return out
}

func pathRequirementMet(modPath, req string) bool {
	switch req {
	case "types":
		return fileExists(filepath.Join(modPath, "types", "types.go")) ||
			dirExists(filepath.Join(modPath, "types"))
	case "service":
		return dirExists(filepath.Join(modPath, "service"))
	case "repository":
		return dirExists(filepath.Join(modPath, "repository"))
	case "handlers/http/routes.go":
		return fileExists(filepath.Join(modPath, "handlers", "http", "routes.go"))
	case "module.go":
		return fileExists(filepath.Join(modPath, "module.go"))
	case "plugin.go":
		return fileExists(filepath.Join(modPath, "plugin.go"))
	default:
		return fileExists(filepath.Join(modPath, req))
	}
}

func checkHandlerSymmetry(module, modPath string, cfg *tierConfig) []violation {
	routesPath := filepath.Join(modPath, "handlers", "http", "routes.go")
	data, err := os.ReadFile(routesPath)
	if err != nil {
		return nil
	}
	src := string(data)
	var out []violation

	if isAuthAllowlistedAll(module, cfg) {
		return out
	}

	handlerNames := extractHandlerFuncs(src)
	for _, h := range handlerNames {
		if isHandlerAuthAllowlisted(module, h, cfg) {
			continue
		}
		body := extractFuncBody(src, h)
		if body == "" {
			continue
		}
		if !handlerEnforcesAuth(body) {
			out = append(out, violation{
				Module: module,
				Rule:   "http.auth",
				Detail: fmt.Sprintf("handler %s missing CheckPermission", h),
			})
		}
	}

	if regexp.MustCompile(`RespondJSON\([^)]*map\[string\]any\{[^}]*"data"[^}]*"total"`).MatchString(src) {
		out = append(out, violation{
			Module: module,
			Rule:   "http.response",
			Detail: "list handler uses RespondJSON with nested {data,total}; use RespondJSONWithMeta",
		})
	}

	if strings.Contains(src, "json.NewDecoder(r.Body).Decode") {
		out = append(out, violation{
			Module: module,
			Rule:   "http.decode",
			Detail: "uses raw json.NewDecoder; prefer platformhttp.DecodeJSON",
		})
	}

	return out
}

func isHTTPStrict(module string, cfg *tierConfig) bool {
	return contains(cfg.HTTPStrictModules, module)
}

func isAuthAllowlistedAll(module string, cfg *tierConfig) bool {
	if cfg.HandlerAuthAllowlist == nil {
		return false
	}
	rules, ok := cfg.HandlerAuthAllowlist[module]
	if !ok {
		return false
	}
	for _, r := range rules {
		if r == "all" {
			return true
		}
	}
	return false
}

func isHandlerAuthAllowlisted(module, handler string, cfg *tierConfig) bool {
	if cfg.HandlerAuthAllowlist == nil {
		return false
	}
	rules, ok := cfg.HandlerAuthAllowlist[module]
	if !ok {
		return false
	}
	for _, r := range rules {
		if r == handler {
			return true
		}
	}
	return false
}

func diffViolations(current, baseline []violation) []violation {
	baseSet := make(map[string]struct{}, len(baseline))
	for _, v := range baseline {
		baseSet[v.key()] = struct{}{}
	}
	var out []violation
	for _, v := range current {
		if _, ok := baseSet[v.key()]; !ok {
			out = append(out, v)
		}
	}
	return out
}

func (v violation) key() string {
	return v.Module + "|" + v.Rule + "|" + v.Detail
}

func printReport(all, new []violation) {
	fmt.Println("=== Backend module symmetry ===")
	fmt.Printf("Total violations: %d (new: %d)\n", len(all), len(new))
	if len(new) > 0 {
		fmt.Println("\nNew violations:")
		for _, v := range new {
			fmt.Printf("  [%s] %s: %s — %s\n", v.Rule, v.Module, v.Detail, v.Rule)
		}
	}
	byModule := map[string]int{}
	for _, v := range all {
		byModule[v.Module]++
	}
	if len(byModule) > 0 {
		fmt.Println("\nBy module:")
		keys := make([]string, 0, len(byModule))
		for k := range byModule {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  %s: %d\n", k, byModule[k])
		}
	}
}
