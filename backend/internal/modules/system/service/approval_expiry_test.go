package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func systemScope() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

// A chain request that waited past the company's limit is rejected in the
// system's name (Settings > Workflow, auto-reject), and its record moves back
// with the reason, as on any rejection.
func TestExpireRequest_RejectsAChainRequestAndMovesItsRecord(t *testing.T) {
	outcomes := recordOutcomes(t)
	// Building the inbox installs the expirer the monitors job calls.
	_, repo := approvalInbox()
	seedChainRequest(t, repo)

	if err := approvalchain.ExpireRequest(systemScope(), "apr-chain", "No decision within 7 days"); err != nil {
		t.Fatalf("expire: %v", err)
	}
	row, err := repo.Get(context.Background(), approvalWorkflowEntity, "apr-chain")
	if err != nil {
		t.Fatal(err)
	}
	if conv.AsString(row["status"]) != "rejected" {
		t.Fatalf("status = %v, want rejected", row["status"])
	}
	history := approvalchain.History(row)
	last := history[len(history)-1]
	if last[approvalchain.HistoryRoleKey] != approvalchain.SystemDecider || last[approvalchain.HistoryDecisionKey] != "rejected" {
		t.Fatalf("closing decision = %v, want a system rejection", last)
	}
	if len(*outcomes) != 1 || (*outcomes)[0].decision != "rejected" || !strings.Contains((*outcomes)[0].reason, "7 days") {
		t.Fatalf("outcomes = %#v, want the record rejected with the reason", *outcomes)
	}
}

// Only the system can decide a request without being one of its approvers:
// a caller cannot reach the expiry path through the inbox.
func TestExpiry_IsNotAnInboxDecision(t *testing.T) {
	inbox, repo := approvalInbox()
	seedChainRequest(t, repo)
	if _, err := inbox.Update(actingAs("acct-1", "accountant"), "apr-chain", map[string]any{"status": "rejected", approvalReasonField: "late"}); err == nil {
		t.Fatal("a non-approver rejected the request")
	}
	if _, err := inbox.Update(approvalchain.WithSystemExpiry(systemScope()), "apr-chain", map[string]any{"status": "approved"}); err == nil {
		t.Fatal("the system approved an expired request")
	}
}
