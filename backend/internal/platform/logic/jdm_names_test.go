package logic

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	zen "github.com/gorules/zen-go"
)

func TestPathsInAnExpression(t *testing.T) {
	for expression, want := range map[string]string{
		`> 100`:                                "",
		`customer.tier == 'gold'`:              "customer.tier",
		`total > customer.credit_limit * 2`:    "total customer.credit_limit",
		`not('manager' in user.roles)`:         "user.roles",
		`some(lines, #.qty > minimum)`:         "lines minimum",
		`some(lines, #.qty > customer.max)`:    "lines customer.max",
		`some(lines, some(#.lots, # > max))`:   "lines max",
		`map(lines, {n: #.qty, m: max})`:       "lines max",
		`customer['tier'] == 'gold'`:           "customer.tier",
		`customer["address"].city`:             "customer.address.city",
		`customer[level]`:                      "customer level",
		`#['qty'] > customer['max']`:           "customer.max",
		`date(due_date) > date('2026-01-01')`:  "due_date",
		`total > 100 ? customer.tier : status`: "total customer.tier status",
		`{a: total, b: {c: customer.tier}}`:    "total customer.tier",
		`$.half / 2`:                           "",
		`$ > customer.credit_limit`:            "customer.credit_limit",
		`['a', "b", status]`:                   "status",
		"`Order ${number} is late`":            "number",
		`true and null != before.status`:       "before.status",
		`[1..10]`:                              "",
		`lines[0].qty`:                         "lines",
		``:                                     "",
	} {
		if got := strings.Join(pathsIn(expression), " "); got != want {
			t.Errorf("%s reads %q, want %q", expression, got, want)
		}
	}
}

// The engine lets an expression name the item of a loop and keep a value under
// a name of its own. Neither is a field of the record.
func TestPathsInAnExpressionWithNamesOfItsOwn(t *testing.T) {
	for expression, want := range map[string]string{
		`some(lines as line, line.qty > customer.max)`:                 "lines customer.max",
		`map(filter(lines as l, l.qty > max) as big, big.qty * rate)`:  "lines max rate",
		`some(lines as line, line.qty > 5) and line.total > 5`:         "lines line.total",
		`some(lines as line, some(line.lots as lot, lot.qty > least))`: "lines least",
		`limit = customer.max * 2; total > limit`:                      "customer.max total",
		`status == 'draft' and total >= 5 and tier != 'gold'`:          "status total tier",
		`as > 5`: "as",
	} {
		if got := strings.Join(pathsIn(expression), " "); got != want {
			t.Errorf("%s reads %q, want %q", expression, got, want)
		}
	}
}

// What pathsIn takes a loop to read is what the engine reads: the record is
// given nothing else, so a name that is missed here is empty there.
func TestTheEngineFindsEveryNameOfALoop(t *testing.T) {
	record := map[string]any{
		"lines":    []any{map[string]any{"qty": 5, "lots": []any{1, 9}}, map[string]any{"qty": 1, "lots": []any{}}},
		"customer": map[string]any{"max": 3, "tier": "gold"},
		"max":      3, "other": "x",
	}
	for expression, want := range map[string]any{
		`some(lines, #.qty > customer.max)`:                    true,
		`some(lines, some(#.lots, # > customer.max))`:          true,
		`some(lines as line, line.qty > customer.max)`:         true,
		`all(lines, #.qty > customer['max'])`:                  false,
		`len(filter(lines, #.qty > max))`:                      float64(1),
		`limit = customer.max * 2; some(lines, #.qty > limit)`: false,
	} {
		given := map[string]any{}
		for _, path := range pathsIn(expression) {
			root, _, _ := strings.Cut(path, ".")
			given[root] = record[root]
		}
		got, err := zen.EvaluateExpression[any](expression, given)
		if err != nil || got != want {
			t.Errorf("%s = %v (%v), want %v", expression, got, err, want)
		}
	}
}

// step builds a table step with one input column and one row.
func tableStep(id string, pass bool, field, cell, output, answer string) string {
	return fmt.Sprintf(`{"id":%q,"type":"decisionTableNode","name":%q,"content":{"hitPolicy":"first","passThrough":%t,
		"inputs":[{"id":"i","field":%q}],"outputs":[{"id":"o","field":%q}],"rules":[{"_id":"r","i":%q,"o":%q}]}}`,
		id, id, pass, field, output, cell, answer)
}

func chain(steps ...string) []byte {
	nodes := []string{`{"id":"in","type":"inputNode","name":"in"}`}
	nodes = append(nodes, steps...)
	nodes = append(nodes, `{"id":"out","type":"outputNode","name":"out"}`)
	ids := []string{"in"}
	for _, step := range steps {
		ids = append(ids, strings.Split(step, `"`)[3])
	}
	ids = append(ids, "out")
	var edges []string
	for i := 1; i < len(ids); i++ {
		edges = append(edges, fmt.Sprintf(`{"id":"e%d","sourceId":%q,"targetId":%q}`, i, ids[i-1], ids[i]))
	}
	return []byte(`{"nodes":[` + strings.Join(nodes, ",") + `],"edges":[` + strings.Join(edges, ",") + `]}`)
}

func namesOf(references []Reference) string {
	var out []string
	for _, reference := range references {
		if !slices.Contains(out, reference.Name) {
			out = append(out, reference.Name)
		}
	}
	return strings.Join(out, " ")
}

func TestDocumentNamesFollowsWhatAStepHandsOn(t *testing.T) {
	second := tableStep("second", false, "total", "> customer.credit_limit", "allowed", "false")
	for name, tc := range map[string]struct {
		document             []byte
		reads, lost, answers string
	}{
		"one table":              {chain(second), "total customer.credit_limit", "", "allowed"},
		"input passed through":   {chain(tableStep("first", true, "status", "'draft'", "late", "true"), second), "status total customer.credit_limit", "", "allowed"},
		"input not passed on":    {chain(tableStep("first", false, "status", "'draft'", "late", "true"), second), "status", "total customer.credit_limit", "allowed"},
		"a value a step made":    {chain(tableStep("first", false, "status", "'draft'", "late", "true"), tableStep("then", false, "late", "true", "message", "'Late'")), "status", "", "message"},
		"the input by its name":  {chain(tableStep("only", false, "$root.total", "> 5", "allowed", "false")), "total", "", "allowed"},
		"an answer without mark": {chain(tableStep("only", false, "total", "> 5", "allowed", "no")), "total no", "", "allowed"},
	} {
		got, err := DocumentNames(tc.document)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if namesOf(got.Reads) != tc.reads || namesOf(got.Lost) != tc.lost || namesOf(got.Answers) != tc.answers {
			t.Errorf("%s: reads %q, lost %q, answers %q; want %q, %q, %q", name,
				namesOf(got.Reads), namesOf(got.Lost), namesOf(got.Answers), tc.reads, tc.lost, tc.answers)
		}
	}
}

func TestDocumentNamesFollowsABranchToEveryAnswer(t *testing.T) {
	document := []byte(`{"nodes":[{"id":"in","type":"inputNode","name":"in"},
		{"id":"branch","type":"switchNode","name":"branch","content":{"statements":[{"id":"a","condition":"customer.tier == 'gold'"},{"id":"b","condition":"","isDefault":true}]}},
		` + tableStep("gold", false, "total", "> 100", "allowed", "false") + `,` + tableStep("other", false, "status", "'draft'", "set.priority", "'low'") + `],
		"edges":[{"sourceId":"in","targetId":"branch"},{"sourceId":"branch","targetId":"gold"},{"sourceId":"branch","targetId":"other"}]}`)
	got, err := DocumentNames(document)
	if err != nil {
		t.Fatal(err)
	}
	if namesOf(got.Reads) != "customer.tier total status" || len(got.Lost) != 0 || namesOf(got.Answers) != "allowed set.priority" {
		t.Fatalf("got %+v", got)
	}
}

// The engine starts at the input and follows the arrows. A table beside them
// is not part of the rule, whatever it says.
func TestDocumentNamesNamesTheStepsNobodyAsks(t *testing.T) {
	document := []byte(`{"nodes":[{"id":"in","type":"inputNode","name":"in"},
		` + tableStep("limits", false, "total", "> 100", "allowed", "false") + `,` + tableStep("spare", false, "status", "'draft'", "message", "'No'") + `,
		` + tableStep("after spare", false, "", "", "allowed", "true") + `,{"id":"out","type":"outputNode","name":"out"}],
		"edges":[{"sourceId":"in","targetId":"limits"},{"sourceId":"limits","targetId":"out"},{"sourceId":"spare","targetId":"after spare"}]}`)
	got, err := DocumentNames(document)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Apart, []string{"spare", "after spare"}) || namesOf(got.Reads) != "total" || len(got.Lost) != 0 || namesOf(got.Answers) != "allowed" {
		t.Fatalf("got %+v", got)
	}
}

func TestDocumentNamesSaysWhenItCannotFollow(t *testing.T) {
	loop := `{"id":"each","type":"expressionNode","name":"each","content":{"inputField":"lines","executionMode":"loop","outputPath":"checked","expressions":[{"key":"late","value":"qty > 5"}]}}`
	got, err := DocumentNames(chain(loop))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Open || namesOf(got.Reads) != "lines" || namesOf(got.Answers) != "checked.late" {
		t.Fatalf("got %+v", got)
	}
}
