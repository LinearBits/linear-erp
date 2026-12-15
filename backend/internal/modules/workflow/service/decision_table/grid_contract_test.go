package decision_table

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// The Logic Studio's grid editor stores a table as a document of this shape
// (web/modules/automation/workflow/decision-table/jdm.ts): a request node, one
// decision table node and a response node, each cell an expression of the
// rule engine. The editor's own test (jdm.test.ts) holds the same document and
// the same scenarios; the tests here pin what its codec relies on.
const gridAuthoredJDM = `{
  "nodes": [
    {"id": "request", "type": "inputNode", "name": "Request", "position": {"x": 120, "y": 48}},
    {"id": "table", "type": "decisionTableNode", "name": "Return policy", "position": {"x": 120, "y": 228}, "content": {
      "hitPolicy": "first",
      "inputs": [
        {"id": "in_1", "name": "sale_age_days", "field": "sale_age_days", "type": "expression"},
        {"id": "in_2", "name": "condition", "field": "condition", "type": "expression"},
        {"id": "in_3", "name": "customer.tier", "field": "customer.tier", "type": "expression"}
      ],
      "outputs": [
        {"id": "out_1", "name": "allowed", "field": "allowed", "type": "expression"},
        {"id": "out_2", "name": "fee.pct", "field": "fee.pct", "type": "expression"},
        {"id": "out_3", "name": "note", "field": "note", "type": "expression"}
      ],
      "rules": [
        {"_id": "r1", "_description": "Outside the window", "in_1": "> 30", "in_2": "", "in_3": "", "out_1": "false", "out_2": "", "out_3": "\"Too late\""},
        {"_id": "r2", "_description": "Opened box", "in_1": "<= 30", "in_2": "in [\"opened\", \"used, worn\"]", "in_3": "!= \"gold\"", "out_1": "true", "out_2": "10", "out_3": "'say \"hi\"'"},
        {"_id": "r3", "in_1": "", "in_2": "contains($, \"PRO\")", "in_3": "== \"15\"", "out_1": "true", "out_2": "0", "out_3": "\"\""},
        {"_id": "r4", "in_1": "", "in_2": "", "in_3": "", "out_1": "true", "out_2": "2.5", "out_3": "\"it's fine\""}
      ]
    }},
    {"id": "response", "type": "outputNode", "name": "Response", "position": {"x": 120, "y": 408}}
  ],
  "edges": [
    {"id": "request-table", "sourceId": "request", "targetId": "table", "type": "edge"},
    {"id": "table-response", "sourceId": "table", "targetId": "response", "type": "edge"}
  ]
}`

func evaluateJSON(t *testing.T, jdm []byte, input string) map[string]any {
	t.Helper()
	var in map[string]any
	if err := json.Unmarshal([]byte(input), &in); err != nil {
		t.Fatalf("input %s: %v", input, err)
	}
	out, err := plogic.NewZen().Evaluate(jdm, in)
	if err != nil {
		t.Fatalf("evaluate %s: %v", input, err)
	}
	// Through JSON, so numbers compare as the caller of the API reads them.
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("result of %s: %v", input, err)
	}
	var plain map[string]any
	if err := json.Unmarshal(raw, &plain); err != nil {
		t.Fatalf("result of %s: %v", input, err)
	}
	return plain
}

// A table built in the grid is stored as the user built it, also for a rule
// that has a platform table of its own.
func TestGridAuthoredTable_IsStoredAsBuilt(t *testing.T) {
	stored, err := prepareDecisionTableContent("pos.return.policy", json.RawMessage(gridAuthoredJDM))
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if string(stored) != gridAuthoredJDM {
		t.Fatalf("stored another document than the one sent:\n%s", stored)
	}
	issues := LintTable(stored, LintContract{SingleResult: true, DecisionFields: []string{"allowed"}})
	if len(issues) != 0 {
		t.Fatalf("lint = %v, want the table read with nothing to report", issues)
	}
}

func TestGridAuthoredTable_AnswersItsScenarios(t *testing.T) {
	opened := map[string]any{"allowed": true, "fee": map[string]any{"pct": 10.0}, "note": `say "hi"`}
	fallback := map[string]any{"allowed": true, "fee": map[string]any{"pct": 2.5}, "note": "it's fine"}
	cases := []struct {
		input string
		want  map[string]any
	}{
		{`{"sale_age_days": 45, "condition": "opened", "customer": {"tier": "gold"}}`, map[string]any{"allowed": false, "note": "Too late"}},
		{`{"sale_age_days": 10, "condition": "used, worn", "customer": {"tier": "silver"}}`, opened},
		{`{"sale_age_days": 10, "condition": "opened"}`, opened},
		{`{"sale_age_days": 10, "condition": "PRO-1", "customer": {"tier": "15"}}`, map[string]any{"allowed": true, "fee": map[string]any{"pct": 0.0}, "note": ""}},
		{`{"sale_age_days": 10, "condition": "PRO-1", "customer": {"tier": 15}}`, fallback},
		{`{"sale_age_days": "45", "condition": "new"}`, fallback},
		{`{"sale_age_days": 10, "condition": "Opened", "customer": {"tier": "silver"}}`, fallback},
	}
	for _, tc := range cases {
		if got := evaluateJSON(t, []byte(gridAuthoredJDM), tc.input); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s = %v, want %v", tc.input, got, tc.want)
		}
	}
}

// oneColumnJDM is a grid-shaped table of one input column and one output
// column, whose first row holds the cell and whose last row matches anything.
func oneColumnJDM(t *testing.T, hitPolicy, field, cell string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(gridAuthoredJDM), &doc); err != nil {
		t.Fatal(err)
	}
	table := doc["nodes"].([]any)[1].(map[string]any)
	table["content"] = map[string]any{
		"hitPolicy": hitPolicy,
		"inputs":    []any{map[string]any{"id": "in_1", "name": field, "field": field, "type": "expression"}},
		"outputs":   []any{map[string]any{"id": "out_1", "name": "hit", "field": "hit", "type": "expression"}},
		"rules": []any{
			map[string]any{"_id": "rule_1", "in_1": cell, "out_1": "true"},
			map[string]any{"_id": "rule_2", "in_1": "", "out_1": "false"},
		},
	}
	jdm, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return jdm
}

// The cells the grid writes mean what the grid shows: values compare exactly,
// text has no escapes, ordering is for numbers, a missing field is null.
func TestRuleEngine_ReadsTheCellsTheGridWrites(t *testing.T) {
	cases := []struct {
		cell  string
		input string
		hit   bool
	}{
		{`== "gold"`, `{"x": "gold"}`, true},
		{`== "gold"`, `{"x": "Gold"}`, false},
		{`== 15`, `{"x": 15}`, true},
		{`== 15`, `{"x": "15"}`, false},
		{`== "15"`, `{"x": "15"}`, true},
		{`== "15"`, `{"x": 15}`, false},
		{`== true`, `{"x": "true"}`, false},
		{`== ""`, `{"x": ""}`, true},
		{`== ""`, `{}`, false},
		{`== null`, `{}`, true},
		{`!= "gold"`, `{}`, true},
		{`!= 5`, `{"x": "5"}`, true},
		{`== "it's"`, `{"x": "it's"}`, true},
		{`== 'say "hi"'`, `{"x": "say \"hi\""}`, true},
		{"== `it's \"ok\"`", `{"x": "it's \"ok\""}`, true},
		{`== "a\b"`, `{"x": "a\\b"}`, true},
		{`== "\"`, `{"x": "\\"}`, true},
		{`>= 100`, `{"x": 150}`, true},
		{`>= 100`, `{"x": "150"}`, false},
		{`>= 100`, `{}`, false},
		{`< 0`, `{"x": -2.5}`, true},
		{`in ["us", "a, b", 3]`, `{"x": "a, b"}`, true},
		{`in ["us", "a, b", 3]`, `{"x": 3}`, true},
		{`in ["us", "a, b", 3]`, `{"x": "US"}`, false},
		{`contains($, "PRO")`, `{"x": "WIDGET-PRO"}`, true},
		{`contains($, "pro")`, `{"x": "WIDGET-PRO"}`, false},
		{`contains($, "PRO")`, `{"x": ["PRO", "XL"]}`, true},
		{`contains($, "PRO")`, `{"x": ["PROMO"]}`, false},
		{`contains($, "PRO")`, `{"x": 12}`, false},
		// A number of the fifteen digits the grid allows is compared exactly.
		{`== 123456789012345`, `{"x": 123456789012345}`, true},
		{`>= 99999999.9999999`, `{"x": 99999999.9999999}`, true},
		// A formula cell is stored as typed and read by the engine.
		{`> limit`, `{"x": 5, "limit": 3}`, true},
		{`> limit`, `{"x": 5, "limit": 8}`, false},
		{`$ > 10 and $ < 20`, `{"x": 15}`, true},
		// The forms the grid reads but does not write.
		{`true`, `{"x": false}`, false},
		{`"gold"`, `{"x": "gold"}`, true},
		{`"a", "b"`, `{"x": "b"}`, true},
	}
	for _, tc := range cases {
		jdm := oneColumnJDM(t, "first", "x", tc.cell)
		if err := ValidateJDM(jdm); err != nil {
			t.Errorf("%s: %v", tc.cell, err)
			continue
		}
		if got := evaluateJSON(t, jdm, tc.input)["hit"]; got != tc.hit {
			t.Errorf("%s with %s: hit = %v, want %v", tc.cell, tc.input, got, tc.hit)
		}
	}
}

// Why the grid refuses a number cell of more than fifteen digits: the engine
// takes the document, and the row then never matches, with no error.
func TestRuleEngine_LongNumberCellNeverMatches(t *testing.T) {
	cases := []struct{ cell, input string }{
		{`== 12345678901234567890`, `{"x": 12345678901234567890}`},
		{`<= 123456789012345678901234567890123`, `{"x": 5}`},
		{`!= 123456789012345678901234567890123`, `{"x": 5}`},
	}
	for _, tc := range cases {
		jdm := oneColumnJDM(t, "first", "x", tc.cell)
		if err := ValidateJDM(jdm); err != nil {
			t.Errorf("%s: refused (%v); the grid's own check is then no longer the only one", tc.cell, err)
			continue
		}
		if got := evaluateJSON(t, jdm, tc.input)["hit"]; got != false {
			t.Errorf("%s with %s: hit = %v, want the row passed over", tc.cell, tc.input, got)
		}
	}
}

// The engine has two hit policies, the two the grid offers.
func TestRuleEngine_HitPolicies(t *testing.T) {
	for _, policy := range []string{"unique", "priority"} {
		if err := ValidateJDM(oneColumnJDM(t, policy, "x", "")); err == nil {
			t.Errorf("hit policy %q was accepted", policy)
		}
	}
	got := evaluateJSON(t, oneColumnJDM(t, "collect", "x", "> 1"), `{"x": 2}`)
	want := map[string]any{"result": []any{map[string]any{"hit": true}, map[string]any{"hit": false}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collect = %v, want %v", got, want)
	}
}

// A column's field is an expression to the engine, which is why the grid
// takes only plain field names: another name is computed, or matches nothing.
func TestRuleEngine_ColumnFieldIsAnExpression(t *testing.T) {
	cases := []struct {
		field string
		input string
		hit   bool
	}{
		{"order.total", `{"order": {"total": 1}}`, true},
		{"a-b", `{"a-b": 7, "a": 3, "b": 2}`, true},
		{"in", `{"in": 1}`, false},
		{"1st", `{"1st": 1}`, false},
	}
	for _, tc := range cases {
		got := evaluateJSON(t, oneColumnJDM(t, "first", tc.field, "== 1"), tc.input)["hit"]
		if got != tc.hit {
			t.Errorf("column %q with %s: hit = %v, want %v", tc.field, tc.input, got, tc.hit)
		}
	}
	if fmt.Sprint(evaluateJSON(t, oneColumnJDM(t, "first", "x", ""), `{}`)) != "map[hit:true]" {
		t.Error("an empty condition did not match a missing field")
	}
}
