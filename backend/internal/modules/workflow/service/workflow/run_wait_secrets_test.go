package workflowsvc

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// oneWait is a RunWaitStore for a single parked run.
type oneWait struct {
	RunWaitStore
	wait *wftypes.RunWait
}

func (o *oneWait) InsertRunWait(_ context.Context, w *wftypes.RunWait) error {
	o.wait = w
	return nil
}

// Run history masks credentials, and a run that waits is rebuilt from it. The
// steps after the wait must still get the token an earlier step fetched, while
// neither the history nor the waiting record shows it.
func TestResumedRunStillHasTheSecretsItsStepsProduced(t *testing.T) {
	login := step("login")
	login.Inputs = []wftypes.Parameter{
		{Name: "access_token", Value: "tok-live-12345"},
		{Name: "card", Value: "safe-code-67890"},
	}
	login.Outputs = []wftypes.Parameter{{Name: "card", Type: "secret"}}
	use := func(id string) wftypes.Node {
		node := step(id)
		node.Inputs = []wftypes.Parameter{
			{Name: "note", Value: `{{ node["login"].outputs.access_token }}`},
			{Name: "code", Value: `{{ node["login"].outputs.card }}`},
		}
		return node
	}
	pause := func(id string) wftypes.Node { return wftypes.Node{ID: id, Type: "pause"} }
	nodeList, edges := chain(login, pause("wait1"), use("between"), pause("wait2"), use("last"))
	live := newLiveRun(t, nodeList, edges)
	waits := &oneWait{}
	live.svc.cfg.Waits = waits
	live.svc.cfg.RunInTx = func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

	run := runTest(t, live.svc, userCtx(), nil)
	for _, waitsAt := range []string{"wait1", "wait2"} {
		row := live.repo.stored(run.ID)
		if row.Status != wftypes.StatusWaiting || waits.wait.NodeID != waitsAt {
			t.Fatalf("run = %s %q, want it waiting at %s", row.Status, row.Error, waitsAt)
		}
		// What the store keeps of a run.
		for i := range row.NodeExecutions {
			ne := &row.NodeExecutions[i]
			ne.Inputs, _ = redact.Value(ne.Inputs).(map[string]any)
			ne.Outputs, _ = redact.Value(ne.Outputs).(map[string]any)
		}
		row.Status = wftypes.StatusExecuting
		live.repo.mu.Lock()
		live.repo.executions[row.ID] = row
		live.repo.mu.Unlock()
		if live.svc.reserveRunSlots(1) != 1 {
			t.Fatal("no free worker slot")
		}
		live.svc.resumeClaimed(context.Background(), *waits.wait)
		waitForRuns(t, live.svc)
	}

	got := live.repo.stored(run.ID)
	if got.Status != wftypes.StatusCompleted {
		t.Fatalf("run = %s %q, want completed", got.Status, got.Error)
	}
	for _, id := range []string{"between", "last"} {
		live.log.mu.Lock()
		seen := live.log.inputs[id]
		live.log.mu.Unlock()
		if seen["note"] != "tok-live-12345" || seen["code"] != "safe-code-67890" {
			t.Errorf("step %s received %v, want the real token and code", id, seen)
		}
	}
	for _, ne := range got.NodeExecutions {
		for _, record := range []map[string]any{ne.Inputs, ne.Outputs} {
			for name, value := range record {
				if text, _ := value.(string); strings.Contains(text, "safe-code-67890") && ne.NodeID != "login" {
					t.Errorf("record of %s shows the secret in %q", ne.NodeID, name)
				}
			}
		}
	}
}
