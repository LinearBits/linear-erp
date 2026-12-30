package workflowsvc

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var fromFailed = wftypes.RetryExecutionRequest{From: wftypes.RetryFromFailed}

// failedAtB is a run of t -> a -> b -> c that failed at b, on a service whose
// step b works again.
func failedAtB(t *testing.T) (*liveRun, *wftypes.WorkflowExecution) {
	t.Helper()
	a := step("a")
	a.Inputs = []wftypes.Parameter{{Name: "total", Value: 12.5}}
	trigger := wftypes.Node{ID: "t", Type: "receive-erp-event", Metadata: map[string]string{"step": "t"}}
	nodeList, edges := chain(trigger, a, step("b"), step("c"))
	live := newLiveRun(t, nodeList, edges)
	live.log.setDown("b", true)
	failed, err := live.svc.ExecuteAsync(userCtx(), "wf-1", map[string]any{"region": "eu"})
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	stored := live.repo.stored(failed.ID)
	want := map[string]string{
		"t": wftypes.StatusCompleted, "a": wftypes.StatusCompleted, "b": wftypes.StatusError, "c": wftypes.StatusSkipped,
	}
	if stored.Status != wftypes.StatusError || !reflect.DeepEqual(statuses(stored.NodeExecutions), want) {
		t.Fatalf("first run = %s %v", stored.Status, statuses(stored.NodeExecutions))
	}
	live.log.setDown("b", false)
	live.log.reset()
	return live, stored
}

// refusal returns the reason and step a refused resume names.
func refusal(t *testing.T, err error) (reason, nodeID string) {
	t.Helper()
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
		t.Fatalf("error = %v, want a 409", err)
	}
	details, _ := appErr.Details.(map[string]any)
	reason, _ = details["reason"].(string)
	nodeID, _ = details["nodeId"].(string)
	return reason, nodeID
}

// A retry from the failed step keeps the steps the run completed, with their
// results, and resumes at the step that failed. Before, a retry could only
// run every step again, repeating the side effects of the ones that worked.
func TestRetryFromTheFailedStep(t *testing.T) {
	live, failed := failedAtB(t)

	retry, err := live.svc.RetryExecution(userCtx(), failed.ID, fromFailed)
	if err != nil {
		t.Fatalf("RetryExecution: %v", err)
	}
	waitForRuns(t, live.svc)

	for id, want := range map[string]int{"t": 0, "a": 0, "b": 1, "c": 1} {
		if got := live.log.ran(id); got != want {
			t.Fatalf("step %s ran %d times in the retry, want %d", id, got, want)
		}
	}
	stored := live.repo.stored(retry.ID)
	if stored.Status != wftypes.StatusCompleted || stored.RetryOf != failed.ID || stored.Mode != wftypes.ExecutionModeRetry {
		t.Fatalf("retry = %s (%s) retryOf=%q mode=%q", stored.Status, stored.Error, stored.RetryOf, stored.Mode)
	}
	byID := map[string]wftypes.NodeExecution{}
	for _, node := range stored.NodeExecutions {
		byID[node.NodeID] = node
	}
	for _, id := range []string{"t", "a"} {
		if byID[id].Status != wftypes.StatusCompleted || byID[id].ReusedFrom != failed.ID {
			t.Fatalf("%s = %+v, want it kept from the failed run", id, byID[id])
		}
	}
	for _, id := range []string{"b", "c"} {
		if byID[id].Status != wftypes.StatusCompleted || byID[id].ReusedFrom != "" || byID[id].StartedAt == nil {
			t.Fatalf("%s = %+v, want it run now", id, byID[id])
		}
	}
	if byID["a"].Outputs["total"] != 12.5 {
		t.Fatalf("a's kept result = %#v", byID["a"].Outputs)
	}
	// The watchers are told which steps were kept like any other finished step.
	if got := merged(live.feed.of(retry.ID)); got["a"] != wftypes.StatusCompleted || got["c"] != wftypes.StatusCompleted {
		t.Fatalf("watchers heard %v", got)
	}
}

// A retry from the start, which is the default, runs every step again.
func TestRetryFromTheStartRunsEverything(t *testing.T) {
	for name, req := range map[string]wftypes.RetryExecutionRequest{
		"default": {}, "explicit": {From: wftypes.RetryFromStart},
	} {
		t.Run(name, func(t *testing.T) {
			live, failed := failedAtB(t)
			retry, err := live.svc.RetryExecution(userCtx(), failed.ID, req)
			if err != nil {
				t.Fatal(err)
			}
			waitForRuns(t, live.svc)
			for _, id := range []string{"t", "a", "b", "c"} {
				if live.log.ran(id) != 1 {
					t.Fatalf("step %s ran %d times, want 1", id, live.log.ran(id))
				}
			}
			for _, node := range live.repo.stored(retry.ID).NodeExecutions {
				if node.ReusedFrom != "" {
					t.Fatalf("%s was kept in a retry from the start", node.NodeID)
				}
			}
		})
	}
}

// A step the failed run completed is kept only when nothing upstream of it
// runs again, also when the step between them is skipped in both runs:
//
//	t -> a (down at first) -"never"-> b -> c
//	t -> d ------------------------------> c    c reads who answered at a
//
// While a is down, b is skipped because of it and c runs on d alone. In the
// retry a answers and b is skipped again, for want of its branch. The retry
// used to keep c with what it had read while a was down, and ended completed
// with a result no run of the workflow produces.
func TestRetryFromTheFailedStep_RunsAStepAgainWhenAStepUpstreamOfItRanAgain(t *testing.T) {
	trigger := wftypes.Node{ID: "t", Type: "receive-erp-event", Metadata: map[string]string{"step": "t"}}
	c := step("c")
	c.Inputs = []wftypes.Parameter{{Name: "seen", Value: `{{ node["a"].outputs.by }}`}}
	live := newLiveRun(t, []wftypes.Node{trigger, step("a"), step("b"), step("d"), c}, []wftypes.Edge{
		{Source: "t", Target: "a"},
		{Source: "a", Target: "b", SourceOutput: "never"},
		{Source: "t", Target: "d"},
		{Source: "b", Target: "c"},
		{Source: "d", Target: "c"},
	})
	live.log.setDown("a", true)
	failed, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	first := live.repo.stored(failed.ID)
	want := map[string]string{
		"t": wftypes.StatusCompleted, "a": wftypes.StatusError, "b": wftypes.StatusSkipped,
		"d": wftypes.StatusCompleted, "c": wftypes.StatusCompleted,
	}
	if first.Status != wftypes.StatusError || !reflect.DeepEqual(statuses(first.NodeExecutions), want) {
		t.Fatalf("first run = %s %v", first.Status, statuses(first.NodeExecutions))
	}
	live.log.setDown("a", false)
	live.log.reset()

	retry, err := live.svc.RetryExecution(userCtx(), failed.ID, fromFailed)
	if err != nil {
		t.Fatalf("RetryExecution: %v", err)
	}
	waitForRuns(t, live.svc)

	for id, want := range map[string]int{"t": 0, "a": 1, "b": 0, "d": 0, "c": 1} {
		if got := live.log.ran(id); got != want {
			t.Fatalf("step %s ran %d times in the retry, want %d", id, got, want)
		}
	}
	stored := live.repo.stored(retry.ID)
	if stored.Status != wftypes.StatusCompleted {
		t.Fatalf("retry = %s (%s)", stored.Status, stored.Error)
	}
	byID := map[string]wftypes.NodeExecution{}
	for _, node := range stored.NodeExecutions {
		byID[node.NodeID] = node
	}
	if reader := byID["c"]; reader.ReusedFrom != "" || reader.Outputs["seen"] != "a" || len(reader.Warnings) != 0 {
		t.Fatalf("c = reusedFrom %q, outputs %v, warnings %v; want it run again and read a's answer",
			reader.ReusedFrom, reader.Outputs, reader.Warnings)
	}
	if byID["b"].Status != wftypes.StatusSkipped || byID["d"].ReusedFrom != failed.ID {
		t.Fatalf("b = %s, d reusedFrom %q; want b skipped again and d kept", byID["b"].Status, byID["d"].ReusedFrom)
	}
}

// What may change between the failed run and its retry from the failed step:
// the step that failed and the steps after it (fixing them is why one
// retries), and how any step is presented on the canvas. A step whose result
// is to be kept, or a step it depends on, may not: the result would no longer
// be the result of the workflow as it is. Such a retry is refused with the
// reason instead of silently running the step again.
func TestRetryFromTheFailedStep_WhatMayHaveChanged(t *testing.T) {
	edit := func(live *liveRun, change func(nodes []wftypes.Node) []wftypes.Node) {
		wf := live.repo.workflows["wf-1"]
		wf.Nodes = change(append([]wftypes.Node(nil), wf.Nodes...))
	}
	for _, tc := range []struct {
		name   string
		change func(nodes []wftypes.Node) []wftypes.Node
		// reason and step of the refusal; "" means the retry is accepted.
		reason, step string
	}{
		{"the failed step was fixed", func(nodes []wftypes.Node) []wftypes.Node {
			nodes[2].Inputs = []wftypes.Parameter{{Name: "retries", Value: 3.0}}
			return nodes
		}, "", ""},
		{"a step after it was edited", func(nodes []wftypes.Node) []wftypes.Node {
			nodes[3].Metadata = map[string]string{"step": "c", "timeoutMs": "5000"}
			return nodes
		}, "", ""},
		{"a kept step was moved and renamed", func(nodes []wftypes.Node) []wftypes.Node {
			nodes[1].Position = wftypes.Position{X: 400, Y: 80}
			nodes[1].Name, nodes[1].Description = "Totals", "Sum the lines"
			nodes[1].Data = map[string]any{"title": "Totals", "note": "moved"}
			return nodes
		}, "", ""},
		{"a kept step was reconfigured", func(nodes []wftypes.Node) []wftypes.Node {
			nodes[1].Inputs = []wftypes.Parameter{{Name: "total", Value: 99.0}}
			return nodes
		}, ResumeRefusedWorkflowChanged, "a"},
		{"a step a kept step depends on was reconfigured", func(nodes []wftypes.Node) []wftypes.Node {
			nodes[0].Inputs = []wftypes.Parameter{{Name: "eventName", Value: "order.created"}}
			return nodes
		}, ResumeRefusedWorkflowChanged, "t"},
		{"a kept step was removed", func(nodes []wftypes.Node) []wftypes.Node {
			return append(nodes[:1:1], nodes[2:]...)
		}, ResumeRefusedWorkflowChanged, "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live, failed := failedAtB(t)
			edit(live, tc.change)
			before := len(live.repo.executions)

			retry, err := live.svc.RetryExecution(userCtx(), failed.ID, fromFailed)
			if tc.reason != "" {
				if reason, step := refusal(t, err); reason != tc.reason || step != tc.step {
					t.Fatalf("refused for %q at %q, want %q at %q", reason, step, tc.reason, tc.step)
				}
				if len(live.repo.executions) != before {
					t.Fatal("a refused retry left a run behind")
				}
				return
			}
			if err != nil {
				t.Fatalf("RetryExecution: %v", err)
			}
			waitForRuns(t, live.svc)
			if live.log.ran("a") != 0 || live.log.ran("b") != 1 {
				t.Fatalf("a ran %d times, b %d times", live.log.ran("a"), live.log.ran("b"))
			}
			if stored := live.repo.stored(retry.ID); stored.Status != wftypes.StatusCompleted {
				t.Fatalf("retry = %s (%s)", stored.Status, stored.Error)
			}
		})
	}
}

// Run history masks credentials. A kept step whose stored result holds a mask
// would hand the mask to the next step in place of the real value, so such a
// run can only be retried from the start.
//
// The results are masked here the way the store masks them. A credential
// inside a URL is masked in percent-encoded form, which the check used to
// miss: the next step then received "...&sig=%5BREDACTED%5D" as the link.
func TestRetryFromTheFailedStep_RefusesMaskedResults(t *testing.T) {
	results := map[string]map[string]any{
		"a credential":       {"session": map[string]any{"token": "tok_4eC39HqLyjWDarjtT1zdp7dc"}},
		"a signed URL":       {"download": "https://files.example.com/report.pdf?expires=1700000000&sig=abcdef0123456789"},
		"a URL with a login": {"endpoint": "https://user:hunter2hunter2@api.example.com/v1"},
		"a list of links":    {"links": []any{"https://cdn.example.com/a", "https://cdn.example.com/b?X-Amz-Signature=0123abcd"}},
	}
	for name, outputs := range results {
		t.Run(name, func(t *testing.T) {
			live, failed := failedAtB(t)
			stored := live.repo.executions[failed.ID]
			for i, node := range stored.NodeExecutions {
				if node.NodeID == "a" {
					stored.NodeExecutions[i].Outputs, _ = redact.Value(outputs).(map[string]any)
				}
			}
			_, err := live.svc.RetryExecution(userCtx(), failed.ID, fromFailed)
			if reason, step := refusal(t, err); reason != ResumeRefusedMaskedResults || step != "a" {
				t.Fatalf("refused for %q at %q", reason, step)
			}
			if live.log.ran("b") != 0 {
				t.Fatal("the refused retry ran a step")
			}
		})
	}
}

func TestRetryFromTheFailedStep_OtherRefusals(t *testing.T) {
	t.Run("a run without its workflow snapshot", func(t *testing.T) {
		live, failed := failedAtB(t)
		live.repo.executions[failed.ID].Definition = nil
		_, err := live.svc.RetryExecution(userCtx(), failed.ID, fromFailed)
		if reason, _ := refusal(t, err); reason != ResumeRefusedNoDefinition {
			t.Fatalf("refused for %q", reason)
		}
	})
	t.Run("a run of the event trigger queue", func(t *testing.T) {
		live, _ := failedAtB(t)
		live.log.setDown("b", true)
		ctx := systemCtx()
		origin := events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1}
		if err := live.svc.QueueERPTrigger(ctx, "wf-1", *saleCreated(), origin, "sale.created:s-1"); err != nil {
			t.Fatal(err)
		}
		row, err := live.repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns)
		if err != nil || row == nil {
			t.Fatalf("claim = %v, %v", row, err)
		}
		if err := live.svc.runQueuedERPTrigger(ctx, row); err != nil {
			t.Fatal(err)
		}
		waitForRuns(t, live.svc)
		_, err = live.svc.RetryExecution(userCtx(), row.ID, fromFailed)
		if reason, _ := refusal(t, err); reason != ResumeRefusedQueuedRun {
			t.Fatalf("refused for %q", reason)
		}
		// From the start it goes back through the queue, as before.
		if _, err := live.svc.RetryExecution(userCtx(), row.ID, wftypes.RetryExecutionRequest{}); err != nil {
			t.Fatalf("retry from the start: %v", err)
		}
	})
	t.Run("an unknown start point", func(t *testing.T) {
		live, failed := failedAtB(t)
		_, err := live.svc.RetryExecution(userCtx(), failed.ID, wftypes.RetryExecutionRequest{From: "middle"})
		if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Fatalf("error = %v, want a 422", err)
		}
	})
}

// A step's lineage covers what a run reads from it and from everything
// upstream of it, and nothing else.
func TestStepLineage(t *testing.T) {
	base := func() ([]wftypes.Node, []wftypes.Edge) {
		return []wftypes.Node{
				{ID: "t", Type: "receive-erp-event", Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}}},
				{ID: "a", Type: "step", Metadata: map[string]string{"step": "a"}},
				{ID: "b", Type: "step"},
				{ID: "side", Type: "step"},
				{ID: "note", Type: "sticky-note"},
			}, []wftypes.Edge{
				{Source: "t", Target: "a", SourceOutput: "payload", TargetInput: "record"},
				{Source: "a", Target: "b"},
				{Source: "t", Target: "side"},
			}
	}
	nodeList, edges := base()
	reference := stepLineage(nodeList, edges)
	if len(reference) != 4 || reference["note"] != "" {
		t.Fatalf("lineage covers the executable steps only: %v", reference)
	}
	for _, tc := range []struct {
		name    string
		change  func(nodes []wftypes.Node, edges []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge)
		changed []string
	}{
		{"presentation", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			n[1].Name, n[1].Icon, n[1].Position = "Renamed", "star", wftypes.Position{X: 9}
			n[1].Data = map[string]any{"title": "x"}
			e[0].ID, e[0].Label = "edge-1", "then"
			n[2].Metadata = map[string]string{}
			return n, e
		}, nil},
		{"a note added", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			return append(n, wftypes.Node{ID: "note-2", Type: "sticky-note"}), e
		}, nil},
		{"an input of the trigger", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			n[0].Inputs = []wftypes.Parameter{{Name: "eventName", Value: "order.created"}}
			return n, e
		}, []string{"t", "a", "b", "side"}},
		{"a setting in the middle", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			n[1].Metadata = map[string]string{"step": "a", "timeoutMs": "900"}
			return n, e
		}, []string{"a", "b"}},
		{"a credential", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			n[2].CredentialID = "cred-1"
			return n, e
		}, []string{"b"}},
		{"the port an edge delivers to", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			e[0].TargetInput = "other"
			return n, e
		}, []string{"a", "b"}},
		{"a new edge into a step", func(n []wftypes.Node, e []wftypes.Edge) ([]wftypes.Node, []wftypes.Edge) {
			return n, append(e, wftypes.Edge{Source: "side", Target: "b"})
		}, []string{"b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodeList, edges := base()
			got := stepLineage(tc.change(nodeList, edges))
			var changed []string
			for _, id := range []string{"t", "a", "b", "side"} {
				if got[id] != reference[id] {
					changed = append(changed, id)
				}
			}
			if !reflect.DeepEqual(changed, tc.changed) {
				t.Fatalf("changed lineage of %v, want %v", changed, tc.changed)
			}
		})
	}
	// A graph with a cycle has no order, so nothing in it can be kept.
	if cyclic := stepLineage(nodeList, append(edges, wftypes.Edge{Source: "b", Target: "a"})); cyclic != nil {
		t.Fatalf("a cyclic graph has lineage %v", cyclic)
	}
}
