package workflow

import (
	"encoding/json"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestCustomDecisionTable_ValidateAndLint(t *testing.T) {
	s := newUnitService()
	ctx := unitCompanyCtx()

	t.Run("valid first-hit custom table passes validation", func(t *testing.T) {
		bundle := &workflowbundle.Bundle{
			Key:            "custom.shipping_tier",
			Title:          "Shipping tier",
			Representation: "table",
			Source:         wftypes.LogicSourceCompany,
			Tables: []decisiontable.DecisionTable{{
				ID:       "dt-custom-1",
				LogicKey: "custom.shipping_tier",
				Name:     "Shipping tier",
				Content:  constantTableJDM(10, "express"),
			}},
		}
		report := s.validateLogicBundleReport(ctx, "custom.shipping_tier", bundle)
		if !report.Valid {
			t.Fatalf("expected valid report for custom table, got checks=%+v", report.Checks)
		}
	})

	t.Run("collect hit policy fails validation on custom table", func(t *testing.T) {
		collectJDM := json.RawMessage(`{
			"nodes": [
				{"id": "in", "type": "inputNode", "name": "Request", "position": {"x": 0, "y": 0}},
				{"id": "table", "type": "decisionTableNode", "name": "Rules", "position": {"x": 200, "y": 0}, "content": {
					"hitPolicy": "collect",
					"inputs": [{"id": "i1", "field": "amount", "name": "amount", "type": "expression"}],
					"outputs": [{"id": "o1", "field": "tier", "name": "tier", "type": "expression"}],
					"rules": [{"_id": "r1", "i1": "", "o1": "\"gold\""}]
				}},
				{"id": "out", "type": "outputNode", "name": "Response", "position": {"x": 400, "y": 0}}
			],
			"edges": [
				{"id": "e1", "type": "edge", "sourceId": "in", "targetId": "table"},
				{"id": "e2", "type": "edge", "sourceId": "table", "targetId": "out"}
			]
		}`)
		bundle := &workflowbundle.Bundle{
			Key:            "custom.collect_bad",
			Title:          "Collect bad",
			Representation: "table",
			Source:         wftypes.LogicSourceCompany,
			Tables: []decisiontable.DecisionTable{{
				ID:       "dt-custom-2",
				LogicKey: "custom.collect_bad",
				Name:     "Collect bad",
				Content:  collectJDM,
			}},
		}
		report := s.validateLogicBundleReport(ctx, "custom.collect_bad", bundle)
		if report.Valid {
			t.Fatalf("expected collect hit policy to fail validation, got valid report: %+v", report.Checks)
		}
	})

	t.Run("invalid custom key fails catalog check", func(t *testing.T) {
		bundle := &workflowbundle.Bundle{Key: "custom..bad", Representation: "table"}
		report := s.validateLogicBundleReport(ctx, "custom..bad", bundle)
		if report.Valid {
			t.Fatalf("expected invalid custom key to fail validation")
		}
	})
}

func TestCustomDecisionTable_PublishedCatalogAndRunBusinessRule(t *testing.T) {
	const customKey = "custom.shipping_tier"
	rev := publishedLogicRevision(t, "rev-custom-1", customKey, workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{
			ID:      "dt-custom-ship",
			Name:    "Priority Shipping Matrix",
			Content: constantTableJDM(2, "priority"),
		}},
	})
	s := newUnitServiceWithRevisions(rev)
	ctx := unitCompanyCtx()

	// 1. Appears in company catalog under custom module as published, preserving schemas and name even with no draft rows.
	entries, err := s.ListLogicCatalog(ctx)
	if err != nil {
		t.Fatalf("ListLogicCatalog: %v", err)
	}
	entry := catalogEntry(t, entries, customKey)
	if entry.Module != workflowcatalog.CustomLogicModule || entry.Source != wftypes.LogicSourceCompany || !entry.Published {
		t.Fatalf("unexpected custom catalog entry: %+v", entry)
	}
	if entry.Title != "Priority Shipping Matrix" || len(entry.InputSchema) == 0 || len(entry.OutputSchema) == 0 {
		t.Fatalf("expected published table title and schemas when draft is absent, got title=%q in=%q out=%q", entry.Title, entry.InputSchema, entry.OutputSchema)
	}

	// 2. Runs through RunBusinessRule (live, RequirePublished=true).
	decision, err := s.RunBusinessRule(ctx, customKey, map[string]any{"amount": 500})
	if err != nil {
		t.Fatalf("RunBusinessRule(%q): %v", customKey, err)
	}
	if decision.Error != "" {
		t.Fatalf("unexpected decision error: %q", decision.Error)
	}
	if decision.Output["tier"] != "priority" {
		t.Fatalf("output = %#v, want tier=priority", decision.Output)
	}
	if decision.Source != wftypes.TemplateScopeCompany || decision.Revision != 1 {
		t.Fatalf("unexpected provenance: source=%q revision=%d", decision.Source, decision.Revision)
	}

	// 3. Unpublished custom key is rejected in live execution (409 Conflict).
	_, err = s.RunBusinessRule(ctx, "custom.never_published", map[string]any{"amount": 100})
	if err == nil || !apperr.IsConflict(err) {
		t.Fatalf("expected 409 Conflict for unpublished custom table, got: %v", err)
	}

	// 4. PublishedTableIDs includes the custom table's ID.
	pubIDs, err := s.logic.PublishedTableIDs(ctx)
	if err != nil {
		t.Fatalf("PublishedTableIDs: %v", err)
	}
	if pubIDs["dt-custom-ship"] != "rev-custom-1" {
		t.Fatalf("PublishedTableIDs = %#v, want dt-custom-ship -> rev-custom-1", pubIDs)
	}

	// 5. EvaluateDecisionDraft evaluates an unsaved custom table JDM directly.
	evalResp, err := s.EvaluateDecisionDraft(ctx, "custom.draft_preview", constantTableJDM(5, "overnight"), map[string]any{"amount": 42})
	if err != nil {
		t.Fatalf("EvaluateDecisionDraft on custom key: %v", err)
	}
	if evalResp.Result["tier"] != "overnight" {
		t.Fatalf("draft eval result = %#v, want tier=overnight", evalResp.Result)
	}

	// 6. EditorBundle still loads a published custom rule even when draft rows are gone.
	bundle, err := s.GetLogicBundle(ctx, customKey)
	if err != nil {
		t.Fatalf("GetLogicBundle(%q): %v", customKey, err)
	}
	if bundle.PublishedRevisionID != "rev-custom-1" {
		t.Fatalf("bundle.PublishedRevisionID = %q, want rev-custom-1", bundle.PublishedRevisionID)
	}

	// 7. DescribeForCaller emits unpublished warnings for draft decision-table / custom business-rule steps,
	//    and no warning for published ones.
	wf := &wftypes.Workflow{
		ID:   "wf-1",
		Kind: "workflow",
		Nodes: []wftypes.Node{
			{
				ID:   "step-pub",
				Name: "Published table",
				Type: "decision-table",
				Inputs: []wftypes.Parameter{
					{Name: "tableId", Type: "string", Value: "dt-custom-ship"},
				},
			},
			{
				ID:   "step-draft",
				Name: "Draft table",
				Type: "decision-table",
				Inputs: []wftypes.Parameter{
					{Name: "tableId", Type: "string", Value: "dt-unpublished"},
				},
			},
			{
				ID:   "step-custom-pub",
				Name: "Published custom rule",
				Type: "business-rule",
				Inputs: []wftypes.Parameter{
					{Name: "ruleKey", Type: "string", Value: customKey},
				},
			},
			{
				ID:   "step-custom-draft",
				Name: "Draft custom rule",
				Type: "business-rule",
				Inputs: []wftypes.Parameter{
					{Name: "ruleKey", Type: "string", Value: "custom.unpublished_rule"},
				},
			},
		},
	}
	warnings := s.decisionTableWarnings(ctx, wf)
	if len(warnings) != 2 {
		t.Fatalf("expected 2 unpublished warnings (step-draft + step-custom-draft), got %d: %+v", len(warnings), warnings)
	}
	seen := map[string]bool{}
	for _, w := range warnings {
		if w.Code != wftypes.IssueDecisionTableUnpublished || w.Severity != wftypes.IssueSeverityWarning {
			t.Fatalf("unexpected warning: %+v", w)
		}
		seen[w.NodeID] = true
	}
	if !seen["step-draft"] || !seen["step-custom-draft"] {
		t.Fatalf("expected warnings on step-draft and step-custom-draft, got %+v", seen)
	}
}
