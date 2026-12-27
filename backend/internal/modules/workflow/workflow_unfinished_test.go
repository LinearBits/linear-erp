package workflow

import (
	"context"
	"errors"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestMayRun_RefusesAStepThatCanNeverWork(t *testing.T) {
	svc := newUnitService()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	refused := func(t *testing.T, inputs ...wftypes.Parameter) []wftypes.GraphIssue {
		t.Helper()
		wf := startsOn("customer.created", "")
		wf.Name = "Ask first"
		wf.Nodes = append(wf.Nodes, wftypes.Node{ID: "ask", Type: "workflow-request-approval", Inputs: inputs})
		wf.Edges = []wftypes.Edge{{ID: "e1", Source: "start", Target: "ask"}}
		if err := svc.workflowSvc().ValidateWorkflowDefinition(ctx, wf); err != nil {
			t.Fatalf("the draft cannot be saved: %v", err)
		}
		err := svc.mayRun(ctx, wf)
		if err == nil {
			return nil
		}
		var refusal *apperr.AppError
		if !errors.As(err, &refusal) || refusal.Status != 422 {
			t.Fatalf("refused with %v", err)
		}
		details, _ := refusal.Details.(map[string]any)
		issues, _ := details["issues"].([]wftypes.GraphIssue)
		return issues
	}
	title, role := wftypes.Parameter{Name: "title", Value: "May {{entity.full_name}} buy on account?"}, wftypes.Parameter{Name: "approverRole", Value: "manager"}

	if issues := refused(t, title, role); len(issues) > 0 {
		t.Fatalf("a complete step is refused: %+v", issues)
	}
	for field, inputs := range map[string][]wftypes.Parameter{
		"approverRole": {title},
		"title":        {role},
		"message":      {title, role, {Name: "message", Value: "{{ entity. }}"}},
	} {
		if issues := refused(t, inputs...); len(issues) != 1 || issues[0].NodeID != "ask" || issues[0].Field != field || issues[0].Severity != wftypes.IssueSeverityError {
			t.Errorf("without a right %s: %+v", field, issues)
		}
	}
}
