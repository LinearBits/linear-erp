package app

// TestBlankImportCoverage verifies that every module directory under
// internal/modules that declares a pluginkit.RegisterModule call in its root
// package is covered by a blank import (or a named root-package import)
// somewhere in the app/ directory — either in module.go or wiring_modules.go —
// or transitively via the generated allimports aggregator.
//
// WHEN YOU ADD A NEW MODULE
//
//  1. Create internal/modules/<name>/plugin.go (or module.go) with:
//     func init() { pluginkit.RegisterModule(manifest, factory) }
//  2. Regenerate allimports: make generate-modules (from backend/)
//     OR add a blank import in module.go for modules excluded from allimports
//     (currently only "test").
//  3. Run this test: go test ./internal/platform/app/ -run TestBlankImportCoverage

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

const modulesRelPath = "../../modules"
const suitesRelPath = "../../suites"
const appDirRelPath = "."

var importFiles = []string{
	"module.go",
	"wiring_modules.go",
}

const moduleImportPrefix = `"github.com/LinearBits/linear-erp/internal/modules/`

var reRegister = regexp.MustCompile(`\bpluginkit\.RegisterModule\b`)
var reRootImport = regexp.MustCompile(`"github.com/LinearBits/linear-erp/internal/modules/([^/"]+)"`)
var reProfileImport = regexp.MustCompile(`"github\.com/LinearBits/linear-erp/internal/suites/profile"`)

var skippedModules = map[string]bool{
	"_template":  true,
	"allimports": true,
}

func TestBlankImportCoverage(t *testing.T) {
	appDir, err := filepath.Abs(appDirRelPath)
	if err != nil {
		t.Fatalf("resolve app dir: %v", err)
	}

	modulesDir, err := filepath.Abs(filepath.Join(appDir, modulesRelPath))
	if err != nil {
		t.Fatalf("resolve modules dir: %v", err)
	}
	suitesDir, err := filepath.Abs(filepath.Join(appDir, suitesRelPath))
	if err != nil {
		t.Fatalf("resolve suites dir: %v", err)
	}

	needsImport, err := modulesWithRootRegister(modulesDir)
	if err != nil {
		t.Fatalf("scan modules dir: %v", err)
	}
	if len(needsImport) == 0 {
		t.Fatal("found no modules with pluginkit.RegisterModule — scanner is broken")
	}

	covered, err := rootImportsCovered(appDir, importFiles)
	if err != nil {
		t.Fatalf("scan import files: %v", err)
	}

	if covered["allimports"] {
		aggPath := filepath.Join(modulesDir, "allimports", "allimports.go")
		aggMods, err := rootImportsFromFile(aggPath)
		if err != nil {
			t.Fatalf("scan allimports.go: %v", err)
		}
		for mod := range aggMods {
			covered[mod] = true
		}
	}

	if importsProfile, err := importFilesReferenceProfile(appDir, importFiles); err != nil {
		t.Fatalf("scan profile import: %v", err)
	} else if importsProfile {
		for _, suiteID := range profile.ActiveSuites() {
			regPath := filepath.Join(suitesDir, string(suiteID), "register.go")
			suiteMods, err := rootImportsFromFile(regPath)
			if err != nil {
				t.Fatalf("scan %s: %v", regPath, err)
			}
			for mod := range suiteMods {
				covered[mod] = true
			}
		}
	}

	var missing []string
	for mod := range needsImport {
		if suiteID, ok := suites.SuiteForModule(mod); !ok {
			missing = append(missing, mod)
			continue
		} else if profile.HasSuite(suiteID) && !covered[mod] {
			missing = append(missing, mod)
		}
	}

	if len(missing) == 0 {
		t.Logf("all active suite modules (%d modules scanned) have a root-package import", len(needsImport))
		return
	}

	t.Errorf(
		"%d module(s) call pluginkit.RegisterModule in their root package but have no blank (or named) root import in %v (or via allimports):\n",
		len(missing), importFiles,
	)
	for _, mod := range missing {
		t.Errorf(
			"  MISSING: regenerate allimports or add   _ %q   to module.go\n"+
				"           without it, the plugin manifest is never registered and\n"+
				"           the module is completely invisible at runtime",
			moduleImportPrefix[:len(moduleImportPrefix)-1]+mod+`"`,
		)
	}
}

func modulesWithRootRegister(modulesDir string) (map[string]bool, error) {
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		return nil, err
	}

	result := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if skippedModules[name] {
			continue
		}
		rootDir := filepath.Join(modulesDir, name)
		hasRegister, err := dirHasRootRegister(rootDir)
		if err != nil {
			return nil, err
		}
		if hasRegister {
			result[name] = true
		}
	}
	return result, nil
}

func dirHasRootRegister(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		found, err := fileContainsPattern(path, reRegister)
		if err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	return false, nil
}

func rootImportsCovered(appDir string, files []string) (map[string]bool, error) {
	covered := make(map[string]bool)
	for _, filename := range files {
		path := filepath.Join(appDir, filename)
		mods, err := rootImportsFromFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for mod := range mods {
			covered[mod] = true
		}
	}
	return covered, nil
}

func rootImportsFromFile(path string) (map[string]bool, error) {
	covered := make(map[string]bool)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		m := reRootImport.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		modName := m[1]
		suffix := extractImportSuffix(line, modName)
		if strings.Contains(suffix, "/") {
			continue
		}
		covered[modName] = true
	}
	return covered, scanner.Err()
}

func extractImportSuffix(line, modName string) string {
	marker := moduleImportPrefix + modName
	idx := strings.Index(line, marker)
	if idx < 0 {
		return ""
	}
	return line[idx+len(marker):]
}

func fileContainsPattern(path string, re *regexp.Regexp) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if re.MatchString(scanner.Text()) {
			return true, nil
		}
	}
	return false, scanner.Err()
}

func importFilesReferenceProfile(appDir string, files []string) (bool, error) {
	for _, filename := range files {
		ok, err := fileContainsPattern(filepath.Join(appDir, filename), reProfileImport)
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
