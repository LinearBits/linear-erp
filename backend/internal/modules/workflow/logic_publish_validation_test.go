package workflow

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestValidateLogicGraphCEL_ValidExpression(t *testing.T) {
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "in", Type: "logic-input"},
			{ID: "cel", Type: "cel-expression", Metadata: map[string]string{"expression": "input.quantity > 0"}},
			{ID: "out", Type: "logic-output"},
		},
	}
	if err := validateLogicGraphCEL(graph); err != nil {
		t.Fatalf("expected valid CEL: %v", err)
	}
}

func TestValidateLogicGraphCEL_BareRecordField(t *testing.T) {
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "cel", Type: "cel-expression", Metadata: map[string]string{"expression": "amount > 1000 && amount * 0.1 > 100"}},
		},
	}
	if err := validateLogicGraphCEL(graph); err != nil {
		t.Fatalf("studio field expression should publish: %v", err)
	}
}

func TestValidateLogicGraphCEL_InvalidExpression(t *testing.T) {
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "cel", Type: "cel-expression", Metadata: map[string]string{"expression": "input.>>"}},
		},
	}
	if err := validateLogicGraphCEL(graph); err == nil {
		t.Fatal("expected CEL compile error")
	}
}

func TestValidateLogicBundleForPublish_BlocksInvalidCEL(t *testing.T) {
	s := newUnitService()
	entry := LogicCatalogEntryByKey("pricing.resolve")
	if entry == nil {
		t.Fatal("missing catalog entry")
	}
	bundle := &workflowbundle.Bundle{
		Key:            entry.Key,
		Representation: entry.Representation,
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "cel", Type: "cel-expression", Metadata: map[string]string{"expression": "not valid cel @@"}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{
				{Source: "in", Target: "cel"},
				{Source: "cel", Target: "out"},
			},
		},
	}
	err := s.validateLogicBundleForPublish(t.Context(), "pricing.resolve", bundle)
	if err == nil {
		t.Fatal("expected publish validation error")
	}
	var pubErr *workflowlifecycle.PublishValidationError
	if !errors.As(err, &pubErr) {
		t.Fatalf("expected LogicPublishValidationError, got %T: %v", err, err)
	}
	if pubErr.Report.Valid {
		t.Fatal("expected invalid report")
	}
}

func TestValidateLogicBundleForPublish_PassesPlatformDefault(t *testing.T) {
	s := newUnitService()
	logicKey := "promotions.stack_policy"
	if err := s.validateLogicBundleForPublish(t.Context(), logicKey, embeddedLogicBundle(logicKey)); err != nil {
		t.Fatalf("expected platform default to pass: %v", err)
	}
}

func TestValidateLogicBundleForPublish_TableOnlyRuleNeedsExactlyItsTable(t *testing.T) {
	s := newUnitService()
	logicKey := "promotions.stack_policy"
	tests := []struct {
		name string
		edit func(bundle *workflowbundle.Bundle)
	}{
		{name: "no table: nothing to evaluate", edit: func(bundle *workflowbundle.Bundle) { bundle.Tables = nil }},
		{name: "two tables: only the first would ever run", edit: func(bundle *workflowbundle.Bundle) {
			second := bundle.Tables[0]
			second.ID = "second-table"
			bundle.Tables = append(bundle.Tables, second)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bundle := embeddedLogicBundle(logicKey)
			tt.edit(bundle)

			err := s.validateLogicBundleForPublish(t.Context(), logicKey, bundle)
			var pubErr *workflowlifecycle.PublishValidationError
			if !errors.As(err, &pubErr) {
				t.Fatalf("expected a publish validation error, got %v", err)
			}
			if check := reportCheck(&pubErr.Report, "decision_tables"); check == nil || check.Status != checkStatusFail {
				t.Fatalf("expected the decision_tables check to fail, got %+v", check)
			}
		})
	}
}

// A rule whose decision table is handed its reference over a connection is not
// published: the validation report and the publish that reads it say so before
// the graph can reach a revision. The approval rule is the shipped process
// graph with that one connection added.
func TestValidateLogicBundleForPublish_BlocksATableReferenceOverAConnection(t *testing.T) {
	s := newUnitService()
	logicKey := "approval.route"
	bundle := embeddedLogicBundle(logicKey)
	bundle.Graph.Nodes = append(bundle.Graph.Nodes, wftypes.Node{
		ID: "pick", Type: "cel-expression", Metadata: map[string]string{"expression": `"draft:" + request_type`},
	})
	bundle.Graph.Edges = append(bundle.Graph.Edges,
		wftypes.Edge{Source: "in", SourceOutput: "payload", Target: "pick", TargetInput: "input"},
		wftypes.Edge{Source: "pick", SourceOutput: "output", Target: "route", TargetInput: "tableId"},
	)

	err := s.validateLogicBundleForPublish(t.Context(), logicKey, bundle)

	var pubErr *workflowlifecycle.PublishValidationError
	if !errors.As(err, &pubErr) {
		t.Fatalf("expected a publish validation error, got %v", err)
	}
	check := reportCheck(&pubErr.Report, "graph_structure")
	if check == nil || check.Status != checkStatusFail || !strings.Contains(check.Detail, `"route"`) || !strings.Contains(check.Detail, `"pick"`) {
		t.Fatalf("expected the graph_structure check to fail and name both nodes, got %+v", check)
	}
}

func reportCheck(report *workflowlifecycle.ValidationReport, id string) *workflowlifecycle.ValidationCheck {
	for i := range report.Checks {
		if report.Checks[i].ID == id {
			return &report.Checks[i]
		}
	}
	return nil
}

// customisedCreditBundle is a company credit rule whose table answers
// differently from the platform default: it rejects where the default approves.
func customisedCreditBundle(t *testing.T, source string) *workflowbundle.Bundle {
	t.Helper()
	bundle := embeddedLogicBundle("sales.credit_check")
	bundle.Source = source
	rejectAll := strings.ReplaceAll(string(bundle.Tables[0].Content), `"outApproved": "true"`, `"outApproved": "false"`)
	if rejectAll == string(bundle.Tables[0].Content) {
		t.Fatal("test did not alter the table")
	}
	bundle.Tables[0].ID = "company-credit"
	bundle.Tables[0].Content = []byte(rejectAll)
	return bundle
}

func TestValidateLogicBundleReport_GoldenFixturesGateOnlyThePlatformTemplate(t *testing.T) {
	s := newUnitService()
	tests := []struct {
		name       string
		source     string
		wantStatus string
		wantValid  bool
	}{
		{name: "a customized company rule may answer differently", source: wftypes.LogicSourceCompany, wantStatus: checkStatusWarn, wantValid: true},
		{name: "a customized tenant template may answer differently", source: logicSourceTenant, wantStatus: checkStatusWarn, wantValid: true},
		{name: "the platform template must keep its reference cases", source: logicSourcePlatform, wantStatus: checkStatusFail, wantValid: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := s.validateLogicBundleReport(t.Context(), "sales.credit_check", customisedCreditBundle(t, tt.source))
			check := reportCheck(report, "golden_fixtures")
			if check == nil || check.Status != tt.wantStatus || report.Valid != tt.wantValid {
				t.Fatalf("golden_fixtures=%+v valid=%v, want status %q valid %v", check, report.Valid, tt.wantStatus, tt.wantValid)
			}
		})
	}
}

func TestValidateLogicBundleReport_TableLint(t *testing.T) {
	s := newUnitService()
	const key = "sales.credit_check"
	tests := []struct {
		name       string
		edit       func(jdm string) string
		wantStatus string
		wantValid  bool
		wantCode   string
	}{
		{name: "the shipped table is clean", edit: func(jdm string) string { return jdm }, wantStatus: checkStatusPass, wantValid: true},
		{
			name: "a collect table cannot answer a guard",
			edit: func(jdm string) string {
				return strings.Replace(jdm, `"hitPolicy": "first"`, `"hitPolicy": "collect"`, 1)
			},
			wantStatus: checkStatusFail, wantCode: decisiontable.LintCollectHitPolicy,
		},
		{
			name:       "a table without the decision column cannot answer a guard",
			edit:       func(jdm string) string { return strings.Replace(jdm, `"field": "approved"`, `"field": "is_ok"`, 1) },
			wantStatus: checkStatusFail, wantCode: decisiontable.LintMissingDecision,
		},
		{
			name: "a row behind the catch-all is reported, not blocking",
			edit: func(jdm string) string {
				return strings.Replace(jdm, `"inpTotal": "> available_credit"`, `"inpTotal": ""`, 1)
			},
			wantStatus: checkStatusWarn, wantValid: true, wantCode: decisiontable.LintUnreachableRow,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bundle := embeddedLogicBundle(key)
			bundle.Source = wftypes.LogicSourceCompany
			edited := tt.edit(string(bundle.Tables[0].Content))
			if tt.wantCode != "" && edited == string(bundle.Tables[0].Content) {
				t.Fatal("test did not alter the table")
			}
			bundle.Tables[0].Content = []byte(edited)

			report := s.validateLogicBundleReport(t.Context(), key, bundle)
			check := reportCheck(report, "table_lint")
			if check == nil || check.Status != tt.wantStatus || report.Valid != tt.wantValid {
				t.Fatalf("table_lint=%+v valid=%v, want status %q valid %v", check, report.Valid, tt.wantStatus, tt.wantValid)
			}
			if tt.wantCode == "" {
				return
			}
			found := false
			for _, issue := range check.Issues {
				found = found || issue.Code == tt.wantCode
			}
			if !found {
				t.Fatalf("expected a %s finding, got %+v", tt.wantCode, check.Issues)
			}
		})
	}
}

func TestTableLint_ShippedDefaultsAreCleanForEveryRule(t *testing.T) {
	for _, entry := range LogicCatalog() {
		bundle := embeddedLogicBundle(entry.Key)
		if issues := lintLogicTables(&entry, bundle); len(issues) != 0 {
			t.Errorf("%s: shipped default table has lint findings: %+v", entry.Key, issues)
		}
	}
}

// A rule whose answer misses a required field does not count, and the ERP goes
// on in silence as if it had none. So a table that can be published answers,
// whichever of the rule's answers it leaves out.
func TestATableThatCanBePublishedAnswers(t *testing.T) {
	for _, entry := range LogicCatalog() {
		if catalogUsesGraph(entry.Key) {
			continue // Its other steps fill in what its table leaves out.
		}
		fixtures, err := goldenFixturesFor(entry.Key)
		if err != nil || len(fixtures) == 0 {
			t.Fatalf("%s has no reference case: %v", entry.Key, err)
		}
		cells := sampleAnswers(t, entry.TableOutputSchema)
		for answer := range cells {
			columns := slices.Clone(logicsvc.DecisionFields(entry.Key))
			if !slices.Contains(columns, answer) {
				columns = append(columns, answer)
			}
			row := make([]string, len(columns))
			for i, column := range columns {
				row[i] = cells[column]
			}
			table := ruleTable(t, nil, columns, row)
			for _, issue := range lintLogicTables(&entry, &workflowbundle.Bundle{Tables: []decisiontable.DecisionTable{{Content: table}}}) {
				if issue.Severity == decisiontable.SeverityError {
					t.Errorf("%s: a table that answers %q cannot be published: %s", entry.Key, columns, issue.Message)
				}
			}
			s := newUnitServiceWithRevisions(publishedLogicRevision(t, "r1", entry.Key, workflowbundle.RevisionContent{
				Tables: []workflowbundle.RevisionTable{{ID: "t", Name: "Table", Content: table}},
			}))
			decided, err := s.ExecuteLogic(unitCompanyCtx(), entry.Key, ExecuteLogicRequest{Input: fixtures[0].Input, RequirePublished: true})
			if err != nil {
				t.Fatal(err)
			}
			if decided.Error != "" {
				t.Errorf("%s: a table that answers %q can be published and never counts: %s", entry.Key, columns, decided.Error)
			}
		}
	}
}

// sampleAnswers is a cell for each field of a schema that the schema allows.
func sampleAnswers(t *testing.T, schema json.RawMessage) map[string]string {
	t.Helper()
	var described struct {
		Properties map[string]struct {
			Type    string   `json:"type"`
			Enum    []string `json:"enum"`
			Minimum float64  `json:"minimum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &described); err != nil {
		t.Fatal(err)
	}
	cells := map[string]string{}
	for name, field := range described.Properties {
		switch {
		case len(field.Enum) > 0:
			cells[name] = strconv.Quote(field.Enum[0])
		case field.Type == "boolean":
			cells[name] = "true"
		case field.Type == "string":
			cells[name] = `"x"`
		default:
			cells[name] = strconv.FormatFloat(field.Minimum, 'f', -1, 64)
		}
	}
	return cells
}

func TestValidateLogicBundleReport_EntityLinksWarnWithoutTags(t *testing.T) {
	s := newUnitService()
	bundle := &workflowbundle.Bundle{
		Key:            "pos.session.close",
		Representation: "process",
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{{ID: "in", Type: "logic-input"}, {ID: "out", Type: "logic-output"}},
		},
	}
	report := s.validateLogicBundleReport(t.Context(), "pos.session.close", bundle)
	if !report.Valid {
		t.Fatal("expected valid report; entity link warning must not block publish")
	}
	var entityCheck *workflowlifecycle.ValidationCheck
	for i := range report.Checks {
		if report.Checks[i].ID == "entity_links" {
			entityCheck = &report.Checks[i]
			break
		}
	}
	if entityCheck == nil {
		t.Fatal("expected entity_links check")
	}
	if entityCheck.Status != checkStatusWarn {
		t.Fatalf("expected warn status, got %q", entityCheck.Status)
	}
}

// A rule that was unlinked from every record type on purpose is configured:
// the report must not keep warning that it has no links.
func TestValidateLogicBundleReport_EntityLinksPassWhenUnlinkedOnPurpose(t *testing.T) {
	s := newUnitService()
	bundle := &workflowbundle.Bundle{
		Key:            "pos.session.close",
		Representation: "process",
		Tags:           []string{"pos", workflowcatalog.NoEntityLinksTag},
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{{ID: "in", Type: "logic-input"}, {ID: "out", Type: "logic-output"}},
		},
	}
	report := s.validateLogicBundleReport(t.Context(), "pos.session.close", bundle)
	for _, check := range report.Checks {
		if check.ID != "entity_links" {
			continue
		}
		if check.Status != checkStatusPass || !strings.Contains(check.Detail, "on purpose") {
			t.Fatalf("entity_links = %q (%q), want a pass that says the rule was unlinked on purpose", check.Status, check.Detail)
		}
		return
	}
	t.Fatal("expected entity_links check")
}

func TestValidateLogicBundleReport_EntityLinksPassWithTags(t *testing.T) {
	s := newUnitService()
	bundle := &workflowbundle.Bundle{
		Key:            "pos.session.close",
		Representation: "process",
		Tags:           []string{"entity:CashierSession"},
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{{ID: "in", Type: "logic-input"}, {ID: "out", Type: "logic-output"}},
		},
	}
	report := s.validateLogicBundleReport(t.Context(), "pos.session.close", bundle)
	for _, check := range report.Checks {
		if check.ID == "entity_links" && check.Status != checkStatusPass {
			t.Fatalf("expected pass for entity_links, got %q", check.Status)
		}
	}
}
