package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

type publishedApprovalEvent struct {
	eventType events.Type
	id        string
	payload   map[string]any
}

// capturePublished replaces the approval event publisher the inbox installed
// with one that records what is published.
func capturePublished(t *testing.T) *[]publishedApprovalEvent {
	t.Helper()
	var got []publishedApprovalEvent
	approvalchain.SetPublisher(func(_ context.Context, eventType events.Type, id string, payload map[string]any) error {
		got = append(got, publishedApprovalEvent{eventType, id, payload})
		return nil
	})
	return &got
}

// A chain request that moved to its next stage used to publish nothing, so
// nobody told the next stage's approvers it waited for them: the second
// approver of a two-stage purchase order only found it by opening the inbox.
// The decision that moves the stage now publishes approval.requested naming
// the next stage's approvers; the last decision publishes approval.decided.
func TestChainRequest_NextStageApproversAreAsked(t *testing.T) {
	recordOutcomes(t)
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)
	published := capturePublished(t)

	if _, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-chain", map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("stage 1 approval: %v", err)
	}
	if len(*published) != 1 || (*published)[0].eventType != events.ApprovalRequested || (*published)[0].id != "apr-chain" {
		t.Fatalf("after stage 1 published %#v, want one approval.requested for the request", *published)
	}
	stage2 := (*published)[0].payload
	if conv.ToInt(stage2["stage"]) != 2 {
		t.Fatalf("approval.requested stage = %v, want 2", stage2["stage"])
	}
	if approvers := approverTokens(stage2["approvers"]); len(approvers) != 1 || approvers[0] != "company_admin" {
		t.Fatalf("approval.requested approvers = %v, want the second stage's", approvers)
	}

	if _, err := inbox.Update(actingAs("admin-1", "company_admin"), "apr-chain", map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("stage 2 approval: %v", err)
	}
	if len(*published) != 2 || (*published)[1].eventType != events.ApprovalDecided {
		t.Fatalf("after stage 2 published %#v, want approval.decided last", *published)
	}
}

// A stage that needs two approvals stays where it is after the first one:
// nobody new is asked.
func TestChainRequest_ApprovalThatKeepsTheStageAsksNobody(t *testing.T) {
	recordOutcomes(t)
	inbox, repo := approvalInbox()
	chain := approvalchain.Chain{ID: "chain-2", Name: "Two supervisors", Stages: []approvalchain.Stage{
		{Name: "Supervisors", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: "supervisor"}, RequiredApprovals: 2},
	}}
	row, err := approvalchain.NewRequest(chain, chainTestRecordType, "rec-2", []string{"buyer"}, approvalDecidedAt)
	if err != nil {
		t.Fatal(err)
	}
	row["id"], row["tenant_id"], row["company_id"] = "apr-two", "t1", "c1"
	repo.Seed(approvalWorkflowEntity, row)
	published := capturePublished(t)

	if _, err := inbox.Update(actingAs("sup-1", "supervisor"), "apr-two", map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("first approval: %v", err)
	}
	if len(*published) != 0 {
		t.Fatalf("published %#v, want nothing while the stage waits for its second approval", *published)
	}
}
