package workflowsvc

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// oneRecord is the ERP as a run reads it: one sales order, or none the person
// may read.
type oneRecord struct {
	nodes.EntityCRUD
	order map[string]any
}

func (r *oneRecord) Get(_ context.Context, entityType, entityID string) (map[string]any, error) {
	if r.order == nil || entityType != "SalesOrder" || entityID != "so-1" {
		return nil, errors.New("not allowed")
	}
	return r.order, nil
}

// orderRun is a workflow started by hand whose step reads its order.
func orderRun(t *testing.T, erp *oneRecord) *liveRun {
	t.Helper()
	tell := step("tell")
	tell.Inputs = []wftypes.Parameter{
		{Name: "total", Value: "{{entity.total}}"}, {Name: "id", Value: "{{entity.id}}"}, {Name: "name", Value: "{{entity.name}}"},
		{Name: "area", Value: "{{entity.custom_fields.area}}"},
	}
	start := wftypes.Node{ID: "t", Type: "receive-erp-event", Metadata: map[string]string{"step": "t"}}
	nodeList, edges := chain(start, tell)
	live := newLiveRun(t, nodeList, edges)
	live.svc.cfg.EnvForContext = func(context.Context) nodes.Env { return nodes.Env{CRUD: erp} }
	return live
}

func told(t *testing.T, run *wftypes.WorkflowExecution) map[string]any {
	t.Helper()
	for _, node := range run.NodeExecutions {
		if node.NodeID == "tell" {
			return node.Inputs
		}
	}
	t.Fatalf("the step did not run: %+v", run.NodeExecutions)
	return nil
}

// Somebody opens a sales order and starts a workflow for it. The run belongs to
// that order, whichever way the start names it, and its steps read the order
// without a step that looks it up.
func TestARunStartedForARecordReadsIt(t *testing.T) {
	for name, params := range map[string]map[string]any{
		"from the page of the record": {"entity_type": "SalesOrder", "entity_id": "so-1"},
		"from the list of workflows":  {"entityType": "SalesOrder", "entityId": " so-1 "},
	} {
		t.Run(name, func(t *testing.T) {
			erp := &oneRecord{order: map[string]any{"id": "so-1", "order_number": "SO-7", "total": 120.5, "custom_fields": map[string]any{"area": "North"}}}
			live := orderRun(t, erp)
			started, err := live.svc.ExecuteAsync(userCtx(), "wf-1", params)
			if err != nil {
				t.Fatal(err)
			}
			waitForRuns(t, live.svc)
			run := live.repo.stored(started.ID)
			if run.EntityType != "SalesOrder" || run.EntityID != "so-1" || run.Input.Parameters[RunRecordNameParam] != "SO-7" {
				t.Fatalf("the run is about %q %q, called %v", run.EntityType, run.EntityID, run.Input.Parameters[RunRecordNameParam])
			}
			if got := told(t, run); got["total"] != 120.5 || got["id"] != "so-1" || got["name"] != "SO-7" || got["area"] != "North" {
				t.Fatalf("the step read %v", got)
			}
		})
	}
}

// A run that is repeated reads the order as it was at its start, as the run of
// an event does.
func TestARepeatedRunReadsTheRecordItStartedWith(t *testing.T) {
	erp := &oneRecord{order: map[string]any{"id": "so-1", "total": 120.5}}
	live := orderRun(t, erp)
	live.log.setDown("tell", true)
	failed, err := live.svc.ExecuteAsync(userCtx(), "wf-1", map[string]any{"entity_type": "SalesOrder", "entity_id": "so-1"})
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	live.log.setDown("tell", false)
	erp.order = map[string]any{"id": "so-1", "total": 9.0}

	again := func(total float64) {
		t.Helper()
		retry, err := live.svc.RetryExecution(userCtx(), failed.ID, wftypes.RetryExecutionRequest{})
		if err != nil {
			t.Fatal(err)
		}
		waitForRuns(t, live.svc)
		if got := told(t, live.repo.stored(retry.ID)); got["total"] != total {
			t.Fatalf("the repeated run read %v, want %v", got, total)
		}
	}
	again(120.5)
	// What it started with was not kept: it reads the order as it is now.
	live.svc.cfg.TriggerVault = nil
	again(9.0)
}

// A record the person may not read stays closed: the run starts, and knows no
// more of it than its id.
func TestARunKeepsAClosedRecordClosed(t *testing.T) {
	live := orderRun(t, &oneRecord{})
	started, err := live.svc.ExecuteAsync(userCtx(), "wf-1", map[string]any{"entity_type": "SalesOrder", "entity_id": "so-1"})
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	run := live.repo.stored(started.ID)
	if got := told(t, run); run.EntityID != "so-1" || got["id"] != "so-1" || got["total"] != nil {
		t.Fatalf("the run of %q read %v", run.EntityID, got)
	}
}
