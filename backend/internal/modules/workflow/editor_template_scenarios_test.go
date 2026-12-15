package workflow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// TestEditorTemplateScenarios evaluates the scenarios of the rule editor's
// built-in decision-table starters (frontend/packages/decision-table-editor)
// on the engine rules run on, from the fixture the editor's own test keeps
// in step: every scenario must evaluate and answer what it says it answers.
func TestEditorTemplateScenarios(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "editor_template_scenarios.json"))
	if err != nil {
		t.Fatal(err)
	}
	var starters map[string]struct {
		Document  json.RawMessage `json:"document"`
		Scenarios []struct {
			ID       string         `json:"id"`
			Input    map[string]any `json:"input"`
			Expected map[string]any `json:"expected"`
		} `json:"scenarios"`
	}
	if err := json.Unmarshal(raw, &starters); err != nil {
		t.Fatal(err)
	}
	if len(starters) == 0 {
		t.Fatal("the fixture lists no starters")
	}
	for key, starter := range starters {
		if len(starter.Scenarios) == 0 {
			t.Errorf("%s: no scenarios", key)
		}
		for _, scenario := range starter.Scenarios {
			output, err := plogic.NewZen().Evaluate(starter.Document, scenario.Input)
			if err != nil {
				t.Errorf("%s/%s: %v", key, scenario.ID, err)
				continue
			}
			if err := assertGoldenExpected(scenario.ID, scenario.Expected, output); err != nil {
				t.Errorf("%s: %v", key, err)
			}
		}
	}
}
