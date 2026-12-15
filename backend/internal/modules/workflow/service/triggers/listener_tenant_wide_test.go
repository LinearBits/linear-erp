package triggers

import (
	"context"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// scopeRecorder records the company each run was queued in.
type scopeRecorder struct {
	*fixedTriggers
	mu    sync.Mutex
	scope map[string]string
	data  map[string]string
}

func (s *scopeRecorder) QueueERPTrigger(ctx context.Context, workflowID string, td nodes.ERPTriggerData, _ events.WorkflowOrigin, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scope[workflowID] = tenant.FromContext(ctx).CompanyID
	s.data[workflowID] = td.CompanyID
	return nil
}

// A sign-in is refused before a company is chosen: the event names the
// tenant only, and each company's workflow on it runs in its own company.
func TestEventListener_TenantWideEventRunsEachCompanysWorkflow(t *testing.T) {
	runner := &scopeRecorder{
		fixedTriggers: &fixedTriggers{version: "v1", triggers: []EventTrigger{
			{WorkflowID: "noor-alert", EventName: string(events.AuthLoginFailed), CompanyID: "noor"},
			{WorkflowID: "totsy-alert", EventName: string(events.AuthLoginFailed), CompanyID: "totsy"},
		}},
		scope: map[string]string{},
		data:  map[string]string{},
	}
	el := enabledListener(runner)
	if err := el.handleEvent(context.Background(), events.Event{Type: events.AuthLoginFailed, TenantID: "t1"}); err != nil {
		t.Fatal(err)
	}
	for workflow, company := range map[string]string{"noor-alert": "noor", "totsy-alert": "totsy"} {
		if runner.scope[workflow] != company || runner.data[workflow] != company {
			t.Fatalf("%s ran in company %q (trigger data %q), want %q", workflow, runner.scope[workflow], runner.data[workflow], company)
		}
	}
}
