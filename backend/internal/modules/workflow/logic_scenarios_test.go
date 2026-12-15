package workflow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	zen "github.com/gorules/zen-go"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// The golden fixtures double as the test panel's named scenarios: every
// catalog key and every built-in variant offers them, each one runs on the
// real engine, and together they reach every row of the platform table.

// updateLogicScenariosEnv, when set to 1, rewrites the studio's copy of the
// scenarios instead of comparing with it:
//
//	UPDATE_LOGIC_SCENARIOS=1 go test . -run TestLogicScenariosFrontendFixture
const updateLogicScenariosEnv = "UPDATE_LOGIC_SCENARIOS"

// logicScenariosFixturePath is where the rule editor reads the scenarios
// from, relative to the repository root.
const logicScenariosFixturePath = "frontend/apps/tenants/src/domains/workflow/support/workflow-logic-editor/data/logic-scenarios.json"

func TestLogicScenarios_EveryCatalogKeyOffersNamedValidScenarios(t *testing.T) {
	for _, entry := range LogicCatalog() {
		fixtures, err := goldenFixturesFor(entry.Key)
		if err != nil {
			t.Fatalf("%s: %v", entry.Key, err)
		}
		if len(fixtures) == 0 {
			t.Errorf("%s: no scenarios", entry.Key)
			continue
		}
		seen := map[string]bool{}
		for _, fx := range fixtures {
			where := entry.Key + "/" + fx.Name
			if fx.Name == "" || seen[fx.Name] {
				t.Errorf("%s: scenario ids must be present and unique", where)
			}
			seen[fx.Name] = true
			if strings.TrimSpace(fx.Label) == "" || strings.TrimSpace(fx.Description) == "" {
				t.Errorf("%s: a scenario needs a label and a description", where)
			}
			if len(fx.Expected) == 0 {
				t.Errorf("%s: a scenario needs an expected outcome", where)
			}
			if len(entry.InputSchema) > 0 {
				raw, _ := json.Marshal(fx.Input)
				if err := plogic.ValidateJSONSchema(entry.InputSchema, raw); err != nil {
					t.Errorf("%s: input does not match the rule's input schema: %v", where, err)
				}
			}
			for variantID := range fx.Templates {
				if !slices.ContainsFunc(logicTemplateVariants, func(v logicTemplateVariant) bool {
					return v.id == variantID && v.logicKey == entry.Key
				}) {
					t.Errorf("%s: %q is not a built-in variant of %s", where, variantID, entry.Key)
				}
			}
		}
	}
}

// TestLogicScenarios_ReachEveryPlatformRow evaluates the scenarios with the
// engine's trace on and requires every row of the platform table to answer
// at least one of them, so a row nobody can try out is noticed.
func TestLogicScenarios_ReachEveryPlatformRow(t *testing.T) {
	for _, entry := range LogicCatalog() {
		bundle := embeddedLogicBundle(entry.Key)
		if len(bundle.Tables) == 0 {
			continue
		}
		fixtures, _ := goldenFixturesFor(entry.Key)
		hit := map[string]bool{}
		for _, fx := range fixtures {
			rules, err := matchedRuleIDs(bundle.Tables[0].Content, enrichLogicTableInput(entry.Key, fx.Input))
			if err != nil {
				t.Fatalf("%s/%s: %v", entry.Key, fx.Name, err)
			}
			for _, id := range rules {
				hit[id] = true
			}
		}
		if os.Getenv("LOGIC_SCENARIOS_DUMP") == "1" {
			t.Logf("%s rows reached: %v", entry.Key, hit)
		}
		for _, id := range tableRuleIDs(t, bundle.Tables[0].Content) {
			if !hit[id] {
				t.Errorf("%s: no scenario reaches row %s", entry.Key, id)
			}
		}
	}
}

// TestLogicScenarios_RunOnEveryVariant runs every scenario of a key on each
// built-in variant of it: none may fail, and a variant's own expected
// outcome must hold.
func TestLogicScenarios_RunOnEveryVariant(t *testing.T) {
	s := newUnitService()
	for _, variant := range logicTemplateVariants {
		bundle, err := embeddedLogicVariantBundle(variant)
		if err != nil {
			t.Fatalf("%s: %v", variant.id, err)
		}
		// A graph-only variant's table nodes evaluate the inherited template table.
		if len(bundle.Tables) == 0 {
			bundle.Tables = embeddedLogicBundle(variant.logicKey).Tables
		}
		fixtures, _ := goldenFixturesFor(variant.logicKey)
		if len(fixtures) == 0 {
			t.Errorf("%s: no scenarios for %s", variant.id, variant.logicKey)
		}
		for _, fx := range fixtures {
			output, err := s.evaluateGoldenFixtureInput(t.Context(), variant.logicKey, bundle, fx.Input)
			if os.Getenv("LOGIC_SCENARIOS_DUMP") == "1" {
				t.Logf("%s %s => %v (err %v)", variant.id, fx.Name, output, err)
			}
			if err != nil {
				t.Errorf("%s/%s: %v", variant.id, fx.Name, err)
				continue
			}
			if want, ok := fx.Templates[variant.id]; ok {
				if err := assertGoldenExpected(fx.Name, want, output); err != nil {
					t.Errorf("%s: %v", variant.id, err)
				}
			}
		}
	}
}

// TestLogicScenariosFrontendFixture keeps the rule editor's copy of the
// scenarios equal to the fixtures.
func TestLogicScenariosFrontendFixture(t *testing.T) {
	want, err := logicScenariosFixture()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workflowRepoRoot(t), logicScenariosFixturePath)
	if os.Getenv(updateLogicScenariosEnv) == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			frontendtest.Check(t, "scenarios", json.RawMessage(want))
			return
		}
		t.Fatalf("read %s: %v (run with %s=1 to write it)", logicScenariosFixturePath, err, updateLogicScenariosEnv)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date: run %s=1 go test . -run TestLogicScenariosFrontendFixture", logicScenariosFixturePath, updateLogicScenariosEnv)
	}
}

type logicScenarioExport struct {
	ID          string                    `json:"id"`
	Label       string                    `json:"label"`
	Description string                    `json:"description"`
	Input       map[string]any            `json:"input"`
	Expected    map[string]any            `json:"expected"`
	Templates   map[string]map[string]any `json:"templates,omitempty"`
}

func logicScenariosFixture() ([]byte, error) {
	keys := make([]string, 0)
	for _, entry := range LogicCatalog() {
		keys = append(keys, entry.Key)
	}
	sort.Strings(keys)
	out := make(map[string][]logicScenarioExport, len(keys))
	for _, key := range keys {
		fixtures, err := goldenFixturesFor(key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		for _, fx := range fixtures {
			out[key] = append(out[key], logicScenarioExport{
				ID: fx.Name, Label: fx.Label, Description: fx.Description,
				Input: fx.Input, Expected: fx.Expected, Templates: fx.Templates,
			})
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func workflowRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

// matchedRuleIDs evaluates a decision document with the trace on and returns
// the ids of the table rows that answered.
func matchedRuleIDs(jdm []byte, input map[string]any) ([]string, error) {
	engine := zen.NewEngine(zen.EngineConfig{})
	defer engine.Dispose()
	decision, err := engine.CreateDecision(jdm)
	if err != nil {
		return nil, err
	}
	defer decision.Dispose()
	result, err := decision.EvaluateWithOpts(input, zen.EvaluationOptions{Trace: true, MaxDepth: 5})
	if err != nil {
		return nil, err
	}
	var trace map[string]struct {
		TraceData json.RawMessage `json:"traceData"`
	}
	if err := json.Unmarshal(*result.Trace, &trace); err != nil {
		return nil, err
	}
	var ids []string
	for _, node := range trace {
		var data struct {
			Rule map[string]any `json:"rule"`
		}
		if json.Unmarshal(node.TraceData, &data) == nil {
			if id, ok := data.Rule["_id"].(string); ok {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

func tableRuleIDs(t *testing.T, jdm []byte) []string {
	t.Helper()
	var doc struct {
		Nodes []struct {
			Type    string `json:"type"`
			Content struct {
				Rules []map[string]any `json:"rules"`
			} `json:"content"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(jdm, &doc); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, node := range doc.Nodes {
		if node.Type != "decisionTableNode" {
			continue
		}
		for _, rule := range node.Content.Rules {
			if id, ok := rule["_id"].(string); ok {
				ids = append(ids, id)
			}
		}
	}
	return ids
}
