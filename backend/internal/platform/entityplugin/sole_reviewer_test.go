package entityplugin

import (
	"context"
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

type othersAuthz struct {
	plugincaps.AuthorizationPort
	others int
	err    error
	asked  *plugincaps.AuthorizeRequest
}

func (a othersAuthz) CountCompanyApprovers(_ context.Context, req plugincaps.AuthorizeRequest, _ int) (int, error) {
	if a.asked != nil {
		*a.asked = req
	}
	return a.others, a.err
}

type settingRows []map[string]any

func (r settingRows) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r, int64(len(r)), nil
}

// The only administrator decides their own record when nobody else could;
// anybody else, and an administrator with a colleague who could, is refused.
func TestRejectSelfApprovalLetsTheOnlyReviewerThrough(t *testing.T) {
	own := map[string]any{"employee_id": "e1", "created_by_id": "u1"}
	broken, refused := errors.New("role table is gone"), errors.New("refused")
	for name, tc := range map[string]struct {
		role  string
		authz othersAuthz
		off   bool
		want  error
	}{
		"the only administrator":           {role: "company_admin"},
		"the only workspace administrator": {role: "tenant_admin"},
		"somebody else could":              {role: "company_admin", authz: othersAuthz{others: 1}, want: refused},
		"a manager":                        {role: "manager", want: refused},
		"switched off":                     {role: "company_admin", off: true, want: refused},
		"nobody can count them":            {role: "company_admin", authz: othersAuthz{err: plugincaps.ErrApproverCountUnavailable}, want: refused},
		"the count failed":                 {role: "company_admin", authz: othersAuthz{err: broken}, want: broken},
	} {
		t.Run(name, func(t *testing.T) {
			var asked plugincaps.AuthorizeRequest
			tc.authz.asked = &asked
			if tc.off {
				workflowsettings.SetReader(settingRows{{"company_id": "c1", "setting_key": workflowsettings.KeyAllowAdminSelfApproval, "setting_value": "false"}})
				t.Cleanup(func() { workflowsettings.SetReader(nil) })
			}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "e1", Role: tc.role})
			err := RejectSelfApproval(ctx, Reviewers{Authz: tc.authz, Resource: "expense", Action: plugincaps.ActionApprove}, own, "expense")
			switch {
			case tc.want == nil:
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if asked.UserID != "u1" || asked.CompanyID != "c1" || asked.Resource != "expense" || asked.Action != plugincaps.ActionApprove {
					t.Fatalf("asked for %+v", asked)
				}
			case errors.Is(tc.want, broken):
				if !errors.Is(err, broken) {
					t.Fatalf("err = %v, want the failed count", err)
				}
			case !apperr.IsForbidden(err):
				t.Fatalf("err = %v, want forbidden", err)
			}
		})
	}
}
