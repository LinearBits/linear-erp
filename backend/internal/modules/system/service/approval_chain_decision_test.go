package service

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const chainTestRecordType = "chain_test_record"

// recordedOutcome is what the chain's last decision did to its record.
type recordedOutcome struct{ recordID, decision, reason string }

func recordOutcomes(t *testing.T) *[]recordedOutcome {
	t.Helper()
	var got []recordedOutcome
	approvalchain.RegisterOutcome(chainTestRecordType, func(_ context.Context, recordID, decision, reason string) error {
		got = append(got, recordedOutcome{recordID, decision, reason})
		return nil
	})
	return &got
}

// seedChainRequest stores a pending request a two-stage chain routes:
// supervisors, then the company admin; the buyer submitted it.
func seedChainRequest(t *testing.T, repo *testutil.MockEntityRepository) {
	t.Helper()
	chain := approvalchain.Chain{ID: "chain-1", Name: "Big orders", Stages: []approvalchain.Stage{
		{Name: "Supervisor", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: "supervisor"}, RequiredApprovals: 1},
		{Name: "Owner", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: "company_admin"}, RequiredApprovals: 1},
	}}
	row, err := approvalchain.NewRequest(chain, chainTestRecordType, "rec-1", []string{"buyer"}, approvalDecidedAt.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	row["id"], row["tenant_id"], row["company_id"] = "apr-chain", "t1", "c1"
	repo.Seed(approvalWorkflowEntity, row)
}

func actingAs(userID, role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
}

// Approving a chain request used to close it at once, whoever approved it:
// the chain's later stages were never asked. An approval now moves the
// request to the next stage, and only the last stage's approval closes it and
// approves the record.
func TestChainRequest_ApprovalAdvancesStagesAndTheLastOneApprovesTheRecord(t *testing.T) {
	outcomes := recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)

	if _, err := inbox.Update(actingAs("buyer", "supervisor"), "apr-chain", map[string]any{"status": "approved"}); !apperr.IsForbidden(err) {
		t.Fatalf("the requester approving: err = %v", err)
	}
	if _, err := inbox.Update(actingAs("acct-1", "accountant"), "apr-chain", map[string]any{"status": "approved"}); !apperr.IsForbidden(err) {
		t.Fatalf("a role outside stage 1's line: err = %v", err)
	}

	afterStage1, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-chain", map[string]any{"status": "approved"})
	if err != nil {
		t.Fatalf("stage 1 approval: %v", err)
	}
	if afterStage1["status"] != "pending" || conv.ToInt(afterStage1["current_level"]) != 2 {
		t.Fatalf("after stage 1: status=%v level=%v, want pending at stage 2", afterStage1["status"], afterStage1["current_level"])
	}
	if len(*outcomes) != 0 {
		t.Fatalf("the record moved before the chain finished: %#v", *outcomes)
	}

	done, err := inbox.Update(actingAs("admin-1", "company_admin"), "apr-chain", map[string]any{"status": "approved"})
	if err != nil {
		t.Fatalf("stage 2 approval: %v", err)
	}
	if done["status"] != "approved" || len(approvalchain.History(done)) != 2 {
		t.Fatalf("after stage 2: %#v", done)
	}
	if want := []recordedOutcome{{"rec-1", "approved", ""}}; len(*outcomes) != 1 || (*outcomes)[0] != want[0] {
		t.Fatalf("outcomes = %#v, want %#v", *outcomes, want)
	}
}

func TestChainRequest_RejectionClosesItAndSendsTheRecordBackWithTheReason(t *testing.T) {
	outcomes := recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)

	if _, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-chain", map[string]any{"status": "cancelled"}); !apperr.IsForbidden(err) {
		t.Fatalf("cancelling a chain request through the inbox: err = %v", err)
	}
	done, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-chain", map[string]any{"status": "rejected", "reason": "Wrong supplier"})
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if done["status"] != "rejected" {
		t.Fatalf("status = %v", done["status"])
	}
	if want := (recordedOutcome{"rec-1", "rejected", "Wrong supplier"}); len(*outcomes) != 1 || (*outcomes)[0] != want {
		t.Fatalf("outcomes = %#v, want %#v", *outcomes, want)
	}
}

func TestChainRequest_ClientCannotRewriteTheChain(t *testing.T) {
	recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)
	if _, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-chain", map[string]any{
		"chain": map[string]any{"id": "x"}, "current_level": 2, "required_approvers": []any{"cashier"},
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	row, _ := repo.Get(context.Background(), approvalWorkflowEntity, "apr-chain")
	if snap := approvalchain.SnapshotOf(row); snap == nil || snap.ID != "chain-1" || conv.ToInt(row["current_level"]) != 1 {
		t.Fatalf("the client rewrote the chain: %#v", row)
	}
}

// The inbox asked for the reason of a rejection, the general record API did
// not: the requester then read "rejected" and nothing else.
func TestARejectionByAPersonNeedsItsReason(t *testing.T) {
	outcomes := recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)
	seedRequest(repo, nil)
	for id, approver := range map[string]context.Context{"apr-1": approverCtx("t1", "c1"), "apr-chain": actingAs("sup-1", "supervisor")} {
		_, err := inbox.Update(approver, id, map[string]any{"status": "rejected", "reason": "  "})
		if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || !strings.Contains(err.Error(), "enter the reason for rejecting this request") {
			t.Fatalf("%s rejected without a reason: err = %v", id, err)
		}
		if row, _ := repo.Get(context.Background(), approvalWorkflowEntity, id); row["status"] != "pending" {
			t.Fatalf("%s is %v, want it still pending", id, row["status"])
		}
	}
	if len(*outcomes) != 0 {
		t.Fatalf("the record moved: %+v", *outcomes)
	}
	if _, err := inbox.Update(systemScope(), "apr-1", map[string]any{"status": "rejected"}); err != nil {
		t.Fatalf("the server closing a request: %v", err)
	}
}

// A workflow step and a rule of the company find the request a decision is
// about by the function's description.
func TestTheApprovalDecisionNamesItsRequest(t *testing.T) {
	registry := functions.NewRegistry()
	registerApprovalDecision(registry, func() crud.Service { return nil })
	want := functions.LifecycleFunction{
		Name: "decideApprovalRequest", Entity: "ApprovalWorkflow", IDKey: "approval_id",
		ReasonKey: "reason", ActionKey: "decision", Actions: []string{"approved", "cancelled", "rejected"},
	}
	if got := registry.LifecycleFunctions(); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("described = %+v, want %+v", got, want)
	}
}
