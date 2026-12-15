package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
)

// updateLogicCatalogFixtureEnv, when set to 1, makes
// TestLogicCatalogContractFixture rewrite the fixture instead of comparing
// with it:
//
//	UPDATE_LOGIC_CATALOG_FIXTURE=1 go test ./logic/catalog/ -run TestLogicCatalogContractFixture
const updateLogicCatalogFixtureEnv = "UPDATE_LOGIC_CATALOG_FIXTURE"

// logicCatalogContractPath is where the tests of the Logic pages read the
// catalog from, relative to the repository root.
const logicCatalogContractPath = "frontend/apps/tenants/src/domains/workflow/support/workflow-logic-templates/lib/__fixtures__/backend-logic-catalog.json"

// logicCatalogContractRule is what the Logic pages repeat of a catalog entry:
// its copy, which they translate by key, the record types it is linked to by
// default, which their link picker has to offer, and the input schema, which
// the editor's test panel builds its sample input from and the API validates
// that input against.
type logicCatalogContractRule struct {
	Key                string          `json:"key"`
	Title              string          `json:"title"`
	Description        string          `json:"description"`
	Module             string          `json:"module"`
	DefaultEntityTypes []string        `json:"defaultEntityTypes"`
	InputSchema        json.RawMessage `json:"inputSchema,omitempty"`
}

func logicCatalogContractFixture() ([]byte, error) {
	rules := make([]logicCatalogContractRule, 0, len(LogicCatalog()))
	for _, entry := range LogicCatalog() {
		entityTypes := DefaultEntityTypesForKey(entry.Key)
		if entityTypes == nil {
			entityTypes = []string{}
		}
		rules = append(rules, logicCatalogContractRule{
			Key:                entry.Key,
			Title:              entry.Title,
			Description:        entry.Description,
			Module:             entry.Module,
			DefaultEntityTypes: entityTypes,
			InputSchema:        entry.InputSchema,
		})
	}
	slices.SortFunc(rules, func(a, b logicCatalogContractRule) int {
		return strings.Compare(a.Key, b.Key)
	})
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Rules []logicCatalogContractRule `json:"rules"`
	}{rules}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// TestLogicCatalogContractFixture keeps the JSON description of the catalog's
// rule copy, default entity links and input schemas in step with the catalog.
// The Logic pages translate the titles and descriptions by rule key, offer the
// linked record types in their picker and generate the test panel's sample
// input from the schema; their tests read the same file, so a rule that is
// added, renamed, linked to a new record type or given a schema the generated
// sample does not satisfy fails a test instead of reaching a user.
func TestLogicCatalogContractFixture(t *testing.T) {
	want, err := logicCatalogContractFixture()
	if err != nil {
		t.Fatalf("encode the logic catalog: %v", err)
	}
	// The repository root is six directories above this package:
	// backend/internal/modules/workflow/logic/catalog.
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "..")
	path := filepath.Join(root, filepath.FromSlash(logicCatalogContractPath))

	if os.Getenv(updateLogicCatalogFixtureEnv) == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create the fixture directory: %v", err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatalf("write the fixture: %v", err)
		}
		t.Logf("wrote %s", logicCatalogContractPath)
		return
	}

	got, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		frontendtest.Check(t, "catalog", map[string]any{"entries": LogicCatalog()})
		return
	}
	if err != nil {
		t.Fatalf("read the fixture: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date with the logic catalog.\nIf the change is intended, regenerate it with %s=1 go test ./logic/catalog/ -run TestLogicCatalogContractFixture and update the rule copy in the frontend translations to match.",
			logicCatalogContractPath, updateLogicCatalogFixtureEnv)
	}
}
