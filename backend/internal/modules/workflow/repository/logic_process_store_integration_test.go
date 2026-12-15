//go:build integration

package repository

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestLogicProcessRunCheckpoints_Integration walks a run through two step
// checkpoints on PostgreSQL: each writes only its step (merged into
// node_outputs, appended to the trace's steps), the pinned graph written at
// create stays in its own column, and a read puts the whole run back together.
func TestLogicProcessRunCheckpoints_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	bypass := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, bypass)
	var tenantID, companyID string
	if err := pool.QueryRow(bypass, `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	scoped := tenant.WithScope(bypass, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString()})
	store := NewLogicStore(pool)
	logicKey := "it.process." + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM logic_process_runs WHERE logic_key = $1`, logicKey)
	})

	now := time.Now().UTC().Truncate(time.Microsecond)
	pinned := wftypes.ProcessRunCheckpoint{
		Nodes:      []wftypes.Node{{ID: "a", Type: "logic-input"}, {ID: "b", Type: "logic-output"}},
		Edges:      []wftypes.Edge{{Source: "a", SourceOutput: "out", Target: "b", TargetInput: "in"}},
		WorkflowID: "wf-it",
	}
	run := &ProcessRunRecord{
		ID: uuid.NewString(), LogicKey: logicKey, Status: "pending",
		Input: map[string]any{}, NodeOutputs: map[string]map[string]any{}, Trace: map[string]any{"mode": "process"},
		Checkpoint: pinned, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateLogicProcessRun(scoped, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	run.Status = "running"
	if err := store.UpdateLogicProcessRun(scoped, run); err != nil {
		t.Fatalf("claim run: %v", err)
	}

	for i, nodeID := range []string{"a", "b"} {
		prev := run.UpdatedAt
		run.UpdatedAt = prev.Add(time.Second)
		run.StepIndex = i + 1
		run.Checkpoint.Skipped = append(run.Checkpoint.Skipped, "skipped-"+nodeID)
		step := wftypes.ProcessRunStep{NodeID: nodeID, Outputs: map[string]any{"n": float64(i)},
			Trace: map[string]any{"node_id": nodeID, "status": "completed"}}
		owned, err := store.CheckpointLogicProcessRun(scoped, run, prev, step)
		if err != nil || !owned {
			t.Fatalf("checkpoint %s: owned=%v err=%v", nodeID, owned, err)
		}
	}

	read, err := store.GetLogicProcessRun(scoped, run.ID)
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	if read.StepIndex != 2 || !reflect.DeepEqual(read.NodeOutputs, map[string]map[string]any{"a": {"n": float64(0)}, "b": {"n": float64(1)}}) {
		t.Fatalf("step index %d, node outputs %v", read.StepIndex, read.NodeOutputs)
	}
	steps, _ := read.Trace["steps"].([]any)
	if len(steps) != 2 || steps[1].(map[string]any)["node_id"] != "b" || read.Trace["mode"] != "process" {
		t.Fatalf("trace = %v", read.Trace)
	}
	if !reflect.DeepEqual(read.Checkpoint.Nodes, pinned.Nodes) || read.Checkpoint.WorkflowID != "wf-it" ||
		!reflect.DeepEqual(read.Checkpoint.Skipped, []string{"skipped-a", "skipped-b"}) {
		t.Fatalf("checkpoint = %+v", read.Checkpoint)
	}
	var traceHasGraph bool
	if err := pool.QueryRow(bypass, `SELECT trace->'checkpoint' ? 'nodes' FROM logic_process_runs WHERE id = $1`, run.ID).Scan(&traceHasGraph); err != nil {
		t.Fatal(err)
	}
	if traceHasGraph {
		t.Fatal("the trace column carries the pinned graph")
	}

	// A checkpoint of a run another worker reclaimed writes nothing.
	owned, err := store.CheckpointLogicProcessRun(scoped, run, now, wftypes.ProcessRunStep{NodeID: "c", Trace: map[string]any{}})
	if err != nil || owned {
		t.Fatalf("stale checkpoint: owned=%v err=%v", owned, err)
	}
}
