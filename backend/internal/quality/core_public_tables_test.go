package quality

// Linear Learn (linear-bits) owns its public tables; backend/db/ownership.yaml
// there names the few that belong to linear-erp. This gate fails when Go SQL here
// names any other core public table, unless the pair is in the shrink-only
// baseline: read core data through its contract instead. It needs the
// linear-bits checkout beside this repository, as the sibling CI provides.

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
)

const (
	corePublicOwner        = "repo:linear-erp"
	corePublicBaselineFile = "internal/quality/testdata/core_public_tables_baseline.txt"
	corePublicUpdateEnv    = "UPDATE_CORE_PUBLIC_TABLES_BASELINE"
)

var (
	corePublicCreateRe = regexp.MustCompile(`(?i)create\s+(?:unlogged\s+)?table\s+(?:if\s+not\s+exists\s+)?(?:"?([a-z_][a-z0-9_]*)"?\.)?"?([a-z_][a-z0-9_]*)"?`)
	corePublicRefRe    = regexp.MustCompile(`(?i)\b(identity|platform|billing|learn|jobs|collab|video)\.([a-z_][a-z0-9_]*)\b`)
)

func TestSQLNamesOnlyOwnCorePublicTables(t *testing.T) {
	backendRoot := filepath.Join("..", "..")
	coreBackend := filepath.Join(backendRoot, "..", "..", "linear-bits", "backend")
	ownershipPath := filepath.Join(coreBackend, "db", "ownership.yaml")
	ownership, err := os.ReadFile(ownershipPath)
	if err != nil {
		t.Skipf("linear-bits checkout not beside this repository (%v)", err)
	}

	coreTables := map[string]bool{}
	migrations, _ := filepath.Glob(filepath.Join(coreBackend, "db", "migrations", "*", "*.sql"))
	for _, file := range migrations {
		if strings.HasPrefix(filepath.Base(filepath.Dir(file)), "erp") {
			continue
		}
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range corePublicCreateRe.FindAllStringSubmatch(string(body), -1) {
			schema := strings.ToLower(m[1])
			if schema == "" || schema == "erp" || schema == "public" {
				continue
			}
			coreTables[schema+"."+strings.ToLower(m[2])] = true
		}
	}
	if len(coreTables) == 0 {
		t.Fatalf("read no host schema tables from %s", coreBackend)
	}

	// Tables listed under this repository in the owners section.
	owned := map[string]bool{}
	inOwner := false
	for _, line := range strings.Split(string(ownership), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.HasSuffix(trimmed, ":"):
			inOwner = strings.TrimSuffix(trimmed, ":") == corePublicOwner
		case inOwner && strings.HasPrefix(trimmed, "- "):
			name, _, _ := strings.Cut(strings.TrimPrefix(trimmed, "- "), " ")
			owned[strings.ToLower(name)] = true
		}
	}

	violations := map[string]bool{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(backendRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || name == "vendor" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(backendRoot, filepath.Dir(path))
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, m := range corePublicRefRe.FindAllStringSubmatch(text, -1) {
				full := strings.ToLower(m[1] + "." + m[2])
				if coreTables[full] && !owned[full] {
					violations[filepath.ToSlash(rel)+"\t"+full] = true
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	baselinePath := filepath.Join(backendRoot, filepath.FromSlash(corePublicBaselineFile))
	baseline := map[string]bool{}
	f, err := os.Open(baselinePath)
	switch {
	case os.IsNotExist(err):
		writeCorePublicBaseline(t, baselinePath, violations)
		t.Fatalf("wrote %s with %d pairs; review and commit it", corePublicBaselineFile, len(violations))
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
	if os.Getenv(corePublicUpdateEnv) == "1" {
		for pair := range baseline {
			if !violations[pair] {
				delete(baseline, pair)
			}
		}
		writeCorePublicBaseline(t, baselinePath, baseline)
	}
	var problems []string
	for pair := range violations {
		if !baseline[pair] {
			pkg, table, _ := strings.Cut(pair, "\t")
			problems = append(problems, pkg+" names "+table+", a Linear Learn table: read it through the core contract")
		}
	}
	for pair := range baseline {
		if !violations[pair] {
			problems = append(problems, strings.ReplaceAll(pair, "\t", " -> ")+" no longer happens: delete it from "+corePublicBaselineFile+" (or rerun with "+corePublicUpdateEnv+"=1)")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
	t.Logf("core public tables: %d baselined pairs", len(baseline))
}

func writeCorePublicBaseline(t *testing.T, path string, pairs map[string]bool) {
	t.Helper()
	lines := make([]string, 0, len(pairs))
	for pair := range pairs {
		lines = append(lines, pair)
	}
	sort.Strings(lines)
	body := "# Packages that name a Linear Learn public table, as \"<package dir>\\tpublic.<table>\".\n" +
		"# Shrink-only: move a read behind the core contract and delete its line; never add one.\n" +
		strings.Join(lines, "\n") + "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
