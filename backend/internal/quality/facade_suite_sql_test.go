package quality

// The erp/ facade and the kernel platform packages should reach feature-suite
// data through that suite's module services, not its tables. This ratchet
// records which feature-suite tables each of them names in SQL today, in a
// shrink-only baseline; a new pair fails.

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/ownership"
)

const (
	facadeSuiteSQLBaselineFile = "internal/quality/testdata/facade_suite_sql_baseline.txt"
	facadeSuiteSQLUpdateEnv    = "UPDATE_FACADE_SUITE_SQL_BASELINE"
)

var qualifiedTableClauseRe = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+(?:ONLY\s+)?(?:"?[a-z_][a-z0-9_]*"?\.)?"?([a-z_][a-z0-9_]*)"?`)

func TestSuiteBoundaries_FacadeAndPlatformReachSuitesThroughModules(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	owners, err := ownership.Build(pluginkit.All())
	if err != nil {
		t.Fatalf("table ownership: %v", err)
	}
	featureTable := map[string]suites.SuiteID{}
	for table, owner := range owners {
		if owner.Suite != suites.SuiteKernel {
			featureTable[strings.ToLower(table)] = owner.Suite
		}
	}

	root := erpBackendRoot(t)
	fset := token.NewFileSet()
	found := map[string]bool{}
	for _, area := range []string{"erp", "internal/platform"} {
		err := filepath.WalkDir(filepath.Join(root, area), func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(root, filepath.Dir(path))
			unit := filepath.ToSlash(rel)
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				for _, m := range qualifiedTableClauseRe.FindAllStringSubmatch(text, -1) {
					if suite, ok := featureTable[strings.ToLower(m[1])]; ok {
						found[unit+"\t"+string(suite)+"."+strings.ToLower(m[1])] = true
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", area, err)
		}
	}

	baselinePath := filepath.Join(root, filepath.FromSlash(facadeSuiteSQLBaselineFile))
	baseline := map[string]bool{}
	f, err := os.Open(baselinePath)
	switch {
	case os.IsNotExist(err):
		writeFacadeSuiteSQLBaseline(t, baselinePath, found)
		t.Fatalf("wrote %s with %d pairs; review and commit it", facadeSuiteSQLBaselineFile, len(found))
	case err != nil:
		t.Fatal(err)
	default:
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			if line := strings.TrimSpace(scanner.Text()); line != "" && !strings.HasPrefix(line, "#") {
				baseline[line] = true
			}
		}
		f.Close()
	}
	if os.Getenv(facadeSuiteSQLUpdateEnv) == "1" {
		for pair := range baseline {
			if !found[pair] {
				delete(baseline, pair)
			}
		}
		writeFacadeSuiteSQLBaseline(t, baselinePath, baseline)
	}
	var problems []string
	for pair := range found {
		if !baseline[pair] {
			unit, table, _ := strings.Cut(pair, "\t")
			problems = append(problems, unit+" names "+table+" in SQL: call that suite's module service instead")
		}
	}
	for pair := range baseline {
		if !found[pair] {
			problems = append(problems, strings.ReplaceAll(pair, "\t", " -> ")+" no longer happens: delete it from "+facadeSuiteSQLBaselineFile+" (or rerun with "+facadeSuiteSQLUpdateEnv+"=1)")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

func writeFacadeSuiteSQLBaseline(t *testing.T, path string, pairs map[string]bool) {
	t.Helper()
	lines := make([]string, 0, len(pairs))
	for pair := range pairs {
		lines = append(lines, pair)
	}
	sort.Strings(lines)
	body := "# erp/ and internal/platform packages that name a feature-suite table in SQL (\"<dir>\\t<suite>.<table>\").\n" +
		"# Shrink-only: route the access through the suite's module service and delete the line.\n" +
		strings.Join(lines, "\n") + "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
