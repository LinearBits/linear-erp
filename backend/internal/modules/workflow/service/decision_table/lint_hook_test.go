package decision_table

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// orderGuide is what a rule on a new sales order can read and answer.
func orderGuide() rulehooks.Guide {
	return rulehooks.Guide{
		Reads: []rulehooks.Group{
			{Label: "Sales order", Record: "SalesOrder", Fields: []recordfields.Field{
				{Name: "status", Label: "Status", Kind: recordfields.Text, Options: []string{"draft", "confirmed", "shipped"}},
				{Name: "total_amount", Label: "Total amount", Kind: recordfields.Number},
				{Name: "notes", Label: "Notes", Kind: recordfields.Text},
			}},
			{Name: "customer", Label: "Customer", Record: "Customer", Fields: []recordfields.Field{
				{Name: "tier", Label: "Tier", Kind: recordfields.Text},
			}},
		},
		Answers: []recordfields.Field{
			{Name: rulehooks.OutputAllowed}, {Name: rulehooks.OutputMessage}, {Name: rulehooks.OutputRole},
			{Name: rulehooks.OutputSet + "notes"},
		},
	}
}

func columnsNamed(prefix string, fields ...string) []lintColumn {
	out := make([]lintColumn, len(fields))
	for i, field := range fields {
		out[i] = lintColumn{prefix + field, field}
	}
	return out
}

// orderRule is a one-table rule with the given cells, by the column they are
// in ("?total_amount" asks, "allowed" answers).
func orderRule(t *testing.T, hitPolicy string, asks, answers []string, rows ...map[string]string) []byte {
	t.Helper()
	rules := make([]map[string]any, len(rows))
	for i, row := range rows {
		rules[i] = map[string]any{}
		for column, cell := range row {
			id := "out_" + column
			if field, asked := strings.CutPrefix(column, "?"); asked {
				id = "in_" + field
			}
			rules[i][id] = cell
		}
	}
	return edited(t, lintJDM(t, hitPolicy, columnsNamed("in_", asks...), columnsNamed("out_", answers...), rules), func(doc map[string]any) {
		doc["nodes"] = append(doc["nodes"].([]any), map[string]any{"id": "in", "type": "inputNode", "name": "Request"})
		doc["edges"] = []any{map[string]any{"id": "e1", "type": "edge", "sourceId": "in", "targetId": "n1"}}
	})
}

func edited(t *testing.T, jdm []byte, edit func(doc map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(jdm, &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func wantIssue(t *testing.T, issues []LintIssue, want LintIssue, says ...string) {
	t.Helper()
	at := slices.IndexFunc(issues, func(issue LintIssue) bool {
		return issue.Code == want.Code && issue.Severity == want.Severity && issue.Row == want.Row
	})
	if at < 0 {
		t.Fatalf("issues = %+v, want %+v", issues, want)
	}
	for _, text := range says {
		if !strings.Contains(issues[at].Message, text) {
			t.Fatalf("%s says %q, want it to name %q", want.Code, issues[at].Message, text)
		}
	}
}

func TestLintHook_ARuleThatNamesWhatIsThereIsClean(t *testing.T) {
	jdm := orderRule(t, "first", []string{"total_amount", "customer.tier", "status"}, []string{"allowed", "message", "set.notes"},
		map[string]string{"?total_amount": "> 1000", "?customer.tier": `"gold"`, "?status": `"draft"`, "allowed": "false", "message": `"Too much"`},
		map[string]string{"set.notes": `"checked"`},
	)
	if issues := LintHook(jdm, orderGuide()); len(issues) != 0 {
		t.Fatalf("issues = %+v, want none", issues)
	}
}

// The engine finds nothing under a wrong name and the row never matches: the
// rule would be live and stop nothing.
func TestLintHook_ANameThatIsNotThereIsAnError(t *testing.T) {
	jdm := orderRule(t, "first", []string{"total_amont", "customer.teir"}, []string{"allowed"},
		map[string]string{"?total_amont": "> 1000", "allowed": "false"},
		map[string]string{"?total_amont": "> 2000", "?customer.teir": `"gold"`, "allowed": "false"},
	)
	issues := LintHook(jdm, orderGuide())
	if got := lintCodes(issues)[LintUnknownInput]; len(got) != 2 {
		t.Fatalf("issues = %+v, want one for each wrong name", issues)
	}
	for wrong, right := range map[string]string{"total_amont": "total_amount", "customer.teir": "customer.tier"} {
		if !slices.ContainsFunc(issues, func(issue LintIssue) bool {
			return issue.Severity == SeverityError && strings.Contains(issue.Message, `"`+wrong+`"`) && strings.Contains(issue.Message, `Did you mean "`+right+`"`)
		}) {
			t.Errorf("issues = %+v, want an error on %q that offers %q", issues, wrong, right)
		}
	}
}

func TestLintHook_ATextWithoutQuotesIsTakenForAName(t *testing.T) {
	jdm := orderRule(t, "first", []string{"notes"}, []string{"allowed"}, map[string]string{"?notes": "wholesale", "allowed": "false"})
	wantIssue(t, LintHook(jdm, orderGuide()), LintIssue{Code: LintUnknownInput, Severity: SeverityError, Row: 1}, `"wholesale"`, "put it in quotes")
}

func TestLintHook_AnswersNobodyReads(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer string
		code   string
		says   []string
	}{
		{"a rule without an answer", "", LintNoAnswer, []string{`"allowed"`, `"set."`}},
		{"a field without its prefix", "notes", LintUnknownOutput, []string{`name it "set.notes"`}},
		{"a misspelled answer", "alowed", LintUnknownOutput, []string{`Did you mean "allowed"`}}, //nolint:misspell // intentional typo for lint test
		{"a field only its module writes", "set.total_amount", LintUnknownOutput, []string{`"set.total_amount" cannot be filled in here`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var answers []string
			if tc.answer != "" {
				answers = []string{tc.answer}
			}
			jdm := orderRule(t, "first", []string{"total_amount"}, answers, map[string]string{"?total_amount": "> 1", tc.answer: "1"})
			issues := LintHook(jdm, orderGuide())
			at := slices.IndexFunc(issues, func(issue LintIssue) bool { return issue.Code == tc.code && issue.Severity == SeverityError })
			if at < 0 {
				t.Fatalf("issues = %+v, want the error %s", issues, tc.code)
			}
			for _, text := range tc.says {
				if !strings.Contains(issues[at].Message, text) {
					t.Errorf("message = %q, want it to say %s", issues[at].Message, text)
				}
			}
		})
	}
}

// A change is decided once: a table that collects every row that matches gives
// a list, which says neither yes nor no.
func TestLintHook_OneAnswerForOneChange(t *testing.T) {
	jdm := orderRule(t, "collect", []string{"total_amount"}, []string{"allowed"}, map[string]string{"?total_amount": "> 1", "allowed": "false"})
	wantIssue(t, LintHook(jdm, orderGuide()), LintIssue{Code: LintCollectHitPolicy, Severity: SeverityError}, `use "first"`)
}

func TestLintHook_WarnsOfAStatusTheRecordNeverHas(t *testing.T) {
	jdm := orderRule(t, "first", []string{"status"}, []string{"allowed"},
		map[string]string{"?status": `"confirmed"`, "allowed": "true"},
		map[string]string{"?status": `"Shipped", "lost"`, "allowed": "false"},
		map[string]string{"?status": `""`, "allowed": "true"},
	)
	issues := LintHook(jdm, orderGuide())
	if got := lintCodes(issues)[LintUnknownValue]; !slices.Equal(got, []int{2, 2}) {
		t.Fatalf("issues = %+v, want a warning for each value of row 2 and none for the row that asks whether it is empty", issues)
	}
	wantIssue(t, issues, LintIssue{Code: LintUnknownValue, Severity: SeverityWarning, Row: 2}, `Status is never "Shipped"`, `Did you mean "shipped"`)
}

func TestLintHook_ARowBehindOneThatAlwaysMatches(t *testing.T) {
	jdm := orderRule(t, "first", []string{"total_amount"}, []string{"allowed"},
		map[string]string{"allowed": "true"},
		map[string]string{"?total_amount": "> 1000", "allowed": "false"},
	)
	wantIssue(t, LintHook(jdm, orderGuide()), LintIssue{Code: LintUnreachableRow, Severity: SeverityWarning, Row: 2}, "row 1")
}

func TestLintHook_ACellTheEngineCannotRead(t *testing.T) {
	jdm := orderRule(t, "first", []string{"total_amount"}, []string{"allowed"}, map[string]string{"?total_amount": "> > 5", "allowed": "false"})
	wantIssue(t, LintHook(jdm, orderGuide()), LintIssue{Code: LintBadExpression, Severity: SeverityError, Row: 1})
}

// twoSteps is a rule whose first table works out risk and whose second decides
// by it and by a field of the record.
func twoSteps(t *testing.T, passThrough bool) []byte {
	t.Helper()
	table := func(id, name string, passThrough bool, asks, answer string, row map[string]any) map[string]any {
		row["_id"] = id + "-1"
		inputs := []map[string]any{}
		for _, field := range strings.Fields(asks) {
			inputs = append(inputs, map[string]any{"id": "in_" + field, "field": field, "name": field, "type": "expression"})
		}
		return map[string]any{"id": id, "type": "decisionTableNode", "name": name, "content": map[string]any{
			"hitPolicy": "first", "passThrough": passThrough, "inputs": inputs,
			"outputs": []map[string]any{{"id": "out", "field": answer, "name": answer, "type": "expression"}}, "rules": []map[string]any{row},
		}}
	}
	edge := func(from, to string) map[string]any {
		return map[string]any{"id": from + to, "type": "edge", "sourceId": from, "targetId": to}
	}
	raw, err := json.Marshal(map[string]any{
		"nodes": []map[string]any{
			{"id": "in", "type": "inputNode", "name": "Request"},
			table("risk", "Risk", passThrough, "total_amount", "risk", map[string]any{"in_total_amount": "> 1000", "out": `"high"`}),
			table("decide", "Decide", false, "risk status", "allowed", map[string]any{"in_risk": `"high"`, "in_status": `"draft"`, "out": "false"}),
			{"id": "out", "type": "outputNode", "name": "Response"},
		},
		"edges": []map[string]any{edge("in", "risk"), edge("risk", "decide"), edge("decide", "out")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLintHook_AFieldTheStepBeforeDropped(t *testing.T) {
	wantIssue(t, LintHook(twoSteps(t, false), orderGuide()), LintIssue{Code: LintUnreachableField, Severity: SeverityError}, `"status"`, "Pass on what came in")
	if issues := LintHook(twoSteps(t, true), orderGuide()); len(issues) != 0 {
		t.Fatalf("issues = %+v, want none once the step passes the record on: risk is its own result", issues)
	}
}

// A table whose arrow was deleted looks like a rule and stops nothing.
func TestLintHook_ATableNothingLeadsTo(t *testing.T) {
	jdm := edited(t, orderRule(t, "first", []string{"total_amount"}, []string{"allowed"}, map[string]string{"?total_amount": "> 1", "allowed": "false"}),
		func(doc map[string]any) { doc["edges"] = []any{} })
	issues := LintHook(jdm, orderGuide())
	wantIssue(t, issues, LintIssue{Code: LintUnconnectedStep, Severity: SeverityError}, "never asked")
	if issues[slices.IndexFunc(issues, func(issue LintIssue) bool { return issue.Code == LintUnconnectedStep })].Table != "Rules" {
		t.Fatalf("issues = %+v, want the table named", issues)
	}
}

func TestLintHook_IgnoresADocumentItCannotRead(t *testing.T) {
	if issues := LintHook([]byte(`{`), orderGuide()); len(issues) != 0 {
		t.Fatalf("issues = %+v, want none: the document is refused when it is saved", issues)
	}
}

func TestRowsAreReadByTheFieldsTheyAreAbout(t *testing.T) {
	jdm := orderRule(t, "first", []string{"total_amount", "status"}, []string{"allowed", "message"},
		map[string]string{"?total_amount": "> 500", "allowed": "false", "message": `"Too much"`},
		map[string]string{"allowed": "true"})
	rows := Rows(jdm)
	if len(rows) != 2 || rows[0].Number != 1 || rows[1].Number != 2 || rows[0].AfterStep {
		t.Fatalf("rows = %+v", rows)
	}
	if want := map[string]string{"total_amount": "> 500"}; !maps.Equal(rows[0].Conditions, want) {
		t.Errorf("conditions = %v, want only the one that is written", rows[0].Conditions)
	}
	if want := map[string]string{"allowed": "false", "message": `"Too much"`}; !maps.Equal(rows[0].Answers, want) {
		t.Errorf("answers = %v", rows[0].Answers)
	}
	if len(rows[1].Conditions) != 0 {
		t.Errorf("a row for everything else has the conditions %v", rows[1].Conditions)
	}
	if got := Rows([]byte(`not a table`)); got != nil {
		t.Errorf("what cannot be read has the rows %v", got)
	}
}
