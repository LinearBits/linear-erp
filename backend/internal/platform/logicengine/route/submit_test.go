package route

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process/processtest"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type stubApprovalRouteExecutor struct {
	result *runner.Result
}

func (s *stubApprovalRouteExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	return s.result, nil
}

func (s *stubApprovalRouteExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubApprovalRouteExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func TestSubmitEntityApproval_CreatesWorkflow(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"auto_approve":            false,
				"primary_approver_role":   "finance_manager",
				"secondary_approver_role": "cfo",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	out, err := SubmitEntityApproval(ctx, crud.NewCRUDPort(repo), "purchase_order", "po-1", "PO-1", 25000, "buyer")
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "pending" {
		t.Fatalf("expected pending status, got %v", out["status"])
	}
	if out["approval_workflow"] == nil {
		t.Fatal("expected approval workflow record")
	}
}

func TestSubmitEntityApproval_ReusesPendingWorkflow(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"auto_approve":            false,
				"primary_approver_role":   "manager",
				"secondary_approver_role": "",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("ApprovalWorkflow", map[string]any{
		"id":          "wf-1",
		"tenant_id":   "t1",
		"company_id":  "c1",
		"entity_type": "expense",
		"entity_id":   "exp-1",
		"status":      "pending",
	})

	out, err := SubmitEntityApproval(ctx, crud.NewCRUDPort(repo), "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	if out["existing_workflow"] != true {
		t.Fatalf("expected existing workflow reuse, got %v", out)
	}
	workflow, _ := out["approval_workflow"].(map[string]any)
	if workflow == nil || workflow["id"] != "wf-1" {
		t.Fatalf("expected existing workflow id, got %v", out["approval_workflow"])
	}
}

func storedApproval(t *testing.T, repo *testutil.MockEntityRepository, ctx context.Context, id any) map[string]any {
	t.Helper()
	row, err := repo.Get(ctx, "ApprovalWorkflow", id.(string))
	if err != nil {
		t.Fatalf("read approval request %v: %v", id, err)
	}
	return row
}

// The request records the wait step of the run that waits for it, and the run
// knows the record it is about. The request used to get at most a run id, and
// the run nothing.
func TestSubmitEntityApproval_LinksTheRequestToTheWaitingRun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "finance_manager"}
	repo := testutil.NewMockEntityRepository()

	out, err := SubmitEntityApproval(ctx, crud.NewCRUDPort(repo), "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	created, _ := out["approval_workflow"].(map[string]any)
	rawPayload, _ := created["raw_payload"].(map[string]any)
	want := map[string]any{
		"used_logic": true, "process_run_id": "run-1", "amount": float64(500), "reference": "EXP-1",
		"process_wait_node_id": "wait", "process_wait_signal": "approval.decision",
	}
	if !reflect.DeepEqual(rawPayload, want) {
		t.Fatalf("raw_payload = %v, want %v", rawPayload, want)
	}
	if out["process_run_id"] != "run-1" || out["status"] != "pending" {
		t.Fatalf("result = %v", out)
	}
	if input := runs.Input("run-1"); input["entity_id"] != "exp-1" || input["entity_type"] != "expense" {
		t.Fatalf("run input = %v, want the submitted record", input)
	}
	if got := runs.Status("run-1"); got != processtest.StatusWaiting {
		t.Fatalf("run status = %q, want waiting for the request", got)
	}
}

// Resubmitting a record that already has a pending request starts another
// run. Nothing will ever answer it, so it must not be left waiting, and the
// result must name the run the returned request is linked to.
func TestSubmitEntityApproval_ReusedRequestKeepsItsRunAndReleasesTheNewOne(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)

	first, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	again, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 600, "employee")
	if err != nil {
		t.Fatal(err)
	}
	if again["existing_workflow"] != true || again["process_run_id"] != first["process_run_id"] {
		t.Fatalf("resubmission = %v, want the pending request and its run %v", again, first["process_run_id"])
	}
	if got := runs.Status("run-1"); got != processtest.StatusWaiting {
		t.Fatalf("the pending request's run is %q, want still waiting", got)
	}
	if got := runs.Status("run-2"); got != processtest.StatusCancelled {
		t.Fatalf("the run started by the resubmission is %q, want cancelled", got)
	}
}

// When the route approves a resubmitted record without a person, the request
// from the earlier submission must not stay in the approvers' inbox with its
// run waiting.
func TestSubmitEntityApproval_AutoApprovalClosesTheEarlierRequestAndItsRun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-3"})
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)

	first, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	requestID := first["approval_workflow"].(map[string]any)["id"]

	// The rule approves the smaller resubmission outright: its run finishes.
	runs.StartOutput = map[string]any{"auto_approve": true, "primary_approver_role": "manager"}
	out, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 50, "employee")
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "approved" || out["approval_workflow"] != nil {
		t.Fatalf("resubmission = %v, want approved without a request", out)
	}
	request := storedApproval(t, repo, ctx, requestID)
	delivery, _ := request["raw_payload"].(map[string]any)["process_delivery"].(map[string]any)
	if request["status"] != "cancelled" || delivery["outcome"] != "cancelled" {
		t.Fatalf("earlier request = %v, want cancelled with its run", request)
	}
	if closing := ClosingDecisionOf(request); closing.DecidedBy != "user-3" {
		t.Fatalf("earlier request was closed by %q, want the user whose resubmission voided it", closing.DecidedBy)
	}
	if got := runs.Status("run-1"); got != processtest.StatusCancelled {
		t.Fatalf("the earlier request's run is %q, want cancelled: no request is waiting for a decision", got)
	}
	if got := runs.Status("run-2"); got != processtest.StatusSuccess {
		t.Fatalf("the resubmission's run is %q, want finished: it approved without waiting", got)
	}
}

// pendingRequestWithRun stores a pending request of expense exp-1 that a
// freshly started approval.route run waits for, and returns the run's id.
func pendingRequestWithRun(t *testing.T, ctx context.Context, repo *testutil.MockEntityRepository) string {
	t.Helper()
	run, err := process.Start(ctx, ApprovalRouteLogicKey, map[string]any{"entity_id": "exp-1"}, "")
	if err != nil {
		t.Fatalf("start approval run: %v", err)
	}
	rawPayload := map[string]any{"used_logic": true}
	(&ApprovalProcess{RunID: run.ID, WaitNodeID: run.WaitNodeID, SignalName: run.WaitSignalName}).AddTo(rawPayload)
	repo.Seed("ApprovalWorkflow", map[string]any{
		"id": "wf-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": "expense", "entity_id": "exp-1", "status": "pending",
		"approvals": []any{}, "raw_payload": rawPayload,
	})
	return run.ID
}

// contendedCRUD runs whileWaiting when a row lock is asked for: what another
// transaction commits while this one waits for the lock.
type contendedCRUD struct {
	plugincaps.CRUDPort
	whileWaiting func()
}

func (c contendedCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	c.whileWaiting()
	return c.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestCancelPendingApprovalWorkflow_ClosesARequestWithoutARun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	processtest.Register(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("ApprovalWorkflow", map[string]any{
		"id": "wf-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": "expense", "entity_id": "exp-1", "status": "pending",
		"raw_payload": map[string]any{"used_logic": false},
	})
	port := crud.NewCRUDPort(repo)

	if err := CancelPendingApprovalWorkflow(ctx, port, "expense", "exp-1"); err != nil {
		t.Fatal(err)
	}
	closed := storedApproval(t, repo, ctx, "wf-1")
	if closed["status"] != "cancelled" {
		t.Fatalf("status = %v, want cancelled", closed["status"])
	}
	if _, recorded := closed["raw_payload"].(map[string]any)["process_delivery"]; recorded {
		t.Fatalf("a delivery was recorded for a request without a run: %v", closed["raw_payload"])
	}
	if err := CancelPendingApprovalWorkflow(ctx, port, "expense", "exp-1"); err != nil {
		t.Fatalf("a record without a pending request: %v", err)
	}
}

// A request closed because its record was withdrawn says who withdrew it and
// when, like a request closed by a decision does. It used to change status
// with an unchanged history.
func TestCancelPendingApprovalWorkflow_RecordsWhoClosedTheRequest(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-3", Role: "employee"})
	runs := processtest.Register(t)
	repo := testutil.NewMockEntityRepository()
	runID := pendingRequestWithRun(t, ctx, repo)
	before := time.Now().UTC().Truncate(time.Second)

	if err := CancelPendingApprovalWorkflow(ctx, crud.NewCRUDPort(repo), "expense", "exp-1"); err != nil {
		t.Fatal(err)
	}

	closed := storedApproval(t, repo, ctx, "wf-1")
	history := ApprovalHistoryOf(closed)
	if len(history) != 1 {
		t.Fatalf("history = %v, want the cancellation", history)
	}
	entry, _ := history[0].(map[string]any)
	decidedAt, err := time.Parse(time.RFC3339, conv.AsString(entry["decided_at"]))
	if err != nil || decidedAt.Before(before) {
		t.Fatalf("decided_at = %v (%v), want the time of the cancellation", entry["decided_at"], err)
	}
	delete(entry, "decided_at")
	want := map[string]any{"decision": "cancelled", "approver_user_id": "user-3", "approver_role": "employee"}
	if !reflect.DeepEqual(entry, want) {
		t.Fatalf("history entry = %v, want %v", entry, want)
	}
	if got := runs.Status(runID); got != processtest.StatusCancelled {
		t.Fatalf("run status = %q, want cancelled with the request", got)
	}
}

// An approver decides the request while its record is being withdrawn. The
// withdrawal read the request without a lock and then cancelled the run and
// overwrote the request: a run that had just been resumed with "approved" was
// cancelled and the request ended cancelled with an approval in its history.
// The withdrawal now takes the request's lock first, the lock the decision
// holds, and only closes a request that is still pending behind it.
func TestCancelPendingApprovalWorkflow_LeavesARequestDecidedWhileItWaited(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-3"})
	for _, tc := range []struct {
		name   string
		cancel func(plugincaps.CRUDPort, *processtest.Runner) error
	}{
		{"record withdrawn", func(port plugincaps.CRUDPort, _ *processtest.Runner) error {
			return CancelPendingApprovalWorkflow(ctx, port, "expense", "exp-1")
		}},
		{"resubmission approved by the route", func(port plugincaps.CRUDPort, runs *processtest.Runner) error {
			// The rule approves the resubmission outright: its run finishes.
			runs.StartOutput = map[string]any{"auto_approve": true, "primary_approver_role": "manager"}
			_, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 50, "employee")
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := processtest.Register(t)
			repo := testutil.NewMockEntityRepository()
			runID := pendingRequestWithRun(t, ctx, repo)
			store := crud.NewCRUDPort(repo)
			locked := false
			port := contendedCRUD{CRUDPort: store, whileWaiting: func() {
				locked = true
				if got := runs.Status(runID); got != processtest.StatusWaiting {
					t.Errorf("the run was %s before the request was locked", got)
				}
				// The approver's decision commits: request approved, run resumed.
				if _, err := store.Update(ctx, "ApprovalWorkflow", "wf-1", map[string]any{"status": "approved"}); err != nil {
					t.Errorf("the approver's decision: %v", err)
				}
				runs.SetStatus(runID, processtest.StatusPending)
			}}

			if err := tc.cancel(port, runs); err != nil {
				t.Fatal(err)
			}

			if !locked {
				t.Fatal("the request was not locked before it was closed")
			}
			request := storedApproval(t, repo, ctx, "wf-1")
			if request["status"] != "approved" || len(ApprovalHistoryOf(request)) != 0 {
				t.Fatalf("request = %v, want the approver's decision untouched", request)
			}
			if got := runs.Status(runID); got != processtest.StatusPending {
				t.Fatalf("run status = %q, want the resumed run left alone", got)
			}
		})
	}
}

// seedExpenseChain stores an active one-stage chain covering every expense.
func seedExpenseChain(repo *testutil.MockEntityRepository) {
	repo.Seed("ApprovalChain", map[string]any{
		"id": "chain-1", "tenant_id": "t1", "company_id": "c1", "name": "Expenses", "record_type": "expense", "is_active": true,
		"stages": []any{map[string]any{"name": "Manager", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 1}},
	})
}

// A chain outranks the rule: while a chain covers the record, a resubmission
// keeps the request its approvers were asked to decide, even when the rule
// would approve the record outright.
func TestSubmitEntityApproval_ResubmissionCannotAutoApprovePastAChain(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-3"})
	runs := processtest.Register(t)
	runs.StartOutput = map[string]any{"auto_approve": true, "primary_approver_role": "manager"}
	repo := testutil.NewMockEntityRepository()
	seedExpenseChain(repo)
	port := crud.NewCRUDPort(repo)

	first, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	request, _ := first["approval_workflow"].(map[string]any)
	if first["status"] != "pending" || first["approval_chain"] != "Expenses" || request == nil {
		t.Fatalf("first submission = %v, want pending in the Expenses chain", first)
	}

	again, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	if again["status"] != "pending" || again["existing_workflow"] != true {
		t.Fatalf("resubmission = %v, want the pending chain request", again)
	}
	if kept, _ := again["approval_workflow"].(map[string]any); kept == nil || kept["id"] != request["id"] {
		t.Fatalf("resubmission answered with %v, want request %v", again["approval_workflow"], request["id"])
	}
	if stored := storedApproval(t, repo, ctx, request["id"]); stored["status"] != "pending" {
		t.Fatalf("the chain request is %v, want still pending", stored["status"])
	}
	if got := runs.Status("run-1"); got != "" {
		t.Fatalf("an approval.route run was started (%s); a chain-covered record consults no rule", got)
	}
	rows, _, err := port.List(ctx, "ApprovalWorkflow", map[string]any{"entity_type": "expense", "entity_id": "exp-1"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("the record has %d requests (err %v), want one", len(rows), err)
	}
}

// A chain set up after a record was routed by the rule keeps the pending
// request too: the rule may not approve what a chain now covers.
func TestSubmitEntityApproval_ResubmissionOfARuleRequestRespectsANewChain(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-3"})
	runs := processtest.Register(t)
	runs.WaitContext = map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	first, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 500, "employee")
	if err != nil {
		t.Fatal(err)
	}
	requestID := first["approval_workflow"].(map[string]any)["id"]

	seedExpenseChain(repo)
	runs.StartOutput = map[string]any{"auto_approve": true, "primary_approver_role": "manager"}
	again, err := SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 50, "employee")
	if err != nil {
		t.Fatal(err)
	}
	if again["status"] != "pending" || again["existing_workflow"] != true {
		t.Fatalf("resubmission = %v, want the pending request kept", again)
	}
	if stored := storedApproval(t, repo, ctx, requestID); stored["status"] != "pending" {
		t.Fatalf("the earlier request is %v, want still pending", stored["status"])
	}
	if got := runs.Status("run-1"); got != processtest.StatusWaiting {
		t.Fatalf("the request's run is %q, want still waiting for the decision", got)
	}
}

// A record has one pending request: opening a chain request for a record
// that already waits for one answers with the pending request.
func TestChainOpen_ReturnsThePendingRequestInsteadOfASecondOne(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-3"})
	repo := testutil.NewMockEntityRepository()
	seedExpenseChain(repo)
	port := crud.NewCRUDPort(repo)
	now := time.Now()

	first, err := approvalchain.Route(ctx, port, "expense", "exp-1", "EXP-1", 500, []string{"user-3"}, now)
	if err != nil || first == nil {
		t.Fatalf("first route = %v, %v", first, err)
	}
	second, err := approvalchain.Route(ctx, port, "expense", "exp-1", "EXP-1", 500, []string{"user-3"}, now)
	if err != nil || second == nil {
		t.Fatalf("second route = %v, %v", second, err)
	}
	if second["id"] != first["id"] {
		t.Fatalf("second route opened request %v, want the pending %v", second["id"], first["id"])
	}
	rows, _, err := port.List(ctx, "ApprovalWorkflow", map[string]any{"entity_type": "expense", "entity_id": "exp-1"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("the record has %d requests (err %v), want one", len(rows), err)
	}
	// Another record of the same type is routed on its own.
	other, err := approvalchain.Route(ctx, port, "expense", "exp-2", "EXP-2", 500, []string{"user-3"}, now)
	if err != nil || other == nil || other["id"] == first["id"] {
		t.Fatalf("another record got %v, %v", other, err)
	}
}
