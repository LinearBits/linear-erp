package quality

import (
	"bufio"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const erpModulePrefix = "github.com/LinearBits/linear-erp/"

type erpTier int

const (
	tierUnknown erpTier = iota
	tierLeaf
	tierPlatformCore
	tierDomain
	tierPlatformSvc
	tierAdapters
	tierModules
	tierApp
	tierSuites
	tierCmd
	tierTestDouble
)

var platformCorePackages = map[string]bool{
	"approval":         true,
	"audit":            true,
	"authcore":         true,
	"buildinfo":        true,
	"cache":            true,
	"cluster":          true,
	"customfields":     true,
	"config":           true,
	"constants":        true,
	"db":               true,
	"dbsafety":         true,
	"demorequests":     true,
	"email":            true,
	"entitlements":     true,
	"entitypolicy":     true,
	"entityregistry":   true,
	"entitystore":      true,
	"errors":           true,
	"extensions":       true,
	"identity":         true,
	"industrypacks":    true,
	"ioutil":           true,
	"lifecycle":        true,
	"logging":          true,
	"logicengine":      true,
	"negativestock":    true,
	"observability":    true,
	"pagination":       true,
	"plugincaps":       true,
	"redislog":         true,
	"refguard":         true,
	"resilience":       true,
	"rolelevel":        true,
	"rulecache":        true,
	"safehttp":         true,
	"secretbox":        true,
	"storage":          true,
	"store":            true,
	"tenant":           true,
	"validation":       true,
	"workflowsettings": true,
}

func classifyERPTier(pkg string) erpTier {
	switch {
	case pkg == "internal/suites" || pkg == "assets/fonts" || strings.HasPrefix(pkg, "internal/pkg/") || pkg == "internal/pkg":
		return tierLeaf
	case pkg == "internal/quality":
		return tierSuites
	case strings.HasPrefix(pkg, "internal/testutil") ||
		strings.Contains(pkg, "/repomock") ||
		strings.HasSuffix(pkg, "/postest") ||
		strings.HasSuffix(pkg, "/processtest"):
		return tierTestDouble
	case strings.HasPrefix(pkg, "internal/platform/"):
		rest := strings.TrimPrefix(pkg, "internal/platform/")
		top := strings.Split(rest, "/")[0]
		if top == "app" {
			return tierApp
		}
		if strings.HasPrefix(rest, "logicengine/route") {
			return tierPlatformSvc
		}
		if platformCorePackages[top] {
			return tierPlatformCore
		}
		return tierPlatformSvc
	case strings.HasPrefix(pkg, "internal/domain/"):
		return tierDomain
	case pkg == "internal/cli" || strings.HasPrefix(pkg, "internal/adapters/"):
		return tierAdapters
	case strings.HasPrefix(pkg, "internal/modules/"):
		return tierModules
	case strings.HasPrefix(pkg, "internal/suites/"):
		return tierSuites
	case pkg == "." || pkg == "erp" || pkg == "cmd" || strings.HasPrefix(pkg, "cmd/") || strings.HasPrefix(pkg, "tools/"):
		return tierCmd
	default:
		return tierUnknown
	}
}

func erpArchBackendRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func collectERPProdImports(t *testing.T, root string) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	edges := make(map[string]map[string]bool)

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "bin" || name == ".git" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/quality/") {
			return nil
		}
		pkg := filepath.ToSlash(filepath.Dir(rel))
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		if edges[pkg] == nil {
			edges[pkg] = make(map[string]bool)
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if !strings.HasPrefix(p, erpModulePrefix) {
				continue
			}
			target := strings.TrimPrefix(p, erpModulePrefix)
			if target != pkg {
				edges[pkg][target] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk backend sources: %v", err)
	}

	out := make(map[string][]string, len(edges))
	for src, set := range edges {
		list := make([]string, 0, len(set))
		for dst := range set {
			list = append(list, dst)
		}
		sort.Strings(list)
		out[src] = list
	}
	return out
}

func TestArchitecture_StrictLayerDAGAndCycles(t *testing.T) {
	root := erpArchBackendRoot(t)
	edges := collectERPProdImports(t, root)

	var violations []string
	var pkgs []string
	for pkg := range edges {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)

	for _, src := range pkgs {
		srcTier := classifyERPTier(src)
		if srcTier == tierUnknown {
			violations = append(violations, "unclassified production package: "+src)
			continue
		}
		for _, dst := range edges[src] {
			dstTier := classifyERPTier(dst)
			if dstTier == tierUnknown {
				violations = append(violations, "unclassified dependency target: "+src+" -> "+dst)
				continue
			}
			if dstTier == tierTestDouble && srcTier != tierTestDouble {
				violations = append(violations, "production code imports test double: "+src+" -> "+dst)
				continue
			}
			// App composition root may wire internal/suites/profile cleanly.
			if src == "internal/platform/app" && (dst == "internal/suites/profile" || dst == "internal/suites") {
				continue
			}
			if srcTier < dstTier {
				violations = append(violations, "upward layer dependency: "+src+" -> "+dst)
			}
		}
	}

	if len(violations) > 0 {
		t.Fatalf("layer boundary violations:\n%s", strings.Join(violations, "\n"))
	}

	// Verify 0 Go package cycles across non-test code.
	index := 0
	indices := make(map[string]int, len(pkgs))
	low := make(map[string]int, len(pkgs))
	onStack := make(map[string]bool, len(pkgs))
	var stack []string
	var cycles [][]string

	var strongConnect func(string)
	strongConnect = func(v string) {
		indices[v] = index
		low[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range edges[v] {
			if _, seen := indices[w]; !seen {
				strongConnect(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] && indices[w] < low[v] {
				low[v] = indices[w]
			}
		}
		if low[v] == indices[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			if len(scc) > 1 {
				slices.Sort(scc)
				cycles = append(cycles, scc)
			}
		}
	}
	for _, v := range pkgs {
		if _, seen := indices[v]; !seen {
			strongConnect(v)
		}
	}
	if len(cycles) > 0 {
		t.Fatalf("package cycles detected: %v", cycles)
	}
}

func TestArchitecture_ProductionFileSizeRatchet(t *testing.T) {
	const hardCap = 900
	const softCap = 600

	// Shrink-only ratchet for legacy >600 LOC files (update downward when split).
	ratchet := map[string]int{
		"internal/modules/dashboard/service/report_service.go":   860,
		"internal/adapters/seed/refresh.go":                      654,
		"internal/modules/reports/service/ledger_anomalies.go":   652,
		"internal/modules/forecasting/service/replenish_plan.go": 638,
		"internal/modules/finance/journal_requests_port.go":      620,
	}

	root := erpArchBackendRoot(t)
	var violations []string

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "bin" || name == ".git" || name == "dbgen" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		lines := 0
		for scanner.Scan() {
			lines++
		}
		if err := scanner.Err(); err != nil {
			return err
		}
		if lines > hardCap {
			violations = append(violations, rel+" exceeds hard cap ("+strconv.Itoa(lines)+" > "+strconv.Itoa(hardCap)+" LOC)")
			return nil
		}
		if maxAllowed, ok := ratchet[rel]; ok {
			if lines > maxAllowed {
				violations = append(violations, rel+" grew beyond ratchet ("+strconv.Itoa(lines)+" > "+strconv.Itoa(maxAllowed)+" LOC)")
			}
		} else if lines > softCap {
			violations = append(violations, rel+" exceeds 600 LOC soft cap ("+strconv.Itoa(lines)+" LOC)")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk files: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("file size violations:\n%s", strings.Join(violations, "\n"))
	}
}
