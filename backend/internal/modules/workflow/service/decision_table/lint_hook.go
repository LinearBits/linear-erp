package decision_table

import (
	"fmt"
	"slices"
	"strings"

	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// LintHook checks a rule on a record or an action against the names of its
// guide. The engine reads nothing for a name that is not there, and a row that
// asks about nothing never matches, so a rule with a misspelled field would be
// published and never stop anything: here it is an error.
func LintHook(jdm []byte, guide rulehooks.Guide) []LintIssue {
	names, err := plogic.DocumentNames(jdm)
	if err != nil {
		return nil
	}
	issues := lintSyntax(jdm)
	known := guide.Names()
	for _, read := range unrepeated(names.Reads) {
		if guide.CanRead(read.Name) {
			continue
		}
		issues = append(issues, LintIssue{
			Code: LintUnknownInput, Severity: SeverityError, Table: read.Step, Row: read.Row,
			Message: unknownName(read.Name, known),
		})
	}
	for _, lost := range unrepeated(names.Lost) {
		issues = append(issues, LintIssue{
			Code: LintUnreachableField, Severity: SeverityError, Table: lost.Step, Row: lost.Row,
			Message: fmt.Sprintf("%q does not reach this step: the step before it hands on its own results only. Turn on “Pass on what came in” there", lost.Name),
		})
	}
	for _, step := range names.Apart {
		issues = append(issues, LintIssue{
			Code: LintUnconnectedStep, Severity: SeverityError, Table: step,
			Message: "nothing leads to this step, so it is never asked. Choose it as the next step of another one, or delete it",
		})
	}
	issues = append(issues, lintAnswers(names, guide)...)
	for _, table := range decisionTables(jdm) {
		issues = append(issues, lintHitPolicy(table, LintContract{SingleResult: true})...)
		if table.HitPolicy != hitPolicyCollect {
			issues = append(issues, lintUnreachableRows(table)...)
		}
		issues = append(issues, lintValues(table, guide)...)
	}
	return issues
}

func lintAnswers(names plogic.Names, guide rulehooks.Guide) []LintIssue {
	if len(names.Answers) == 0 {
		return []LintIssue{{
			Code: LintNoAnswer, Severity: SeverityError,
			Message: fmt.Sprintf("answers nothing: add a column %q, or one that starts with %q to fill in a field", rulehooks.OutputAllowed, rulehooks.OutputSet),
		}}
	}
	var issues []LintIssue
	known := make([]string, len(guide.Answers))
	for i, field := range guide.Answers {
		known[i] = field.Name
	}
	for _, answer := range unrepeated(names.Answers) {
		if guide.CanAnswer(answer.Name) {
			continue
		}
		message := fmt.Sprintf("%q is not an answer of this rule, so nobody would read it", answer.Name)
		switch near := rulehooks.Suggest(answer.Name, known); {
		case guide.CanAnswer(rulehooks.OutputSet + answer.Name):
			message += fmt.Sprintf(". To fill in the field, name it %q", rulehooks.OutputSet+answer.Name)
		case near != "":
			message += fmt.Sprintf(". Did you mean %q?", near)
		case strings.HasPrefix(answer.Name, rulehooks.OutputSet):
			message = fmt.Sprintf("%q cannot be filled in here: the field is not there, or only its module writes it", answer.Name)
		}
		issues = append(issues, LintIssue{
			Code: LintUnknownOutput, Severity: SeverityError, Table: answer.Step, Row: answer.Row, Message: message,
		})
	}
	return issues
}

func unknownName(name string, known []string) string {
	message := fmt.Sprintf("%q is not a field this rule can read", name)
	if near := rulehooks.Suggest(name, known); near != "" {
		return message + fmt.Sprintf(". Did you mean %q?", near)
	}
	if !strings.Contains(name, ".") {
		return message + fmt.Sprintf(`. If it is a text, put it in quotes: "%s"`, name)
	}
	return message
}

func unrepeated(references []plogic.Reference) []plogic.Reference {
	var out []plogic.Reference
	for _, reference := range references {
		if !slices.ContainsFunc(out, func(seen plogic.Reference) bool { return seen.Name == reference.Name && seen.Step == reference.Step }) {
			out = append(out, reference)
		}
	}
	return out
}

// lintValues warns about a value a field never has: a status that is spelled
// another way, a choice that was removed. An empty text asks whether the field
// is empty.
func lintValues(table jdmTable, guide rulehooks.Guide) []LintIssue {
	if table.AfterStep {
		return nil
	}
	var issues []LintIssue
	for _, input := range table.Inputs {
		field, ok := guide.Field(strings.TrimSpace(input.Field))
		if !ok || len(field.Options) == 0 {
			continue
		}
		for i, rule := range table.Rules {
			for _, value := range plogic.TextsIn(cellText(rule[input.ID])) {
				if value == "" || hasOption(field, value) {
					continue
				}
				message := fmt.Sprintf("%s is never %q", field.Label, value)
				if near := rulehooks.Suggest(value, field.Options); near != "" {
					message += fmt.Sprintf(". Did you mean %q?", near)
				}
				issues = append(issues, LintIssue{
					Code: LintUnknownValue, Severity: SeverityWarning, Table: table.Name, Row: i + 1, Message: message,
				})
			}
		}
	}
	return issues
}

func hasOption(field recordfields.Field, value string) bool {
	return slices.Contains(field.Options, value)
}
