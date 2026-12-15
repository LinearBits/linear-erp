package approvalchain

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyStaff answers the two reads of CheckNamedApprover from a list of
// people: who is an active member, and which role types their assignments
// carry.
type companyStaff map[string][]string

func (c companyStaff) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	var out [][]string
	if strings.Contains(sql, "u.id::text = ANY($3)") {
		for _, id := range args[2].([]string) {
			if _, ok := c[id]; ok {
				out = append(out, []string{id})
			}
		}
		return &stringRows{rows: out}, nil
	}
	id := args[2].(string)
	for _, roleType := range c[id] {
		out = append(out, []string{id, roleType, ""})
	}
	return &stringRows{rows: out}, nil
}

type stringRows struct {
	rows [][]string
	at   int
}

func (r *stringRows) Close()                                       {}
func (r *stringRows) Err() error                                   { return nil }
func (r *stringRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *stringRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *stringRows) Values() ([]any, error)                       { return nil, nil }
func (r *stringRows) RawValues() [][]byte                          { return nil }
func (r *stringRows) Conn() *pgx.Conn                              { return nil }
func (r *stringRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }
func (r *stringRows) Next() bool                                   { r.at++; return r.at <= len(r.rows) }
func (r *stringRows) Scan(dest ...any) error {
	for i, d := range dest {
		*(d.(*string)) = r.rows[r.at-1][i]
	}
	return nil
}

func staffCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

var shopStaff = companyStaff{
	"owner":      {"company_admin"},
	"manager":    {"manager"},
	"supervisor": {"supervisor"},
	// A custom role based on supervisor is held through an assignment that
	// carries the base role type.
	"floor-lead": {"cashier", "supervisor"},
	"cashier":    {"cashier"},
	"stock":      {"inventory_manager"},
}

// A named approver must be someone the Approvals inbox lets decide: a cashier
// named on a stage would leave every request waiting for a person who is
// refused when they try.
func TestCheckNamedApprover(t *testing.T) {
	for user, want := range map[string]string{
		"owner": "", "manager": "", "supervisor": "", "floor-lead": "",
		"cashier": CannotApprove, "stock": CannotApprove,
		"left-the-company": NotAMember, "": NotAMember,
	} {
		got, err := CheckNamedApprover(staffCtx(), shopStaff, user)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", user, got, err, want)
		}
	}
}

func chainNaming(userID, escalateTo string) map[string]any {
	stage := map[string]any{"name": "Owner sign-off", "approver": map[string]any{"type": "user", "user_id": userID}, "required_approvals": 1}
	if escalateTo != "" {
		stage["escalate_to"] = map[string]any{"type": "user", "user_id": escalateTo}
		stage["sla_hours"] = 24
	}
	return map[string]any{"stages": []any{
		map[string]any{"name": "Floor", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1},
		stage,
	}}
}

func TestCheckNamedApprovers_RefusesAPersonWhoCannotDecide(t *testing.T) {
	if err := CheckNamedApprovers(staffCtx(), shopStaff, chainNaming("owner", "manager")); err != nil {
		t.Fatalf("a chain naming people who can decide was refused: %v", err)
	}
	for name, doc := range map[string]map[string]any{
		"the stage approver":    chainNaming("cashier", ""),
		"the escalation target": chainNaming("owner", "stock"),
		"someone who has left":  chainNaming("left-the-company", ""),
	} {
		err := CheckNamedApprovers(staffCtx(), shopStaff, doc)
		if err == nil || !strings.Contains(err.Error(), "stage 2 (Owner sign-off)") {
			t.Errorf("%s: the chain must be refused naming the stage, got %v", name, err)
		}
	}
	err := CheckNamedApprovers(staffCtx(), shopStaff, chainNaming("cashier", ""))
	if err == nil || !strings.Contains(err.Error(), "cannot approve requests") {
		t.Fatalf("the refusal must say the person cannot approve, got %v", err)
	}
}
