package approvalchain

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// roleHolders answers every read UsersWhoMayDecide and CheckNamedApprover
// make, from each active member's role types.
type roleHolders map[string][]string

func (h roleHolders) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	var out [][]string
	switch {
	case strings.Contains(sql, "FROM roles"):
	case strings.Contains(sql, "u.id::text = ANY($3)"):
		for _, id := range args[2].([]string) {
			if _, ok := h[id]; ok {
				out = append(out, []string{id})
			}
		}
	default:
		for id, roleTypes := range h {
			if len(args) > 2 && args[2].(string) != id {
				continue
			}
			for _, roleType := range roleTypes {
				out = append(out, []string{id, roleType, ""})
			}
		}
	}
	return &stringRows{rows: out}, nil
}

var twoManagersAndOwner = roleHolders{
	"owner": {"company_admin"}, "m1": {"manager"}, "m2": {"manager"}, "cashier": {"cashier"},
}

func ownerStage(required int, escalateTo string) map[string]any {
	stage := map[string]any{"name": "Owner", "approver": map[string]any{"type": "role", "role": "company_admin"}, "required_approvals": required}
	if escalateTo != "" {
		stage["sla_hours"] = 24
		stage["escalate_to"] = map[string]any{"type": "user", "user_id": escalateTo}
	}
	return map[string]any{"is_active": true, "stages": []any{
		map[string]any{"name": "Floor", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 3},
		stage,
	}}
}

// Each approval of a stage comes from a different person, so a stage asking
// for more approvals than people can give would leave every request waiting
// forever. The owner and two managers can give three manager approvals; one
// owner cannot give two owner approvals unless the stage escalates to someone.
func TestCheckNamedApprovers_RefusesAStageNobodyCanFill(t *testing.T) {
	err := CheckNamedApprovers(staffCtx(), twoManagersAndOwner, ownerStage(2, ""))
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "stage 2 (Owner) needs 2 approvals, but only 1 person") {
		t.Fatalf("a stage needing more approvals than people must be refused, got %v", err)
	}
	if err := CheckNamedApprovers(staffCtx(), twoManagersAndOwner, ownerStage(2, "m1")); err != nil {
		t.Fatalf("the escalation target is a second approver, got %v", err)
	}
	if err := CheckNamedApprovers(staffCtx(), twoManagersAndOwner, ownerStage(1, "")); err != nil {
		t.Fatalf("stages the company can fill were refused: %v", err)
	}
	tooMany := ownerStage(1, "")
	tooMany["stages"].([]any)[0].(map[string]any)["required_approvals"] = 4
	if err := CheckNamedApprovers(staffCtx(), twoManagersAndOwner, tooMany); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "stage 1 (Floor) needs 4 approvals, but only 3 people") {
		t.Fatalf("four manager approvals from three people must be refused, got %v", err)
	}
	draft := ownerStage(2, "")
	draft["is_active"] = false
	if err := CheckNamedApprovers(staffCtx(), twoManagersAndOwner, draft); err != nil {
		t.Fatalf("an inactive chain routes nothing and may be saved, got %v", err)
	}
}

// A chain routes the records of one company and its approvers are read from
// that company; saved without one it would be checked against nobody's staff.
func TestCheckNamedApprovers_RefusesAChainOutsideACompany(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	err := CheckNamedApprovers(ctx, twoManagersAndOwner, ownerStage(1, ""))
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "choose the company") {
		t.Fatalf("a chain without a company must be refused, got %v", err)
	}
}
