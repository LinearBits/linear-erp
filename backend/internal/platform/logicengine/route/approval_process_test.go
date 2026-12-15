package route

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process/processtest"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func companyCtx(companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: companyID, UserID: "user-9"})
}

// linkedApproval is an approval request row waited for by a run started in ctx.
func linkedApproval(t *testing.T, ctx context.Context) (map[string]any, string) {
	t.Helper()
	res := EvaluateApprovalRoute(ctx, "expense", "exp-1", 500, "employee")
	if res.Process == nil {
		t.Fatal("the route did not leave a run waiting")
	}
	rawPayload := map[string]any{"used_logic": true}
	res.Process.AddTo(rawPayload)
	return map[string]any{
		"id": "apr-1", "entity_type": "expense", "entity_id": "exp-1", "status": "pending", "raw_payload": rawPayload,
	}, res.Process.RunID
}

// The run used to be started without the record it is about, and the request
// kept only its id: nothing could tell which step of which run a decision
// answers.
func TestEvaluateApprovalRoute_NamesTheWaitStepAndGivesTheRunItsRecord(t *testing.T) {
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "finance_manager"}

	res := EvaluateApprovalRoute(companyCtx("c1"), "expense", "exp-1", 500, "employee")

	want := &ApprovalProcess{RunID: "run-1", WaitNodeID: "wait", SignalName: "approval.decision"}
	if !reflect.DeepEqual(res.Process, want) {
		t.Fatalf("process = %+v, want %+v", res.Process, want)
	}
	if res.PrimaryApproverRole != "finance_manager" || res.AutoApprove || !res.UsedLogic {
		t.Fatalf("route = %+v", res)
	}
	input := runs.Input("run-1")
	if input["entity_id"] != "exp-1" || input["entity_type"] != "expense" || input["amount"] != float64(500) {
		t.Fatalf("run input = %v, want the record the run is about", input)
	}
}

func TestEvaluateApprovalRoute_RunThatFinishedWaitsForNobody(t *testing.T) {
	runs := processtest.Register(t)
	runs.StartOutput = map[string]any{"auto_approve": true, "primary_approver_role": "manager"}

	res := EvaluateApprovalRoute(companyCtx("c1"), "expense", "exp-1", 20, "employee")
	if !res.AutoApprove || res.Process != nil {
		t.Fatalf("route = %+v, want auto-approved without a waiting run", res)
	}
}

func TestDeliverApprovalDecision_AnswersTheWaitStepOfTheLinkedRun(t *testing.T) {
	for _, tc := range []struct {
		name     string
		decision ApprovalDecision
		want     map[string]any
	}{
		{
			name:     "approved",
			decision: ApprovalDecision{Status: ApprovalApproved, DecidedBy: "user-9"},
			want: map[string]any{
				"decision": "approved", "decided_by": "user-9",
				"approval_id": "apr-1", "entity_type": "expense", "entity_id": "exp-1",
			},
		},
		{
			name:     "rejected with a reason",
			decision: ApprovalDecision{Status: ApprovalRejected, Reason: " over budget ", DecidedBy: "user-9"},
			want: map[string]any{
				"decision": "rejected", "reason": "over budget", "decided_by": "user-9",
				"approval_id": "apr-1", "entity_type": "expense", "entity_id": "exp-1",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := processtest.Register(t)
			runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
			ctx := companyCtx("c1")
			approval, runID := linkedApproval(t, ctx)

			delivery, err := DeliverApprovalDecision(ctx, approval, tc.decision)
			if err != nil {
				t.Fatalf("DeliverApprovalDecision: %v", err)
			}
			if delivery == nil || delivery.Outcome != DeliveryResumed || delivery.Decision != tc.decision.Status {
				t.Fatalf("delivery = %+v, want the run resumed", delivery)
			}
			wantAnswer := &process.Answer{SignalName: "approval.decision", WaitNodeID: "wait", Payload: tc.want}
			if got := runs.Answer(runID); !reflect.DeepEqual(got, wantAnswer) {
				t.Fatalf("run was answered with %+v, want %+v", got, wantAnswer)
			}
			if got := runs.Status(runID); got != processtest.StatusPending {
				t.Fatalf("run status = %q, want pending (resumed)", got)
			}

			// A second delivery of the decision finds nothing to answer.
			again, err := DeliverApprovalDecision(ctx, approval, ApprovalDecision{Status: ApprovalRejected, DecidedBy: "user-2"})
			if err != nil || again.Outcome != DeliveryNotWaiting {
				t.Fatalf("second delivery = %+v err=%v, want not_waiting", again, err)
			}
			if got := runs.Answer(runID); !reflect.DeepEqual(got, wantAnswer) {
				t.Fatalf("second delivery changed the answer to %+v", got)
			}
		})
	}
}

func TestDeliverApprovalDecision_CancelledRequestCancelsTheRun(t *testing.T) {
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
	ctx := companyCtx("c1")
	approval, runID := linkedApproval(t, ctx)

	delivery, err := DeliverApprovalDecision(ctx, approval, ApprovalDecision{Status: ApprovalCancelled})
	if err != nil || delivery.Outcome != DeliveryCancelled {
		t.Fatalf("delivery = %+v err=%v, want cancelled", delivery, err)
	}
	if got := runs.Status(runID); got != processtest.StatusCancelled {
		t.Fatalf("run status = %q, want cancelled", got)
	}
}

// A run the decision can no longer reach is reported, never an error: the
// request is decided either way.
func TestDeliverApprovalDecision_RunThatCannotTakeTheDecisionIsAnOutcome(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		status   string
		decision string
		want     string
	}{
		{"run cancelled by an operator", companyCtx("c1"), processtest.StatusCancelled, ApprovalApproved, DeliveryNotWaiting},
		{"run failed", companyCtx("c1"), processtest.StatusError, ApprovalRejected, DeliveryNotWaiting},
		{"finished run cannot be cancelled", companyCtx("c1"), processtest.StatusSuccess, ApprovalCancelled, DeliveryNotWaiting},
		{"run of another company", companyCtx("c2"), processtest.StatusWaiting, ApprovalApproved, DeliveryNotFound},
		{"run of another company is not cancelled", companyCtx("c2"), processtest.StatusWaiting, ApprovalCancelled, DeliveryNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := processtest.Register(t)
			runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
			approval, runID := linkedApproval(t, companyCtx("c1"))
			runs.SetStatus(runID, tc.status)

			delivery, err := DeliverApprovalDecision(tc.ctx, approval, ApprovalDecision{Status: tc.decision})
			if err != nil {
				t.Fatalf("DeliverApprovalDecision: %v", err)
			}
			if delivery.Outcome != tc.want {
				t.Fatalf("outcome = %q, want %q", delivery.Outcome, tc.want)
			}
			if got := runs.Status(runID); got != tc.status || runs.Answer(runID) != nil {
				t.Fatalf("run changed: status=%q answer=%+v", got, runs.Answer(runID))
			}
		})
	}
}

func TestDeliverApprovalDecision_RequestWithoutARunDeliversNothing(t *testing.T) {
	processtest.Register(t)
	for name, approval := range map[string]map[string]any{
		"no raw payload":      {"id": "apr-1", "status": "approved"},
		"payload without run": {"id": "apr-1", "raw_payload": map[string]any{"used_logic": false}},
		"blank run id":        {"id": "apr-1", "raw_payload": map[string]any{"process_run_id": "  "}},
	} {
		t.Run(name, func(t *testing.T) {
			delivery, err := DeliverApprovalDecision(companyCtx("c1"), approval, ApprovalDecision{Status: ApprovalApproved})
			if delivery != nil || err != nil {
				t.Fatalf("delivery=%+v err=%v, want nothing to deliver", delivery, err)
			}
		})
	}
}

// A delivery that cannot be attempted must stop the decision: committing it
// would leave the run waiting for a request that is already closed.
func TestDeliverApprovalDecision_FailsWhenTheDeliveryCannotBeAttempted(t *testing.T) {
	approval := map[string]any{"id": "apr-1", "raw_payload": map[string]any{
		"process_run_id": "run-1", "process_wait_node_id": "wait", "process_wait_signal": "approval.decision",
	}}

	t.Run("no process runner", func(t *testing.T) {
		process.Register(nil)
		_, err := DeliverApprovalDecision(companyCtx("c1"), approval, ApprovalDecision{Status: ApprovalApproved})
		if !errors.Is(err, process.ErrNotRegistered) {
			t.Fatalf("err=%v, want the missing runner", err)
		}
	})
	t.Run("status that is not a decision", func(t *testing.T) {
		processtest.Register(t)
		if _, err := DeliverApprovalDecision(companyCtx("c1"), approval, ApprovalDecision{Status: "pending"}); err == nil {
			t.Fatal("a pending status was delivered as a decision")
		}
	})
}

func TestApprovalProcessOf_ReadsTheLinkFromStoredAndEncodedPayloads(t *testing.T) {
	want := &ApprovalProcess{RunID: "run-7", WaitNodeID: "wait", SignalName: "approval.decision"}
	encoded := `{"process_run_id":"run-7","process_wait_node_id":"wait","process_wait_signal":"approval.decision"}`
	for name, rawPayload := range map[string]any{
		"decoded": map[string]any{"process_run_id": "run-7", "process_wait_node_id": "wait", "process_wait_signal": "approval.decision"},
		"text":    encoded,
		"bytes":   []byte(encoded),
	} {
		t.Run(name, func(t *testing.T) {
			if got := ApprovalProcessOf(map[string]any{"raw_payload": rawPayload}); !reflect.DeepEqual(got, want) {
				t.Fatalf("link = %+v, want %+v", got, want)
			}
		})
	}
}

func TestApprovalDelivery_RawPayloadRecordsTheOutcomeBesideTheLink(t *testing.T) {
	stored := map[string]any{"used_logic": true, "process_run_id": "run-7"}
	approval := map[string]any{"raw_payload": stored}
	delivery := &ApprovalDelivery{Outcome: DeliveryResumed, Decision: ApprovalApproved}

	got := delivery.RawPayload(approval)

	recorded, _ := got["process_delivery"].(map[string]any)
	if got["process_run_id"] != "run-7" || got["used_logic"] != true || recorded["outcome"] != "resumed" || recorded["decision"] != "approved" || recorded["at"] == "" {
		t.Fatalf("raw payload = %v", got)
	}
	if _, changed := stored["process_delivery"]; changed {
		t.Fatal("the stored payload was changed in place")
	}
}

func TestApprovalProcessRelease_CancelsARunNobodyWillAnswer(t *testing.T) {
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
	ctx := companyCtx("c1")

	waiting := EvaluateApprovalRoute(ctx, "expense", "exp-1", 500, "employee").Process
	if err := waiting.Release(ctx); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if got := runs.Status(waiting.RunID); got != processtest.StatusCancelled {
		t.Fatalf("released run status = %q, want cancelled", got)
	}

	finished := EvaluateApprovalRoute(ctx, "expense", "exp-2", 500, "employee").Process
	runs.SetStatus(finished.RunID, processtest.StatusSuccess)
	if err := finished.Release(ctx); err != nil {
		t.Fatalf("releasing a finished run: %v", err)
	}
	var none *ApprovalProcess
	if err := none.Release(ctx); err != nil {
		t.Fatalf("releasing no run: %v", err)
	}
}

// countingExecutor is a rule runner that counts how often it is asked to
// evaluate: with a process runner registered it must never be.
type countingExecutor struct{ calls int }

func (e *countingExecutor) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	e.calls++
	return &runner.Result{Output: map[string]any{"auto_approve": false, "primary_approver_role": "cfo"}}, nil
}

func (*countingExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*countingExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The rule used to be evaluated twice per submission: by the process run and
// again by the rule runner, to read the approvers. The waiting run reports
// what it decided before its wait step, and that decision is recorded on the
// record like any other rule's.
func TestEvaluateApprovalRoute_EvaluatesTheRuleOnceAndRecordsTheDecision(t *testing.T) {
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "finance_manager", "secondary_approver_role": "cfo"}
	runs.Source, runs.Revision = "company", 4
	evaluations := &countingExecutor{}
	runner.Register(evaluations)
	t.Cleanup(func() { runner.Register(nil) })
	ctx, decisions := logicinvoke.WithDecisions(companyCtx("c1"))

	res := EvaluateApprovalRoute(ctx, "purchase_order", "po-1", 800, "buyer")

	if evaluations.calls != 0 {
		t.Fatalf("the rule runner evaluated the rule %d times beside the process run", evaluations.calls)
	}
	if res.PrimaryApproverRole != "finance_manager" || res.SecondaryApproverRole != "cfo" || !res.UsedLogic || res.Process == nil {
		t.Fatalf("route = %+v, want the approvers the run decided and its wait step", res)
	}
	want := []logicinvoke.Decision{{Key: ApprovalRouteLogicKey, Source: "company", Revision: 4, Outcome: "applied"}}
	if got := decisions.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}
}

// A platform default is how the product behaves when nobody set a rule: it
// is not recorded as a decision, as for any other rule.
func TestEvaluateApprovalRoute_PlatformDefaultRecordsNoDecision(t *testing.T) {
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "supervisor"}
	runs.Source = "platform"
	ctx, decisions := logicinvoke.WithDecisions(companyCtx("c1"))

	if res := EvaluateApprovalRoute(ctx, "expense", "exp-1", 500, "employee"); res.PrimaryApproverRole != "supervisor" {
		t.Fatalf("route = %+v", res)
	}
	if got := decisions.List(); got != nil {
		t.Fatalf("decisions = %+v, want none for a platform default", got)
	}
}

// PreviewApprovalRoute answers from the rule's table and starts no run: a
// preview (may the caller approve alone?) must not leave runs behind.
func TestPreviewApprovalRoute_StartsNoRun(t *testing.T) {
	runs := processtest.Register(t)
	evaluations := &countingExecutor{}
	runner.Register(evaluations)
	t.Cleanup(func() { runner.Register(nil) })

	res := PreviewApprovalRoute(companyCtx("c1"), "purchase_order", "po-1", 800, "buyer")

	if len(runs.RunIDs()) != 0 {
		t.Fatalf("the preview started %d process runs", len(runs.RunIDs()))
	}
	if evaluations.calls != 1 || res.PrimaryApproverRole != "cfo" || res.Process != nil || !res.UsedLogic {
		t.Fatalf("preview = %+v after %d evaluations, want the table's answer without a run", res, evaluations.calls)
	}
}
