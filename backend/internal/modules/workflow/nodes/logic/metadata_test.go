package logic_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

// GET /types serves this metadata: every node of the package must describe
// itself completely and list its ports as arrays, never null.
func TestLogicNodeMetadata(t *testing.T) {
	ids := []string{
		"cel-expression", "conditional-fork", "conditional-join",
		"logic-input", "logic-output", "logic-wait-signal", "logic:core.code_js",
		"switch-fork", "switch-join",
	}
	for _, id := range ids {
		nodeType, ok := nodes.Default.Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		if problems := nodeType.Lint(); len(problems) > 0 {
			t.Errorf("%s metadata: %v", id, problems)
		}
		if nodeType.Category == "" {
			t.Errorf("%s has no category", id)
		}
		encoded, err := json.Marshal(nodeType)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if strings.Contains(string(encoded), `"inputs":null`) || strings.Contains(string(encoded), `"outputs":null`) {
			t.Errorf("%s serialises a port list as null: %s", id, encoded)
		}
	}
}
