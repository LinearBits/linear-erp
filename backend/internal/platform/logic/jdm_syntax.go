package logic

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	zen "github.com/gorules/zen-go"
)

// BadExpression is an expression of a decision document the engine cannot
// read. The engine does not say so when it runs: a table row that holds one
// never matches.
type BadExpression struct {
	// Step is the name of the step it stands in, Row the 1-based row of a
	// table, 0 for a column or a step that has none.
	Step string
	Row  int
	// Column is the field of the table column or of the calculation.
	Column     string
	Expression string
	Reason     string
}

// BadExpressions lists the expressions of a decision document that the engine
// cannot read. The document has passed the checks on intervals and node types
// (ParseJDM): an expression is tried out to find out.
func BadExpressions(jdm []byte) ([]BadExpression, error) {
	if err := checkJDMDocument(jdm); err != nil {
		return nil, err
	}
	var doc jdmDoc
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return nil, err
	}
	var out []BadExpression
	for _, step := range doc.Nodes {
		check := func(row int, column, expression string, condition bool) {
			if reason := syntaxError(expression, condition); reason != "" {
				out = append(out, BadExpression{Step: step.Name, Row: row, Column: column, Expression: strings.TrimSpace(expression), Reason: reason})
			}
		}
		for _, column := range step.Content.Inputs {
			check(0, column.Field, column.Field, false)
		}
		for i, rule := range step.Content.Rules {
			for _, column := range step.Content.Inputs {
				cell, _ := rule[column.ID].(string)
				check(i+1, column.Field, cell, strings.TrimSpace(column.Field) != "")
			}
			for _, column := range step.Content.Outputs {
				cell, _ := rule[column.ID].(string)
				check(i+1, column.Field, cell, false)
			}
		}
		for _, expression := range step.Content.Expressions {
			check(0, expression.Key, expression.Value, false)
		}
		for _, statement := range step.Content.Statements {
			check(0, "", statement.Condition, false)
		}
	}
	return out, nil
}

// syntaxError is why the engine cannot read an expression, "" when it can. A
// condition is the short form of a table cell: "> 100", "'draft', 'sent'".
func syntaxError(expression string, condition bool) string {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return ""
	}
	var err error
	if condition {
		_, err = zen.EvaluateUnaryExpression(expression, map[string]any{"$": nil})
	} else {
		_, err = zen.EvaluateExpression[any](expression, map[string]any{})
	}
	if err == nil {
		return ""
	}
	var said struct {
		Type   string `json:"type"`
		Source string `json:"source"`
	}
	if json.Unmarshal([]byte(err.Error()), &said) != nil || !slices.Contains([]string{"parserError", "lexerError", "compilerError"}, said.Type) {
		return ""
	}
	if said.Source == "" {
		return fmt.Sprintf("%q is not a complete condition", expression)
	}
	return said.Source
}
