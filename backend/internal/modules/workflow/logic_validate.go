package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
)

// validateLogicGraph checks the graph of a bundle: allowed node types, one
// input and one output, no cycle, compilable expressions, and decision-table
// nodes that reference a table of this rule in their settings and nowhere
// else.
func validateLogicGraph(logicKey string, bundle *workflowbundle.Bundle) error {
	graph := bundle.Graph
	if len(graph.Nodes) == 0 {
		return nil
	}
	if len(graph.Nodes) > workflowlifecycle.MaxGraphNodes {
		return fmt.Errorf("graph exceeds max node count (%d)", workflowlifecycle.MaxGraphNodes)
	}
	allowed := allowedNodeTypesForLogic(logicKey)
	inputCount := 0
	outputCount := 0
	for _, n := range graph.Nodes {
		if allowed != nil && !allowed[n.Type] {
			return fmt.Errorf("node type %q is not allowed for logic key %q", n.Type, logicKey)
		}
		switch n.Type {
		case "logic-input":
			inputCount++
		case "logic-output":
			outputCount++
		case "decision-table":
			if err := validateDecisionTableNodeRef(bundle, n); err != nil {
				return err
			}
		}
	}
	if inputCount != 1 {
		return fmt.Errorf("graph must contain exactly one logic-input node (found %d)", inputCount)
	}
	if outputCount != 1 {
		return fmt.Errorf("graph must contain exactly one logic-output node (found %d)", outputCount)
	}
	if err := logicsvc.CheckTableInputs(graph); err != nil {
		return err
	}
	if _, err := wftypes.TopoSort(graph.Nodes, graph.Edges); err != nil {
		return fmt.Errorf("graph is not acyclic: %w", err)
	}
	return validateLogicGraphCEL(graph)
}

// validateDecisionTableNodeRef accepts a node that names one of the rule's
// tables, or no stored table at all (the rule's own table is used).
func validateDecisionTableNodeRef(bundle *workflowbundle.Bundle, n wftypes.Node) error {
	tableID := strings.TrimSpace(n.Metadata["tableId"])
	if decisiontable.IsSyntheticTableID(tableID) {
		return nil
	}
	for _, table := range bundle.Tables {
		if table.ID == tableID {
			return nil
		}
	}
	return fmt.Errorf("decision-table node %q references table %q, which is not a table of this rule", n.ID, tableID)
}

// validateLogicTables checks that the engine can load every table of the bundle.
func validateLogicTables(bundle *workflowbundle.Bundle) error {
	for _, table := range bundle.Tables {
		content, err := decisiontable.MarshalDecisionTableContent(table.Content)
		if err == nil {
			err = decisiontable.ValidateJDM(content)
		}
		if err != nil {
			return fmt.Errorf("decision table %q: %s", table.Name, logicsvc.EvaluationError(err))
		}
	}
	return nil
}

// lintLogicTables runs the decision-table lint over every table of the bundle
// against what the rule expects from its tables, or against the fields of the
// record or the action it stands before.
func (s *Service) lintLogicTables(ctx context.Context, entry *workflowcatalog.Entry, bundle *workflowbundle.Bundle) ([]decisiontable.LintIssue, error) {
	if !entry.StandsBeforeAChange() {
		issues := lintLogicTables(entry, bundle)
		if entry.Key == route.ApprovalRouteLogicKey {
			issues = append(issues, s.lintApprovers(ctx, bundle)...)
		}
		return issues, nil
	}
	guide, err := s.RuleGuide(ctx, entry.Key)
	if err != nil {
		return nil, err
	}
	var issues []decisiontable.LintIssue
	for _, table := range bundle.Tables {
		issues = append(issues, decisiontable.LintHook(table.Content, guide)...)
	}
	return issues, nil
}

func lintLogicTables(entry *workflowcatalog.Entry, bundle *workflowbundle.Bundle) []decisiontable.LintIssue {
	contract := tableLintContract(entry)
	var issues []decisiontable.LintIssue
	for _, table := range bundle.Tables {
		issues = append(issues, decisiontable.LintTable(table.Content, contract)...)
	}
	return issues
}

// tableLintContract is what a rule expects from its table: one result, of the
// fields the catalog says the table answers, by the fields it says it reads.
func tableLintContract(entry *workflowcatalog.Entry) decisiontable.LintContract {
	contract := decisiontable.LintContract{
		SingleResult:   true,
		DecisionFields: logicsvc.DecisionFields(entry.Key),
	}
	reads, _ := schemaFields(entry.TableInputSchema)
	if reads != nil {
		contract.InputFields = append(reads, slices.Sorted(maps.Keys(enrichLogicTableInput(entry.Key, nil)))...)
	}
	if answers, _ := schemaFields(entry.TableOutputSchema); answers != nil {
		contract.OutputFields = append(answers, logicsvc.OlderAnswers(entry.Key)...)
	}
	_, required := schemaFields(entry.OutputSchema)
	contract.GoesOn = len(contract.DecisionFields) == 0 && (len(required) == 0 || workflowlifecycle.WorksOutItsAnswer(entry.Key))
	return contract
}

// schemaFields returns the names a JSON Schema declares, nil when it declares
// none, and those it requires.
func schemaFields(schema json.RawMessage) (declared, required []string) {
	var doc struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if len(schema) == 0 || json.Unmarshal(schema, &doc) != nil || len(doc.Properties) == 0 {
		return nil, nil
	}
	return slices.Sorted(maps.Keys(doc.Properties)), doc.Required
}

func (s *Service) validateLogicBundleForPublish(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle) error {
	report := s.validateLogicBundleReport(ctx, logicKey, bundle)
	if !report.Valid {
		return &workflowlifecycle.PublishValidationError{Report: *report}
	}
	return nil
}
