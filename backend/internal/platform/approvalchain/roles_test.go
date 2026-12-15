package approvalchain

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

func TestRoleSatisfiesFollowsTheLineOfManagement(t *testing.T) {
	cases := []struct {
		required, role string
		want           bool
	}{
		{"company_admin", "company_admin", true},
		{"company_admin", "tenant_admin", true},
		{"company_admin", "owner", true},
		{"company_admin", "supervisor", false},
		{"supervisor", "supervisor", true},
		{"supervisor", "manager", true},
		{"supervisor", "company_admin", true},
		{"supervisor", "cashier", false},
		{"manager", "supervisor", false},
		{"tenant_admin", "company_admin", false},
		{"accountant", "company_admin", false},
		{"", "company_admin", false},
	}
	for _, c := range cases {
		if got := RoleSatisfies(c.required, c.role); got != c.want {
			t.Errorf("RoleSatisfies(%q, %q) = %v, want %v", c.required, c.role, got, c.want)
		}
	}
}

func TestDefaultApproverRoles(t *testing.T) {
	if got := DefaultApproverRoles(context.Background(), RecordPayrollRun); !reflect.DeepEqual(got, []string{RoleCompanyAdmin}) {
		t.Fatalf("payroll = %v", got)
	}
	if got := DefaultApproverRoles(context.Background(), RecordTimesheet); !reflect.DeepEqual(got, []string{RoleSupervisor, RoleCompanyAdmin}) {
		t.Fatalf("timesheet = %v", got)
	}
}

func TestWithAdminApprover(t *testing.T) {
	if got := WithAdminApprover([]string{"Finance_Manager", "finance_manager"}); !reflect.DeepEqual(got, []string{"finance_manager", RoleCompanyAdmin}) {
		t.Fatalf("got %v", got)
	}
	if got := WithAdminApprover([]string{RoleCompanyAdmin}); !reflect.DeepEqual(got, []string{RoleCompanyAdmin}) {
		t.Fatalf("got %v", got)
	}
}

func TestOtherApproverExistsForANamedUser(t *testing.T) {
	// Whether another named user can still decide is read from the company's
	// users: without a transaction to read them in, it is not assumed.
	if ok, err := OtherApproverExists(t.Context(), []string{"user:u-2"}, []string{"u-1"}); err == nil || ok {
		t.Fatalf("another named user, unread: ok=%v err=%v, want an error", ok, err)
	}
	ok, err := OtherApproverExists(t.Context(), []string{"user:u-1"}, []string{"u-1"})
	if err != nil || ok {
		t.Fatalf("only the requester is named: ok=%v err=%v", ok, err)
	}
}

// settingsRows answers the workflow settings read with fixed rows.
type settingsRows []map[string]any

func (r settingsRows) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r, int64(len(r)), nil
}

// A company that sends unrouted approvals to its administrator only: the
// supervisor no longer decides them; payroll and expenses were admin-only already.
func TestDefaultApproverRoles_FollowsTheCompanySetting(t *testing.T) {
	workflowsettings.SetReader(settingsRows{{"company_id": "c1", "setting_key": "default_approvers", "setting_value": `"admin_only"`}})
	t.Cleanup(func() { workflowsettings.SetReader(nil) })
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if got := DefaultApproverRoles(ctx, RecordTimesheet); !reflect.DeepEqual(got, []string{RoleCompanyAdmin}) {
		t.Fatalf("admin_only timesheet approvers = %v", got)
	}
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if got := DefaultApproverRoles(other, RecordTimesheet); !reflect.DeepEqual(got, []string{RoleSupervisor, RoleCompanyAdmin}) {
		t.Fatalf("another company keeps the default, got %v", got)
	}
}

// With admin self-approval off, a requester who administers the company does
// not decide their own request, even when nobody else could.
func TestCanSelfApprove_OffByCompanySetting(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	// The admin asked, and the only stage approver is the admin themself.
	row := map[string]any{
		"id":            "r1",
		"current_level": 1,
		SnapshotField: `{"id":"ch","name":"Spend","requester_ids":["u1"],"stages":[{"name":"Owner",` +
			`"approver":{"type":"user","user_id":"u1"},"required_approvals":1}]}`,
	}
	actor := Actor{UserID: "u1", Role: RoleCompanyAdmin}
	if ok, err := CanSelfApprove(ctx, row, actor); !ok || err != nil {
		t.Fatalf("default: the lone admin approver may self-approve, ok=%v err=%v", ok, err)
	}
	workflowsettings.SetReader(settingsRows{{"company_id": "c1", "setting_key": "allow_admin_self_approval", "setting_value": "false"}})
	t.Cleanup(func() { workflowsettings.SetReader(nil) })
	if ok, err := CanSelfApprove(ctx, row, actor); ok || err != nil {
		t.Fatalf("self-approval with the setting off: ok=%v err=%v", ok, err)
	}
}
