package logic

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestPathsInAnExpression(t *testing.T) {
	for expression, want := range map[string]string{
		`> 100`:                                "",
		`customer.tier == 'gold'`:              "customer.tier",
		`total > customer.credit_limit * 2`:    "total customer.credit_limit",
		`not('manager' in user.roles)`:         "user.roles",
		`some(lines, #.qty > minimum)`:         "lines minimum",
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
