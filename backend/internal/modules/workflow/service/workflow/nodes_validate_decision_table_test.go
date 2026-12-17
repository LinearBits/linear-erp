package workflowsvc_test

import (
	"context"
	"testing"

	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestValidateGraph_DecisionTableAndBusinessRuleNodes(t *testing.T) {
	svc := workflowsvc.New(workflowsvc.Config{})
	ctx := context.Background()

	t.Run("accepts stored decision table id", func(t *testing.T) {
		issues, err := svc.ValidateGraph(ctx, []wftypes.Node{{
			ID:   "dt-1",
			Type: "decision-table",
			Inputs: []wftypes.Parameter{
				{Name: "tableId", Type: "string", Value: "11111111-1111-1111-1111-111111111111"},
				{Name: "input", Type: "json", Value: map[string]any{"amount": 100}},
			},
		}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range issues {
			if issue.Severity == wftypes.IssueSeverityError {
				t.Fatalf("unexpected error issue: %+v", issue)
			}
		}
	})

	t.Run("accepts legacy metadata.tableId without spurious missing_required_input warning", func(t *testing.T) {
		issues, err := svc.ValidateGraph(ctx, []wftypes.Node{{
			ID:       "dt-legacy",
			Type:     "decision-table",
			Metadata: map[string]string{"tableId": "11111111-1111-1111-1111-111111111111"},
			Inputs:   []wftypes.Parameter{{Name: "input", Type: "json", Value: map[string]any{}}},
		}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range issues {
			if issue.Field == "tableId" {
				t.Fatalf("legacy metadata.tableId should not emit tableId issue, got: %+v", issue)
			}
		}
	})

	t.Run("rejects resolved ref and synthetic table ids", func(t *testing.T) {
		for _, badRef := range []string{"draft:tbl-1", "rev:r1/tbl-1", "tpl:pricing.resolve", "platform-default", "tenant-default", "template-table"} {
			issues, err := svc.ValidateGraph(ctx, []wftypes.Node{{
				ID:   "dt-1",
				Type: "decision-table",
				Inputs: []wftypes.Parameter{
					{Name: "tableId", Type: "string", Value: badRef},
					{Name: "input", Type: "json", Value: map[string]any{}},
				},
			}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, issue := range issues {
				if issue.Code == wftypes.IssueInvalidDecisionTableRef && issue.Severity == wftypes.IssueSeverityError {
					found = true
				}
			}
			if !found {
				t.Fatalf("ref %q should produce %s error, got issues=%+v", badRef, wftypes.IssueInvalidDecisionTableRef, issues)
			}
		}
	})

	t.Run("rejects incoming edge targeting decision-table tableId", func(t *testing.T) {
		issues, err := svc.ValidateGraph(ctx, []wftypes.Node{
			{ID: "src", Type: "logic-input"},
			{ID: "dt-1", Type: "decision-table", Inputs: []wftypes.Parameter{{Name: "input", Type: "json", Value: map[string]any{}}}},
		}, []wftypes.Edge{
			{ID: "e1", Source: "src", SourceOutput: "data", Target: "dt-1", TargetInput: "tableId"},
		})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, issue := range issues {
			if issue.Code == wftypes.IssueInvalidDecisionTableRef && issue.Severity == wftypes.IssueSeverityError {
				found = true
			}
		}
		if !found {
			t.Fatalf("edge targeting tableId should fail validation, got %+v", issues)
		}
	})

	t.Run("validates business-rule keys (built-in, custom, unknown, process)", func(t *testing.T) {
		// Built-in rule & custom key pass.
		for _, goodKey := range []string{"sales.credit_check", "budgeting.overage_policy", "custom.shipping_tier"} {
			issues, err := svc.ValidateGraph(ctx, []wftypes.Node{{
				ID:     "br-1",
				Type:   "business-rule",
				Inputs: []wftypes.Parameter{{Name: "ruleKey", Type: "string", Value: goodKey}},
			}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, issue := range issues {
				if issue.Severity == wftypes.IssueSeverityError {
					t.Fatalf("ruleKey %q unexpectedly failed validation: %+v", goodKey, issue)
				}
			}
		}

		// Unknown key and multi-step process rule fail.
		for _, badKey := range []string{"does.not_exist", "custom..invalid", "approval.route"} {
			issues, err := svc.ValidateGraph(ctx, []wftypes.Node{{
				ID:     "br-1",
				Type:   "business-rule",
				Inputs: []wftypes.Parameter{{Name: "ruleKey", Type: "string", Value: badKey}},
			}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, issue := range issues {
				if issue.Code == wftypes.IssueInvalidBusinessRule && issue.Severity == wftypes.IssueSeverityError {
					found = true
				}
			}
			if !found {
				t.Fatalf("ruleKey %q should produce %s error, got %+v", badKey, wftypes.IssueInvalidBusinessRule, issues)
			}
		}
	})
}
