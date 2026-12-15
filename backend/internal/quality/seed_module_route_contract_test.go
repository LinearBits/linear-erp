package quality

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type seededModule struct {
	Code  string `json:"code"`
	Pages []struct {
		Path string `json:"path"`
	} `json:"pages"`
}

var generatedRouteKeyPattern = regexp.MustCompile(`(?m)^\s*(?:"((?:\\.|[^"\\])+)"|([A-Za-z0-9_]+))\s*:\s*\{\s*path\s*:`)

func TestDevelopmentModuleSeedPagesExistInFrontendRouteRegistry(t *testing.T) {
	modulesRaw, err := os.ReadFile(developmentModuleSeedPath(t))
	if err != nil {
		t.Fatalf("read development module seed: %v", err)
	}

	var modules []seededModule
	if err := json.Unmarshal(modulesRaw, &modules); err != nil {
		t.Fatalf("parse development module seed: %v", err)
	}
	if len(modules) == 0 {
		t.Fatal("development module seed has no modules")
	}

	routeKeys := parseGeneratedRouteKeys(t, erpReadFileOrSkip(
		t,
		"packages", "erp-shared", "apps", "tenants", "src", "routePaths.generated.ts",
	))

	var invalidPaths []string
	var missingRoutes []string
	for _, module := range modules {
		for _, page := range module.Pages {
			path := page.Path
			if path == "" || path != strings.TrimSpace(path) || strings.ContainsAny(path, "/?#") {
				invalidPaths = append(invalidPaths, module.Code+":"+strconv.Quote(path))
				continue
			}
			if _, ok := routeKeys[path]; !ok {
				missingRoutes = append(missingRoutes, module.Code+":"+path)
			}
		}
	}

	sort.Strings(invalidPaths)
	sort.Strings(missingRoutes)
	if len(invalidPaths) > 0 {
		t.Errorf("seed page paths must be bare route keys without slash, query, or hash: %s", strings.Join(invalidPaths, ", "))
	}
	if len(missingRoutes) > 0 {
		t.Errorf("seed page keys missing from frontend routePaths.generated.ts: %s", strings.Join(missingRoutes, ", "))
	}
}

func developmentModuleSeedPath(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "db", "seed", "data", "development", "modules.json")
}

func parseGeneratedRouteKeys(t *testing.T, raw []byte) map[string]struct{} {
	t.Helper()
	matches := generatedRouteKeyPattern.FindAllSubmatch(raw, -1)
	if len(matches) == 0 {
		t.Fatal("frontend routePaths.generated.ts has no ROUTE_PATHS entries")
	}

	keys := make(map[string]struct{}, len(matches))
	for _, match := range matches {
		var key string
		if len(match[1]) > 0 {
			var err error
			key, err = strconv.Unquote(string(match[1]))
			if err != nil {
				t.Fatalf("parse generated route key %s: %v", match[1], err)
			}
		} else {
			key = string(match[2])
		}
		if _, exists := keys[key]; exists {
			t.Fatalf("duplicate generated route key %q", key)
		}
		keys[key] = struct{}{}
	}
	return keys
}
