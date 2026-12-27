package decision_table

import (
	"encoding/json"
	"fmt"
	"testing"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

type lintColumn struct{ id, field string }

// lintJDM builds a one-table JDM document.
func lintJDM(t *testing.T, hitPolicy string, inputs, outputs []lintColumn, rules []map[string]any) []byte {
	t.Helper()
	columns := func(cols []lintColumn) []map[string]any {
		out := make([]map[string]any, len(cols))
		for i, col := range cols {
			out[i] = map[string]any{"id": col.id, "field": col.field, "name": col.field, "type": "expression"}
		}
		return out
	}
	doc := map[string]any{
		"nodes": []map[string]any{{
			"id": "n1", "type": "decisionTableNode", "name": "Rules",
			"content": map[string]any{
				"hitPolicy": hitPolicy, "inputs": columns(inputs), "outputs": columns(outputs), "rules": rules,
			},
		}},
		"edges": []any{},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func lintCodes(issues []LintIssue) map[string][]int {
	out := map[string][]int{}
	for _, issue := range issues {
		out[issue.Code] = append(out[issue.Code], issue.Row)
	}
	return out
}

var (
	ageIn  = []lintColumn{{"inAge", "age"}}
	catOut = []lintColumn{{"outCat", "category"}}
)

func TestLintTable_UnreachableRowsFollowTheHitPolicy(t *testing.T) {
	sameInputs := []map[string]any{
		{"inAge": "> 18", "outCat": `"adult"`},
		{"inAge": "> 18", "outCat": `"senior"`},
	}
	tests := []struct {
		name      string
		hitPolicy string
		rules     []map[string]any
		wantRows  []int
	}{
		{name: "first: a repeated condition shadows the later row", hitPolicy: "first", rules: sameInputs, wantRows: []int{2}},
		{name: "collect: both rows contribute", hitPolicy: "collect", rules: sameInputs},
		{name: "first: rows behind a catch-all never match", hitPolicy: "first", rules: []map[string]any{
			{"inAge": "", "outCat": `"any"`},
			{"inAge": "> 18", "outCat": `"adult"`},
			{"inAge": "<= 18", "outCat": `"minor"`},
		}, wantRows: []int{2, 3}},
		{name: "first: distinct conditions are reachable", hitPolicy: "first", rules: []map[string]any{
			{"inAge": "> 18", "outCat": `"adult"`},
			{"inAge": "<= 18", "outCat": `"minor"`},
			{"inAge": "", "outCat": `"unknown"`},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := lintCodes(LintTable(lintJDM(t, tt.hitPolicy, ageIn, catOut, tt.rules), LintContract{}))[LintUnreachableRow]
			if len(got) != len(tt.wantRows) {
				t.Fatalf("unreachable rows = %v, want %v", got, tt.wantRows)
			}
			for i := range got {
				if got[i] != tt.wantRows[i] {
					t.Fatalf("unreachable rows = %v, want %v", got, tt.wantRows)
				}
			}
		})
	}
}

func TestLintTable_SingleResultContract(t *testing.T) {
	contract := LintContract{SingleResult: true}
	noCatchAll := []map[string]any{
		{"inAge": "> 18", "outCat": `"adult"`},
		{"inAge": "<= 18", "outCat": `"minor"`},
	}

	got := lintCodes(LintTable(lintJDM(t, "first", ageIn, catOut, noCatchAll), contract))
	if len(got[LintNoCatchAllRow]) != 1 {
		t.Fatalf("a first-hit table without a catch-all row must be reported, got %v", got)
	}

	issues := LintTable(lintJDM(t, "collect", ageIn, catOut, noCatchAll), contract)
	if len(issues) != 1 || issues[0].Code != LintCollectHitPolicy || issues[0].Severity != SeverityError {
		t.Fatalf("collect on a single-result rule must be the one blocking finding, got %+v", issues)
	}

	if issues := LintTable(lintJDM(t, "collect", ageIn, catOut, noCatchAll), LintContract{}); len(issues) != 0 {
		t.Fatalf("collect is valid when the rule accepts a list, got %+v", issues)
	}
}

func TestLintTable_GuardDecisionField(t *testing.T) {
	contract := LintContract{SingleResult: true, DecisionFields: []string{"approved"}}
	in := []lintColumn{{"inTotal", "order_total"}}

	missingColumn := lintJDM(t, "first", in, []lintColumn{{"outReason", "rejection_reason"}}, []map[string]any{
		{"inTotal": "", "outReason": `""`},
	})
	issues := LintTable(missingColumn, contract)
	if len(issues) != 1 || issues[0].Code != LintMissingDecision || issues[0].Severity != SeverityError {
		t.Fatalf("a guard table without its decision column must block publish, got %+v", issues)
	}

	blankCell := lintJDM(t, "first", in, []lintColumn{{"outApproved", "approved"}}, []map[string]any{
		{"inTotal": "> 100", "outApproved": ""},
		{"inTotal": "", "outApproved": "true"},
	})
	got := lintCodes(LintTable(blankCell, contract))
	if rows := got[LintRowWithoutDecision]; len(rows) != 1 || rows[0] != 1 {
		t.Fatalf("the row that leaves the decision blank must be reported, got %v", got)
	}
}

func TestLintTable_ColumnsOutsideTheSchemas(t *testing.T) {
	jdm := lintJDM(t, "first",
		[]lintColumn{{"inA", "order_total"}, {"inB", "customer.tier"}, {"inC", "typo_field"}, {"inD", "len(items) > 0"}},
		[]lintColumn{{"outA", "approved"}, {"outB", "aproved"}},
		[]map[string]any{{"inA": "", "inB": "", "inC": "", "inD": "", "outA": "true", "outB": "true"}},
	)
	issues := LintTable(jdm, LintContract{
		InputFields:  []string{"order_total", "customer"},
		OutputFields: []string{"approved"},
	})
	got := lintCodes(issues)
	if len(got[LintUnknownInput]) != 1 || len(got[LintUnknownOutput]) != 1 {
		t.Fatalf("expected one unknown input (typo_field) and one unknown output (aproved), got %+v", issues)
	}

	if issues := LintTable(jdm, LintContract{}); len(lintCodes(issues)[LintUnknownInput])+len(lintCodes(issues)[LintUnknownOutput]) != 0 {
		t.Fatalf("columns are not checked without declared schema fields, got %+v", issues)
	}
}

func TestLintTable_PlatformDefaultsAreClean(t *testing.T) {
	defaults := map[string][]byte{
		"sales.credit_check":      logicdefaults.SalesCreditCheckJDM,
		"pos.checkout.validate":   logicdefaults.POSCheckoutValidateJDM,
		"pos.return.policy":       logicdefaults.POSReturnPolicyJDM,
		"promotions.stack_policy": logicdefaults.PromotionsStackPolicyJDM,
	}
	for key, jdm := range defaults {
		if issues := LintTable(jdm, LintContract{SingleResult: true}); len(issues) != 0 {
			t.Fatalf("%s: shipped default must lint clean, got %+v", key, issues)
		}
	}
}

func TestLintTable_IgnoresDocumentsItCannotRead(t *testing.T) {
	for _, doc := range []string{`{bad json`, `{"nodes":[],"edges":[]}`} {
		if issues := LintTable([]byte(doc), LintContract{SingleResult: true}); len(issues) != 0 {
			t.Fatalf("%s: expected no findings, got %+v", doc, issues)
		}
	}
}

// A decision graph may prepare values in one table and decide in a later step.
// Only a table whose result is the answer has to carry the decision.
func TestLintTable_StepsBeforeTheDecisionNeedNotDecide(t *testing.T) {
	const doc = `{"nodes":[
		{"id":"in","type":"inputNode","name":"Request","position":{"x":0,"y":0}},
		{"id":"tier","type":"decisionTableNode","name":"Tier","position":{"x":0,"y":0},"content":{"hitPolicy":"first",
			"inputs":[{"id":"i1","field":"order_total","name":"Total","type":"expression"}],"outputs":[{"id":"o1","field":"tier","name":"Tier","type":"expression"}],
			"rules":[{"_id":"r1","i1":"> 1000","o1":"'large'"},{"_id":"r2","i1":"","o1":"'small'"}]}},
		{"id":"decide","type":"%s","name":"Decide","position":{"x":0,"y":0},"content":%s},
		{"id":"out","type":"outputNode","name":"Response","position":{"x":0,"y":0}}],
	"edges":[{"id":"a","sourceId":"in","targetId":"tier","type":"edge"},{"id":"b","sourceId":"tier","targetId":"decide","type":"edge"},{"id":"c","sourceId":"decide","targetId":"out","type":"edge"}]}`
	contract := LintContract{
		SingleResult: true, DecisionFields: []string{"approved"},
		InputFields: []string{"order_total"}, OutputFields: []string{"approved"},
	}
	table := func(output string) []byte {
		return fmt.Appendf(nil, doc, "decisionTableNode", `{"hitPolicy":"first","inputs":[{"id":"i1","field":"tier","name":"Tier","type":"expression"}],"outputs":[{"id":"o1","field":"`+output+`","name":"Decision","type":"expression"}],"rules":[{"_id":"r1","i1":"","o1":"true"}]}`)
	}
	expression := fmt.Appendf(nil, doc, "expressionNode", `{"expressions":[{"id":"e","key":"approved","value":"tier == 'small'"}]}`)
	for name, graph := range map[string][]byte{"table": table("approved"), "expression": expression} {
		got, err := plogic.NewZen().Explain(graph, map[string]any{"order_total": 10})
		if err != nil || got.Result["approved"] != true {
			t.Fatalf("%s: the engine answers %+v (%v), want approved", name, got, err)
		}
		if issues := LintTable(graph, contract); len(issues) != 0 {
			t.Errorf("%s: a graph that decides in its last step was refused: %+v", name, issues)
		}
	}
	if got := lintCodes(LintTable(table("aproved"), contract)); len(got[LintMissingDecision]) != 1 || len(got[LintUnknownOutput]) != 1 {
		t.Errorf("a last table without the decision must be reported once, got %v", got)
	}
}
