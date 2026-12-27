package decision_table

import (
	"fmt"
	"regexp"
	"strings"

	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Lint severities. An error blocks publishing; a warning is shown to the author.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Lint codes.
const (
	LintCollectHitPolicy   = "collect_hit_policy"
	LintUnreachableRow     = "unreachable_row"
	LintNoCatchAllRow      = "no_catch_all_row"
	LintMissingDecision    = "missing_decision_output"
	LintRowWithoutDecision = "row_without_decision"
	LintUnknownInput       = "unknown_input"
	LintUnknownOutput      = "unknown_output"
	LintBadExpression      = "bad_expression"
	LintUnreachableField   = "unreachable_field"
	LintUnconnectedStep    = "unconnected_step"
	LintUnknownValue       = "unknown_value"
	LintNoAnswer           = "no_answer"
	LintApproverRole       = "approver_role"
)

// LintIssue is one finding about a decision table. Row is 1-based and zero
// when the finding is about the whole table.
type LintIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Table    string `json:"table,omitempty"`
	Row      int    `json:"row,omitempty"`
	Message  string `json:"message"`
}

func (i LintIssue) String() string {
	var where []string
	if i.Table != "" {
		where = append(where, fmt.Sprintf("table %q", i.Table))
	}
	if i.Row > 0 {
		where = append(where, fmt.Sprintf("row %d", i.Row))
	}
	if len(where) == 0 {
		return i.Message
	}
	return strings.Join(where, " ") + ": " + i.Message
}

// LintContract is what the rule that owns a table expects from it.
type LintContract struct {
	// SingleResult marks a rule that reads one result object. Only a
	// first-hit table returns one: a collect table returns a list.
	SingleResult bool
	// GoesOn marks a rule that answers when no row of its table fits: its other
	// steps do, or saying nothing is an answer.
	GoesOn bool
	// DecisionFields are outputs every evaluation must produce. Guard rules
	// (approve, allow, validate) declare theirs: a result without the field
	// fails the evaluation instead of defaulting to "allowed".
	DecisionFields []string
	// InputFields and OutputFields are what the table can read and answer. A
	// nil slice skips the check.
	InputFields  []string
	OutputFields []string
}

// LintTable reports rows that can never match, tables that can leave an input
// unanswered and columns that do not fit the rule's contract.
//
// Hit policy: under "first" the rows are tried top to bottom and the first
// match is the result, so a row behind an earlier row that matches the same
// inputs is unreachable, and inputs matching no row have no result. Under
// "collect" every matching row contributes and the result is a list.
func LintTable(jdm []byte, contract LintContract) []LintIssue {
	issues := lintSyntax(jdm)
	for _, table := range decisionTables(jdm) {
		issues = append(issues, lintHitPolicy(table, contract)...)
		issues = append(issues, lintColumns(table, contract)...)
		if table.HitPolicy != hitPolicyCollect {
			issues = append(issues, lintUnreachableRows(table)...)
			issues = append(issues, lintCatchAll(table, contract)...)
		}
		issues = append(issues, lintDecisionFields(table, contract)...)
	}
	return issues
}

// lintSyntax finds the cells the engine cannot read. It does not report them
// when it runs: the row of one never matches. A document that is none at all is
// ValidateJDM's to report.
func lintSyntax(jdm []byte) []LintIssue {
	bad, err := plogic.BadExpressions(jdm)
	if err != nil {
		return nil
	}
	var issues []LintIssue
	for _, expression := range bad {
		where := ""
		if expression.Column != "" {
			where = fmt.Sprintf(" for %q", expression.Column)
		}
		issues = append(issues, LintIssue{
			Code: LintBadExpression, Severity: SeverityError, Table: expression.Step, Row: expression.Row,
			Message: fmt.Sprintf("%s%s cannot be read, so it would never match (%s)", expression.Expression, where, expression.Reason),
		})
	}
	return issues
}

func lintHitPolicy(table jdmTable, contract LintContract) []LintIssue {
	if !contract.SingleResult || table.BeforeStep || table.HitPolicy != hitPolicyCollect {
		return nil
	}
	return []LintIssue{{
		Code: LintCollectHitPolicy, Severity: SeverityError, Table: table.Name,
		Message: `hit policy "collect" returns a list of results; this rule reads a single result, use "first"`,
	}}
}

// lintUnreachableRows finds rows shadowed by an earlier row: every condition of
// the earlier row is either empty (matches anything) or the same expression.
func lintUnreachableRows(table jdmTable) []LintIssue {
	var issues []LintIssue
	for later := 1; later < len(table.Rules); later++ {
		for earlier := 0; earlier < later; earlier++ {
			if !rowShadows(table, table.Rules[earlier], table.Rules[later]) {
				continue
			}
			issues = append(issues, LintIssue{
				Code: LintUnreachableRow, Severity: SeverityWarning, Table: table.Name, Row: later + 1,
				Message: fmt.Sprintf("can never match: row %d already matches the same inputs", earlier+1),
			})
			break
		}
	}
	return issues
}

func rowShadows(table jdmTable, earlier, later map[string]any) bool {
	for _, input := range table.Inputs {
		condition := cellText(earlier[input.ID])
		if condition != "" && condition != cellText(later[input.ID]) {
			return false
		}
	}
	return true
}

func lintCatchAll(table jdmTable, contract LintContract) []LintIssue {
	if !contract.SingleResult || contract.GoesOn || len(table.Rules) == 0 {
		return nil
	}
	for _, rule := range table.Rules {
		if isCatchAll(table, rule) {
			return nil
		}
	}
	return []LintIssue{{
		Code: LintNoCatchAllRow, Severity: SeverityWarning, Table: table.Name,
		Message: "no catch-all row: inputs that match no row have no result and the evaluation fails",
	}}
}

func isCatchAll(table jdmTable, rule map[string]any) bool {
	for _, input := range table.Inputs {
		if cellText(rule[input.ID]) != "" {
			return false
		}
	}
	return true
}

func lintDecisionFields(table jdmTable, contract LintContract) []LintIssue {
	// A later step decides, or an earlier one may have and its values pass
	// through this table. An evaluation without the decision still fails.
	if table.BeforeStep || (table.AfterStep && table.PassThrough) {
		return nil
	}
	var issues []LintIssue
	for _, field := range contract.DecisionFields {
		column, ok := outputColumn(table, field)
		if !ok {
			issues = append(issues, LintIssue{
				Code: LintMissingDecision, Severity: SeverityError, Table: table.Name,
				Message: fmt.Sprintf("has no %q output; every evaluation of this rule must decide it", field),
			})
			continue
		}
		for i, rule := range table.Rules {
			if cellText(rule[column.ID]) != "" {
				continue
			}
			issues = append(issues, LintIssue{
				Code: LintRowWithoutDecision, Severity: SeverityWarning, Table: table.Name, Row: i + 1,
				Message: fmt.Sprintf("does not set %q; the evaluation fails when this row matches", field),
			})
		}
	}
	return issues
}

func outputColumn(table jdmTable, field string) (jdmField, bool) {
	for _, output := range table.Outputs {
		if output.Field == field {
			return output, true
		}
	}
	return jdmField{}, false
}

// plainField matches a column bound to one input or output field (optionally a
// nested path); columns bound to an expression are not checked.
var plainField = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

func lintColumns(table jdmTable, contract LintContract) []LintIssue {
	var issues []LintIssue
	if !table.AfterStep {
		issues = append(issues, unknownColumns(table.Name, table.Inputs, contract.InputFields, LintUnknownInput,
			"%q is not a field this rule can read, so the rows that ask about it never fit")...)
	}
	if !table.BeforeStep {
		issues = append(issues, unknownColumns(table.Name, table.Outputs, contract.OutputFields, LintUnknownOutput,
			"%q is not an answer of this rule, so nobody would read it")...)
	}
	return issues
}

func unknownColumns(tableName string, columns []jdmField, known []string, code, words string) []LintIssue {
	if known == nil {
		return nil
	}
	declared := make(map[string]bool, len(known))
	for _, field := range known {
		declared[field] = true
	}
	var issues []LintIssue
	for _, column := range columns {
		field := strings.TrimSpace(column.Field)
		if !plainField.MatchString(field) {
			continue
		}
		root, _, _ := strings.Cut(field, ".")
		if declared[root] {
			continue
		}
		message := fmt.Sprintf(words, field)
		if near := rulehooks.Suggest(field, known); near != "" {
			message += fmt.Sprintf(". Did you mean %q?", near)
		}
		issues = append(issues, LintIssue{Code: code, Severity: SeverityWarning, Table: tableName, Message: message})
	}
	return issues
}

func cellText(cell any) string {
	if cell == nil {
		return ""
	}
	if text, ok := cell.(string); ok {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(fmt.Sprint(cell))
}
