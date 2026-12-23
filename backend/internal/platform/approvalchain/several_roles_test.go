package approvalchain

import (
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Somebody who works the till and also supervises decides as the supervisor,
// and the history names that role, not the first they hold.
func TestDecideCountsEveryRoleOfTheApprover(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	both := Actor{UserID: "u-both", Role: "accountant", Others: []tenant.RoleGrant{{Role: "supervisor"}}}
	step, err := Decide(row, both, StatusApproved, "", now)
	if err != nil {
		t.Fatal(err)
	}
	apply(row, step)
	history := History(row)
	if got := history[len(history)-1][HistoryRoleKey]; got != "supervisor" {
		t.Fatalf("decided as %v, want supervisor", got)
	}
	neither := Actor{UserID: "u-other", Role: "accountant", Others: []tenant.RoleGrant{{Role: "cashier"}}}
	if _, err := Decide(row, neither, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("two roles, neither of the stage: err = %v", err)
	}
}

// One person with the role of every stage is still one person: they count once
// within a stage, do not decide the next one too, and never their own request.
func TestSeveralRolesDoNotMakeSeveralApprovers(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	all := Actor{UserID: "u-all", Role: "company_admin", Others: []tenant.RoleGrant{{Role: "supervisor"}, {Role: "manager"}}}
	step, err := Decide(row, all, StatusApproved, "", now)
	if err != nil || step.Closes() || step.Patch["current_level"] != nil {
		t.Fatalf("one of two approvals: step=%#v err=%v", step, err)
	}
	apply(row, step)
	if _, err := Decide(row, all, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("the second approval by the same person: err = %v", err)
	}
	step, err = Decide(row, Actor{UserID: "u-sup", Role: "supervisor"}, StatusApproved, "", now)
	if err != nil {
		t.Fatal(err)
	}
	apply(row, step)
	row["current_level"] = 2
	if _, err := Decide(row, all, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("the next stage by the same person: err = %v", err)
	}

	own := twoStageRequest(t, now)
	requester := Actor{UserID: "u-buyer", Role: "inventory_staff", Others: []tenant.RoleGrant{{Role: "supervisor"}, {Role: "company_admin"}}}
	if _, err := Decide(own, requester, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("their own request through a second role: err = %v", err)
	}
}
