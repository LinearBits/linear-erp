package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A chain request a company administrator cancels closes as cancelled and
// publishes approval.decided; its record is sent back with the cancellation
// as the reason (the module's outcome sees a rejection), so nothing stays
// waiting for a decision nobody will make. An approver who is not an
// administrator still cannot cancel it.
func TestChainRequest_AdminCancellationSendsTheRecordBack(t *testing.T) {
	outcomes := recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)
	published := capturePublished(t)

	if _, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-chain", map[string]any{"status": "cancelled"}); !apperr.IsForbidden(err) {
		t.Fatalf("a supervisor cancelling: err = %v, want forbidden", err)
	}
	done, err := inbox.Update(actingAs("admin-1", "company_admin"), "apr-chain", map[string]any{"status": "cancelled", "reason": "Ordered twice"})
	if err != nil {
		t.Fatalf("admin cancelling: %v", err)
	}
	if done["status"] != "cancelled" {
		t.Fatalf("status = %v, want cancelled", done["status"])
	}
	want := recordedOutcome{"rec-1", "rejected", "The approval request was cancelled. Ordered twice"}
	if len(*outcomes) != 1 || (*outcomes)[0] != want {
		t.Fatalf("outcomes = %#v, want %#v", *outcomes, want)
	}
	if len(*published) != 1 || (*published)[0].eventType != events.ApprovalDecided || (*published)[0].payload["status"] != "cancelled" {
		t.Fatalf("published %#v, want one approval.decided with status cancelled", *published)
	}
}

// A record whose outcome takes cancellations itself (a workflow run, which
// fails rather than continuing on "rejected") receives the cancellation as is.
func TestChainRequest_CancellationReachesOutcomesThatTakeIt(t *testing.T) {
	var got []recordedOutcome
	approvalchain.RegisterOutcome("run_like_record", func(_ context.Context, recordID, decision, reason string) error {
		got = append(got, recordedOutcome{recordID, decision, reason})
		return nil
	}, approvalchain.HandlesCancellation())
	inbox, repo := approvalInbox()
	chain := approvalchain.Chain{ID: "chain-run", Name: "Approve the run", Stages: []approvalchain.Stage{
		{Name: "Supervisor", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: "supervisor"}, RequiredApprovals: 1},
	}}
	row, err := approvalchain.NewRequest(chain, "run_like_record", "exec-1", nil, approvalDecidedAt)
	if err != nil {
		t.Fatal(err)
	}
	row["id"], row["tenant_id"], row["company_id"] = "apr-run", "t1", "c1"
	repo.Seed(approvalWorkflowEntity, row)
	capturePublished(t)

	if _, err := inbox.Update(actingAs("admin-1", "company_admin"), "apr-run", map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if want := (recordedOutcome{"exec-1", "cancelled", ""}); len(got) != 1 || got[0] != want {
		t.Fatalf("outcome = %#v, want %#v", got, want)
	}
}

// Deleting a pending chain request closes what waited for it as a
// cancellation would: the record is sent back instead of waiting forever.
func TestChainRequest_DeletionSendsTheRecordBack(t *testing.T) {
	outcomes := recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)
	capturePublished(t)

	if err := inbox.Delete(actingAs("admin-1", "company_admin"), "apr-chain"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if want := (recordedOutcome{"rec-1", "rejected", "The approval request was cancelled."}); len(*outcomes) != 1 || (*outcomes)[0] != want {
		t.Fatalf("outcomes = %#v, want %#v", *outcomes, want)
	}
}
