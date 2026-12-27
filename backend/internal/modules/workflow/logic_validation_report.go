package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// ValidateLogicBundle reports whether the company draft (or the inherited
// template) of a logic key is ready to publish.
func (s *Service) ValidateLogicBundle(ctx context.Context, logicKey string) (*workflowlifecycle.ValidationReport, error) {
	bundle, err := s.GetLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return s.validateLogicBundleReport(ctx, logicKey, bundle), nil
}

// logicValidation collects the checks of one publish readiness report.
type logicValidation struct {
	report *workflowlifecycle.ValidationReport
}

func newLogicValidation() *logicValidation {
	return &logicValidation{report: &workflowlifecycle.ValidationReport{
		Valid:  true,
		Checks: []workflowlifecycle.ValidationCheck{},
	}}
}

func (v *logicValidation) add(check workflowlifecycle.ValidationCheck) {
	v.report.Checks = append(v.report.Checks, check)
	if check.Status == checkStatusFail {
		v.report.Valid = false
	}
}

func (v *logicValidation) check(id, label, status, detail string) {
	v.add(workflowlifecycle.ValidationCheck{ID: id, Label: label, Status: status, Detail: detail})
}

// validateLogicBundleReport checks the bundle it is given: its own graph and
// its own tables, never rows read again from storage.
func (s *Service) validateLogicBundleReport(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle) *workflowlifecycle.ValidationReport {
	v := newLogicValidation()
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		v.check("catalog", "Logic catalog entry exists", checkStatusFail, "unknown logic key")
		return v.report
	}
	v.check("catalog", "Logic catalog entry exists", checkStatusPass, "")
	v.checkSchema("input_schema", "Input JSON Schema defined", entry.InputSchema)
	v.checkSchema("output_schema", "Output JSON Schema defined", entry.OutputSchema)

	needsGraph := logicBundleNeedsGraph(logicKey, bundle)
	v.checkTables(entry, bundle, needsGraph, func() ([]decisiontable.LintIssue, error) {
		return s.lintLogicTables(ctx, entry, bundle)
	})
	v.checkGraph(logicKey, bundle, needsGraph)
	v.checkEntityLinks(logicKey, bundle)
	v.checkGoldenFixtures(s.runLogicGoldenFixtures(ctx, logicKey, bundle), logicKey, bundle)
	return v.report
}

func logicBundleNeedsGraph(logicKey string, bundle *workflowbundle.Bundle) bool {
	rep := strings.ToLower(bundle.Representation)
	return rep == "hybrid" || rep == "graph" || rep == "process" || catalogIsProcess(logicKey)
}

func (v *logicValidation) checkSchema(id, label string, schema json.RawMessage) {
	if len(schema) == 0 {
		v.check(id, label, checkStatusSkip, "")
		return
	}
	if err := plogic.CompileJSONSchema(schema); err != nil {
		v.check(id, label, checkStatusFail, err.Error())
		return
	}
	v.check(id, label, checkStatusPass, "")
}

// checkTables requires a table-only rule to have exactly its one table (a
// published snapshot without one has nothing to evaluate, and only the first
// of several would ever run), that the engine can load every table, and
// reports the decision-table lint.
func (v *logicValidation) checkTables(
	entry *workflowcatalog.Entry,
	bundle *workflowbundle.Bundle,
	needsGraph bool,
	lint func() ([]decisiontable.LintIssue, error),
) {
	const tablesLabel = "At least one decision table"
	switch {
	case len(bundle.Tables) == 0 && needsGraph:
		v.check("decision_tables", tablesLabel, checkStatusSkip, "no tables; decision-table nodes use the inherited template table")
		return
	case len(bundle.Tables) == 0:
		v.check("decision_tables", tablesLabel, checkStatusFail, "this rule is its decision table and has none")
		return
	case len(bundle.Tables) > 1 && !needsGraph:
		v.check("decision_tables", tablesLabel, checkStatusFail,
			fmt.Sprintf("this rule evaluates one decision table and has %d; delete the tables it does not use", len(bundle.Tables)))
		return
	case needsGraph:
		if unread := unreadTables(bundle); len(unread) > 0 {
			v.check("decision_tables", tablesLabel, checkStatusFail,
				fmt.Sprintf("no step of this rule reads %s, so what it says would never count; put it into the table the rule uses, or delete it", strings.Join(unread, ", ")))
			return
		}
	}
	v.check("decision_tables", tablesLabel, checkStatusPass, fmt.Sprintf("%d table(s)", len(bundle.Tables)))

	if err := validateLogicTables(bundle); err != nil {
		v.check("jdm_valid", "Decision table JDM validates", checkStatusFail, err.Error())
		return
	}
	v.check("jdm_valid", "Decision table JDM validates", checkStatusPass, "")
	issues, err := lint()
	if err != nil {
		v.check("table_lint", tableLintLabel, checkStatusFail, "the fields this rule can read could not be looked up, try again: "+err.Error())
		return
	}
	v.checkTableLint(issues)
}

// unreadTables names the tables of a rule that none of its steps reads.
func unreadTables(bundle *workflowbundle.Bundle) []string {
	read := map[string]bool{}
	for _, node := range bundle.Graph.Nodes {
		if node.Type != "decision-table" {
			continue
		}
		id := strings.TrimSpace(node.Metadata["tableId"])
		if decisiontable.IsSyntheticTableID(id) {
			// It means the rule's own table, the first one.
			id = bundle.Tables[0].ID
		}
		read[id] = true
	}
	var unread []string
	for _, table := range bundle.Tables {
		if !read[table.ID] {
			unread = append(unread, fmt.Sprintf("%q", table.Name))
		}
	}
	return unread
}

const tableLintLabel = "Decision table rows are reachable and complete"

func (v *logicValidation) checkTableLint(issues []decisiontable.LintIssue) {
	check := workflowlifecycle.ValidationCheck{
		ID: "table_lint", Label: tableLintLabel,
		Status: checkStatusPass, Issues: issues,
	}
	details := make([]string, len(issues))
	for i, issue := range issues {
		details[i] = issue.String()
		switch {
		case issue.Severity == decisiontable.SeverityError:
			check.Status = checkStatusFail
		case check.Status == checkStatusPass:
			check.Status = checkStatusWarn
		}
	}
	check.Detail = strings.Join(details, "; ")
	v.add(check)
}

func (v *logicValidation) checkGraph(logicKey string, bundle *workflowbundle.Bundle, needsGraph bool) {
	if !needsGraph {
		v.check("graph_present", "Logic graph present", checkStatusSkip, "table-only representation")
		v.check("graph_structure", "Graph structure valid", checkStatusSkip, "")
		return
	}
	if len(bundle.Graph.Nodes) == 0 {
		v.check("graph_present", "Logic graph present", checkStatusFail, "graph has no nodes")
		v.check("graph_structure", "Graph structure valid", checkStatusSkip, "")
		return
	}
	v.check("graph_present", "Logic graph present", checkStatusPass, fmt.Sprintf("%d nodes", len(bundle.Graph.Nodes)))
	if err := validateLogicGraph(logicKey, bundle); err != nil {
		v.check("graph_structure", "Graph structure valid", checkStatusFail, err.Error())
		return
	}
	if problem := workflowlifecycle.StepProblem(logicKey, bundle.Graph); problem != "" {
		v.check("graph_structure", "Graph structure valid", checkStatusWarn, problem)
		return
	}
	v.check("graph_structure", "Graph structure valid", checkStatusPass, "acyclic with logic input/output")
}

func (v *logicValidation) checkEntityLinks(logicKey string, bundle *workflowbundle.Bundle) {
	const label = "Entity links configured"
	rep := strings.ToLower(bundle.Representation)
	if rep != "hybrid" && rep != "process" && !catalogIsProcess(logicKey) {
		v.check("entity_links", label, checkStatusSkip, "not a process/hybrid logic key")
		return
	}
	entityTypes := EntityTypesFromTags(bundle.Tags)
	switch {
	case len(entityTypes) > 0:
		v.check("entity_links", label, checkStatusPass, strings.Join(entityTypes, ", "))
	case workflowcatalog.UnlinkedOnPurpose(bundle.Tags):
		// "No links" was chosen for this rule; warning about it on every
		// publish would ask the author to undo a decision.
		v.check("entity_links", label, checkStatusPass, "unlinked from every record type on purpose")
	default:
		v.check("entity_links", label, checkStatusWarn,
			"no entity:{Type} tags; link ERP entities so entity hubs can discover this logic")
	}
}

// checkGoldenFixtures reports the platform reference cases. They pin the
// behaviour of the platform template, so a mismatch blocks only the platform
// template; for a customised tenant or company rule it is a warning, because
// such a rule is expected to answer differently.
func (v *logicValidation) checkGoldenFixtures(runErr error, logicKey string, bundle *workflowbundle.Bundle) {
	const label = "Golden fixtures pass"
	if runErr != nil {
		if bundle.Source == logicSourcePlatform {
			v.check("golden_fixtures", label, checkStatusFail, runErr.Error())
			return
		}
		v.check("golden_fixtures", label, checkStatusWarn, "differs from the platform reference cases: "+runErr.Error())
		return
	}
	fixtures, _ := goldenFixturesFor(logicKey)
	if len(fixtures) == 0 {
		v.check("golden_fixtures", label, checkStatusSkip, "no fixtures defined")
		return
	}
	v.check("golden_fixtures", label, checkStatusPass, fmt.Sprintf("%d fixture(s)", len(fixtures)))
}
