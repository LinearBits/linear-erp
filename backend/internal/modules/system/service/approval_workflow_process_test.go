package service

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process/processtest"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// snapshotCRUD returns a written row the way the database does: as a copy
// that later writes do not change.
type snapshotCRUD struct{ plugincaps.CRUDPort }

func (s snapshotCRUD) Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	row, err := s.CRUDPort.Update(ctx, entity, id, payload)
	return maps.Clone(row), err
}

var approvalDecidedAt = time.Date(2026, 10, 5, 9, 30, 0, 0, time.UTC)

func approverCtx(tenantID, companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: "approver-1", Role: "manager",
	})
}

// approvalInbox is the approval-request service over an in-memory store.
func approvalInbox() (*approvalWorkflowService, *testutil.MockEntityRepository) {
	repo := testutil.NewMockEntityRepository()
	return approvalInboxOver(crud.NewCRUDPort(repo)), repo
}

func approvalInboxOver(store plugincaps.CRUDPort) *approvalWorkflowService {
	return newApprovalWorkflowService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:   snapshotCRUD{store},
		Config: testutil.Config(),
		Clock:  pluginkit.FixedClock{Fixed: approvalDecidedAt},
	}))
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

// seedLinkedRequest stores a pending request of tenant t1 / company c1 that a
// freshly started approval.route run waits for, and returns the run's id.
func seedLinkedRequest(t *testing.T, repo *testutil.MockEntityRepository) string {
	t.Helper()
	run, err := process.Start(approverCtx("t1", "c1"), route.ApprovalRouteLogicKey, map[string]any{"entity_id": "exp-1"}, "")
	if err != nil {
		t.Fatalf("start approval run: %v", err)
	}
	rawPayload := map[string]any{"used_logic": true}
	(&route.ApprovalProcess{RunID: run.ID, WaitNodeID: run.WaitNodeID, SignalName: run.WaitSignalName}).AddTo(rawPayload)
	seedRequest(repo, rawPayload)
	return run.ID
}

func seedRequest(repo *testutil.MockEntityRepository, rawPayload map[string]any) {
	repo.Seed(approvalWorkflowEntity, map[string]any{
		"id": "apr-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": "expense", "entity_id": "exp-1", "status": "pending",
		"current_level": 1, "required_approvers": []any{"finance_manager"},
		"approvals": []any{}, "raw_payload": rawPayload,
	})
}

func deliveryOf(row map[string]any) map[string]any {
	rawPayload, _ := row["raw_payload"].(map[string]any)
	delivery, _ := rawPayload["process_delivery"].(map[string]any)
	return delivery
}

// Deciding a request through the entity API used to change the request only:
// the browser then had to find the waiting run and signal it with a logic
// permission approvers do not hold, so the run waited forever. The decision
// now reaches the run in the update that records it.
func TestApprovalDecision_ReachesTheRunThatWaitsForIt(t *testing.T) {
	for _, tc := range []struct {
		status string
		patch  map[string]any
		reason string
	}{
		{status: "approved", patch: map[string]any{"status": "approved"}},
		{status: "rejected", patch: map[string]any{"status": " Rejected ", "reason": " over budget "}, reason: "over budget"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			runs := processtest.Register(t)
			requests, repo := approvalInbox()
			runID := seedLinkedRequest(t, repo)

			updated, err := requests.Update(approverCtx("t1", "c1"), "apr-1", tc.patch)
			if err != nil {
				t.Fatalf("decide request: %v", err)
			}

			wantPayload := map[string]any{
				"decision": tc.status, "decided_by": "approver-1",
				"approval_id": "apr-1", "entity_type": "expense", "entity_id": "exp-1",
			}
			wantEntry := map[string]any{
				"decision": tc.status, "approver_user_id": "approver-1", "approver_role": "manager",
				"decided_at": "2026-10-05T09:30:00Z",
			}
			if tc.reason != "" {
				wantPayload["reason"], wantEntry["reason"] = tc.reason, tc.reason
			}
			wantAnswer := &process.Answer{SignalName: "approval.decision", WaitNodeID: "wait", Payload: wantPayload}
			if got := runs.Answer(runID); !reflect.DeepEqual(got, wantAnswer) {
				t.Fatalf("run was answered with %+v, want %+v", got, wantAnswer)
			}
			if got := runs.Status(runID); got != processtest.StatusPending {
				t.Fatalf("run status = %q, want pending (resumed)", got)
			}
			if updated["status"] != tc.status {
				t.Fatalf("status = %v, want %s", updated["status"], tc.status)
			}
			if history := route.ApprovalHistoryOf(updated); len(history) != 1 || !reflect.DeepEqual(history[0], wantEntry) {
				t.Fatalf("history = %v, want one entry %v", history, wantEntry)
			}
			if delivery := deliveryOf(updated); delivery["outcome"] != "resumed" || delivery["decision"] != tc.status {
				t.Fatalf("the returned request does not show the delivery: %v", updated["raw_payload"])
			}
			if _, stored := updated["reason"]; stored {
				t.Fatalf("reason was written as a field of the request: %v", updated)
			}
		})
	}
}

func TestApprovalDecision_IsDeliveredOnce(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	runID := seedLinkedRequest(t, repo)
	ctx := approverCtx("t1", "c1")

	if _, err := requests.Update(ctx, "apr-1", map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("decide request: %v", err)
	}
	first := runs.Answer(runID)
	// The run moves on; a repeated decision must not answer whatever it waits for next.
	runs.SetStatus(runID, processtest.StatusSuccess)

	repeated, err := requests.Update(ctx, "apr-1", map[string]any{"status": "approved", "reason": "again"})
	if err != nil {
		t.Fatalf("repeating the decision: %v", err)
	}
	if history := route.ApprovalHistoryOf(repeated); len(history) != 1 {
		t.Fatalf("a repeated decision was recorded again: %v", history)
	}
	if delivery := deliveryOf(repeated); delivery["outcome"] != "resumed" {
		t.Fatalf("a repeated decision replaced the delivery: %v", delivery)
	}
	if _, err := requests.Update(ctx, "apr-1", map[string]any{"status": "rejected"}); !apperr.IsForbidden(err) {
		t.Fatalf("reversing the decision: err=%v, want forbidden", err)
	}
	if got := runs.Answer(runID); !reflect.DeepEqual(got, first) {
		t.Fatalf("the run was answered again: %+v", got)
	}
}

func TestApprovalCancellation_CancelsTheRunThatWaitsForIt(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	runID := seedLinkedRequest(t, repo)

	if _, err := requests.Update(approverCtx("t1", "c1"), "apr-1", map[string]any{"status": "cancelled"}); !apperr.IsForbidden(err) {
		t.Fatalf("an approver who neither asked nor administers cancelling: err = %v, want forbidden", err)
	}
	updated, err := requests.Update(actingAs("admin-1", "company_admin"), "apr-1", map[string]any{"status": "cancelled"})
	if err != nil {
		t.Fatalf("cancel request: %v", err)
	}
	if got := runs.Status(runID); got != processtest.StatusCancelled || runs.Answer(runID) != nil {
		t.Fatalf("run status=%q answer=%+v, want cancelled without an answer", got, runs.Answer(runID))
	}
	if delivery := deliveryOf(updated); delivery["outcome"] != "cancelled" {
		t.Fatalf("delivery = %v, want cancelled", delivery)
	}
}

// Most requests have no process run. They are decided as before, with or
// without a process runner, and record no delivery.
func TestApprovalDecision_WithoutALinkedRun(t *testing.T) {
	process.Register(nil)
	requests, repo := approvalInbox()
	seedRequest(repo, map[string]any{"used_logic": false})

	updated, err := requests.Update(approverCtx("t1", "c1"), "apr-1", map[string]any{"status": "approved"})
	if err != nil {
		t.Fatalf("decide request: %v", err)
	}
	if updated["status"] != "approved" || len(route.ApprovalHistoryOf(updated)) != 1 {
		t.Fatalf("request = %v, want approved with its decision recorded", updated)
	}
	if delivery := deliveryOf(updated); delivery != nil {
		t.Fatalf("a delivery was recorded without a run: %v", delivery)
	}
}

// The decision stands when the run cannot take it; the request says so.
func TestApprovalDecision_RecordsARunItCouldNotReach(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		status  string
		outcome string
	}{
		{"run already cancelled", approverCtx("t1", "c1"), processtest.StatusCancelled, "not_waiting"},
		// The run is looked up in the caller's company: a decision made in
		// another company of the tenant never moves it.
		{"run of another company", approverCtx("t1", "c2"), processtest.StatusWaiting, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := processtest.Register(t)
			requests, repo := approvalInbox()
			runID := seedLinkedRequest(t, repo)
			runs.SetStatus(runID, tc.status)

			updated, err := requests.Update(tc.ctx, "apr-1", map[string]any{"status": "approved"})
			if err != nil {
				t.Fatalf("decide request: %v", err)
			}
			if delivery := deliveryOf(updated); updated["status"] != "approved" || delivery["outcome"] != tc.outcome {
				t.Fatalf("status=%v delivery=%v, want approved with outcome %s", updated["status"], delivery, tc.outcome)
			}
			if got := runs.Status(runID); got != tc.status || runs.Answer(runID) != nil {
				t.Fatalf("run changed: status=%q answer=%+v", got, runs.Answer(runID))
			}
		})
	}
}

func TestApprovalDecision_OfAnotherTenantIsRefused(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	runID := seedLinkedRequest(t, repo)

	if _, err := requests.Update(approverCtx("t2", "c1"), "apr-1", map[string]any{"status": "approved"}); err == nil {
		t.Fatal("a request of another tenant was decided")
	}
	if got := runs.Status(runID); got != processtest.StatusWaiting || runs.Answer(runID) != nil {
		t.Fatalf("run status=%q answer=%+v, want still waiting", got, runs.Answer(runID))
	}
}

// A decision whose delivery cannot even be attempted is refused: recording it
// would close the request and leave its run waiting for good.
func TestApprovalDecision_FailsWhenTheLinkedRunCannotBeSignalled(t *testing.T) {
	processtest.Register(t)
	requests, repo := approvalInbox()
	seedLinkedRequest(t, repo)
	process.Register(nil)

	if _, err := requests.Update(approverCtx("t1", "c1"), "apr-1", map[string]any{"status": "approved"}); err == nil {
		t.Fatal("the decision was accepted although its run could not be signalled")
	}
}

func TestApprovalHistory_IsWrittenByTheServerOnly(t *testing.T) {
	processtest.Register(t)
	requests, repo := approvalInbox()
	seedRequest(repo, map[string]any{})
	ctx := approverCtx("t1", "c1")
	forged := []any{map[string]any{"decision": "approved", "approver_user_id": "cfo"}}

	// A client cannot open a request, with or without a history of its own.
	if _, err := requests.Create(ctx, map[string]any{"entity_type": "expense", "entity_id": "exp-9", "approvals": forged}); err == nil {
		t.Fatal("a request was created through the entity API")
	}

	if _, err := requests.Update(ctx, "apr-1", map[string]any{"approvals": forged}); err != nil {
		t.Fatalf("update request: %v", err)
	}
	tooLong := strings.Repeat("x", entityplugin.MaxRejectionReasonRunes+1)
	if _, err := requests.Update(ctx, "apr-1", map[string]any{"status": "rejected", "reason": tooLong}); err == nil {
		t.Fatal("a reason over the limit was accepted")
	}
	decided, err := requests.Update(ctx, "apr-1", map[string]any{"status": "rejected", "reason": "over budget", "approvals": forged})
	if err != nil {
		t.Fatalf("decide request: %v", err)
	}
	history := route.ApprovalHistoryOf(decided)
	if len(history) != 1 {
		t.Fatalf("history = %v, want only the server's entry", history)
	}
	if entry, _ := history[0].(map[string]any); entry["approver_user_id"] != "approver-1" || entry["decision"] != "rejected" {
		t.Fatalf("history entry = %v, want the caller's rejection", history[0])
	}
}

// Deciding a request signals the run its link names, without any logic
// permission. If a client could write the link, creating a request pointed at
// a run and approving it would signal any waiting run of the company.
func TestApprovalRequest_ProcessLinkIsNotTheClientsToWrite(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	ctx := approverCtx("t1", "c1")
	target, err := process.Start(ctx, route.ApprovalRouteLogicKey, map[string]any{"entity_id": "po-9"}, "")
	if err != nil {
		t.Fatalf("start run: %v", err)
	}
	forged := map[string]any{
		"note": "urgent", "process_run_id": target.ID,
		"process_wait_node_id": target.WaitNodeID, "process_wait_signal": target.WaitSignalName,
		"process_delivery": map[string]any{"outcome": "resumed"},
	}

	if _, err := requests.Create(ctx, map[string]any{"entity_type": "expense", "entity_id": "exp-2", "raw_payload": forged}); err == nil {
		t.Fatal("a request was created through the entity API")
	}

	seedRequest(repo, map[string]any{"used_logic": false})
	if _, err := requests.Update(ctx, "apr-1", map[string]any{"raw_payload": forged}); err != nil {
		t.Fatalf("update request: %v", err)
	}
	decided, err := requests.Update(ctx, "apr-1", map[string]any{"status": "approved", "raw_payload": forged})
	if err != nil {
		t.Fatalf("decide request: %v", err)
	}
	if got := decided["raw_payload"]; !reflect.DeepEqual(got, map[string]any{"note": "urgent"}) {
		t.Fatalf("decided raw_payload = %v, want no link and no delivery", got)
	}
	if got := runs.Status(target.ID); got != processtest.StatusWaiting || runs.Answer(target.ID) != nil {
		t.Fatalf("the forged link reached the run: status=%q answer=%+v", got, runs.Answer(target.ID))
	}
}

// A client that rewrites raw_payload cannot unlink a request from its run
// either: the decision still reaches the run.
func TestApprovalRequest_ClientPayloadKeepsTheStoredLink(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	runID := seedLinkedRequest(t, repo)

	decided, err := requests.Update(approverCtx("t1", "c1"), "apr-1", map[string]any{
		"status": "approved", "raw_payload": map[string]any{"note": "ok", "process_run_id": "run-999"},
	})
	if err != nil {
		t.Fatalf("decide request: %v", err)
	}
	rawPayload, _ := decided["raw_payload"].(map[string]any)
	if rawPayload["process_run_id"] != runID || rawPayload["note"] != "ok" || deliveryOf(decided)["outcome"] != "resumed" {
		t.Fatalf("raw_payload = %v, want the stored link, the client's note and the delivery", rawPayload)
	}
	if runs.Answer(runID) == nil {
		t.Fatal("the decision did not reach the run the request is linked to")
	}
}

// A pending request can be deleted through the entity API. Its run used to be
// left waiting for a request that no longer exists.
func TestApprovalRequestDeletion_CancelsTheRunThatWaitsForIt(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	runID := seedLinkedRequest(t, repo)
	ctx := approverCtx("t1", "c1")

	// Deleting a pending request withdraws it: not for an approver who neither
	// submitted it nor administers the company.
	if err := requests.Delete(ctx, "apr-1"); !apperr.IsForbidden(err) {
		t.Fatalf("an approver deleted (withdrew) someone else's pending request: %v", err)
	}
	if got := runs.Status(runID); got == processtest.StatusCancelled {
		t.Fatal("the refused delete still cancelled the run")
	}
	admin := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "company_admin",
	})
	if err := requests.Delete(admin, "apr-1"); err != nil {
		t.Fatalf("delete request: %v", err)
	}
	if got := runs.Status(runID); got != processtest.StatusCancelled {
		t.Fatalf("run status = %q, want cancelled with its request", got)
	}

	// A decided request no longer has a say over its run.
	otherRun := seedLinkedRequest(t, repo)
	if _, err := requests.Update(ctx, "apr-1", map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("decide request: %v", err)
	}
	if err := requests.Delete(ctx, "apr-1"); err != nil {
		t.Fatalf("delete decided request: %v", err)
	}
	if got := runs.Status(otherRun); got != processtest.StatusPending {
		t.Fatalf("run status = %q after deleting its decided request, want it to keep running", got)
	}
}

// Who may decide a request is read from the request itself, and the decision
// then signals its process run. A client that could rewrite the approvers (or
// the record the request is about) in an update would hand itself that right:
// those fields are written at submission only.
func TestApprovalRequest_SubmissionFieldsAreNotTheClientsToRewrite(t *testing.T) {
	runs := processtest.Register(t)
	requests, repo := approvalInbox()
	runID := seedLinkedRequest(t, repo)
	ctx := approverCtx("t1", "c1")
	takeover := map[string]any{
		"required_approvers": []any{"manager"}, "current_level": 2,
		"entity_type": "purchase_order", "entity_id": "po-7",
	}
	assertSubmission := func(step string, row map[string]any) {
		t.Helper()
		want := map[string]any{
			"required_approvers": []any{"finance_manager"}, "current_level": 1,
			"entity_type": "expense", "entity_id": "exp-1",
		}
		for field, value := range want {
			if !reflect.DeepEqual(row[field], value) {
				t.Fatalf("%s: %s = %v, want it left as submitted (%v)", step, field, row[field], value)
			}
		}
	}

	rewritten, err := requests.Update(ctx, "apr-1", maps.Clone(takeover))
	if err != nil {
		t.Fatalf("update request: %v", err)
	}
	assertSubmission("update", rewritten)

	takeover["status"] = "approved"
	decided, err := requests.Update(ctx, "apr-1", takeover)
	if err != nil {
		t.Fatalf("decide request: %v", err)
	}
	assertSubmission("decision", decided)
	if answer := runs.Answer(runID); answer == nil || answer.Payload["entity_id"] != "exp-1" || answer.Payload["entity_type"] != "expense" {
		t.Fatalf("the run was answered about %+v, want the record the request was submitted for", answer)
	}
}

// Two approvers decide the same request at the same moment. The second one
// waits for the row lock of the first and must then read what the first
// decided: it used to read the request before anything was locked, so both
// decisions were recorded and the second one went to the run's next step.
func TestApprovalDecision_IsRefusedWhenAnotherOneLandedWhileItWaited(t *testing.T) {
	runs := processtest.Register(t)
	repo := testutil.NewMockEntityRepository()
	runID := seedLinkedRequest(t, repo)
	ctx := approverCtx("t1", "c1")
	store := crud.NewCRUDPort(repo)
	landed := false
	requests := approvalInboxOver(contendedCRUD{CRUDPort: store, whileWaiting: func() {
		if landed {
			return
		}
		landed = true
		if _, err := store.Update(ctx, approvalWorkflowEntity, "apr-1", map[string]any{"status": "rejected"}); err != nil {
			t.Errorf("the other approver's rejection: %v", err)
		}
	}})

	_, err := requests.Update(ctx, "apr-1", map[string]any{"status": "approved"})
	if !apperr.IsForbidden(err) {
		t.Fatalf("second decision: err=%v, want it refused because the request is decided", err)
	}
	stored, getErr := repo.Get(ctx, approvalWorkflowEntity, "apr-1")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if stored["status"] != "rejected" || len(route.ApprovalHistoryOf(stored)) != 0 {
		t.Fatalf("request = %v, want the first decision untouched", stored)
	}
	if runs.Answer(runID) != nil {
		t.Fatalf("the refused decision reached the run: %+v", runs.Answer(runID))
	}
}

// The amount and reference an approver decides on are the ones the server
// recorded at submission: a client's raw_payload cannot rewrite or drop them.
func TestApprovalRequest_ClientPayloadKeepsTheFigures(t *testing.T) {
	requests, repo := approvalInbox()
	seedRequest(repo, map[string]any{"amount": 15000.0, "reference": "PO-000123"})

	updated, err := requests.Update(approverCtx("t1", "c1"), "apr-1", map[string]any{
		"raw_payload": map[string]any{"amount": 15.0, "reference": "PO-999999", "note": "looks fine"},
	})
	if err != nil {
		t.Fatalf("update request: %v", err)
	}
	payload, _ := updated["raw_payload"].(map[string]any)
	if payload["amount"] != 15000.0 || payload["reference"] != "PO-000123" || payload["note"] != "looks fine" {
		t.Fatalf("raw_payload = %v, want the stored amount and reference and the client's note", payload)
	}
	dropped, err := requests.Update(approverCtx("t1", "c1"), "apr-1", map[string]any{"raw_payload": map[string]any{"note": "x"}})
	if err != nil {
		t.Fatalf("update request: %v", err)
	}
	payload, _ = dropped["raw_payload"].(map[string]any)
	if payload["amount"] != 15000.0 || payload["reference"] != "PO-000123" {
		t.Fatalf("a payload without the figures removed them: %v", payload)
	}
}
