package logic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

func changesAsJSON(t *testing.T, changes []plogic.FieldChange) string {
	t.Helper()
	raw, err := json.Marshal(changes)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The steps of a graph hand their work on in different ways: in the context, as
// a result, or as the answer of a table beside the context it was given.
func TestStepChanges_SaysWhatAStepMadeOfWhatItWasGiven(t *testing.T) {
	context := map[string]any{"base_price": 10.0, "quantity": 3.0}
	for name, tc := range map[string]struct {
		stepType    string
		given, made map[string]any
		want        string
	}{
		"a step that goes on": {
			"pricing-apply-price-list", map[string]any{"context": context},
			map[string]any{"context": map[string]any{"base_price": 8.0, "quantity": 3.0, "price_source": "price_list:Wholesale"}},
			`[{"field":"base_price","before":10,"after":8},{"field":"price_source","after":"price_list:Wholesale"}]`,
		},
		"a step that answers": {
			"pricing-min-price-guard", map[string]any{"context": context},
			map[string]any{"result": map[string]any{"final_price": 10.0, "quantity": 3}},
			`[{"field":"final_price","after":10}]`,
		},
		"a step that changes nothing": {
			"pricing-resolve-variant", map[string]any{"context": context}, map[string]any{"context": context}, `null`,
		},
		"what is only taken in":    {"logic-input", nil, map[string]any{"payload": context}, `null`},
		"what is only handed over": {"logic-output", map[string]any{"result": context}, map[string]any{"result": map[string]any{"x": 1}}, `null`},
	} {
		if got := changesAsJSON(t, StepChanges(tc.stepType, tc.given, tc.made)); got != tc.want {
			t.Errorf("%s: changed %s, want %s", name, got, tc.want)
		}
	}
}

func TestStepChanges_KeepSecretsOut(t *testing.T) {
	const token = "sk_live_abcdefghijklmnop"
	changes := StepChanges("cel-expression", map[string]any{"context": map[string]any{"api_key": "old-" + token}}, map[string]any{"context": map[string]any{
		"api_key": token, "supplier": map[string]any{"password": "hunter2"}, "note": "header Bearer " + token,
	}})
	raw := changesAsJSON(t, changes)
	for _, secret := range []string{token, "hunter2"} {
		if strings.Contains(raw, secret) {
			t.Errorf("a secret is shown: %s", raw)
		}
	}
	if len(changes) != 3 || !strings.Contains(raw, redact.Placeholder) {
		t.Errorf("changes = %s, want each field named without its secret", raw)
	}

	explained, err := plogic.NewZen().ExplainPath(constantJDM(t, map[string]string{"secret": `"` + token + `"`, "tier": `"gold"`}), map[string]any{"amount": 5.0})
	if err != nil {
		t.Fatal(err)
	}
	path, err := json.Marshal(DecisionPath(explained.Trace))
	if err != nil || strings.Contains(string(path), token) || !strings.Contains(string(path), `{"field":"tier","after":"gold"}`) {
		t.Errorf("the path shows %s (%v), want the tier and no secret", path, err)
	}
}

func TestHandedTo_CollectsWhatTheStepsBeforeHandOn(t *testing.T) {
	edges := []wftypes.Edge{
		edge("base", "context", "table", "input"), edge("base", "missing", "table", "tableId"), edge("table", "context", "guard", "context"),
	}
	got := handedTo("table", edges, map[string]map[string]any{"base": {"context": map[string]any{"base_price": 10.0}}, "table": {"context": 1}})
	if len(got) != 1 || got["input"] == nil {
		t.Errorf("handed on = %v, want what the step before gave it", got)
	}
}
