package reach

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// people answers the limits of each user's built-in role.
type people struct {
	authztest.DenyAll
	roles map[string]string
}

func (p people) RoleLimitsForUser(_ context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	role := p.roles[req.UserID]
	if role == "" {
		return plugincaps.RoleLimits{}, apperr.Forbidden("no such permission")
	}
	if role == "broken" {
		return plugincaps.RoleLimits{}, errors.New("database is down")
	}
	l := authcore.GetRoleLimits(role)
	return plugincaps.RoleLimits{
		MaxDiscountPercent: l.MaxDiscountPercent, DiscountTier: l.DiscountTier,
		CanRefund: l.CanRefund, MaxRefundAmount: l.MaxRefundAmount,
	}, nil
}

type settings struct {
	rows []map[string]any
	err  error
}

func (s settings) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return s.rows, int64(len(s.rows)), s.err
}

func f(v float64) *float64 { return &v }

func TestProblem(t *testing.T) {
	auth := people{roles: map[string]string{"samir": "supervisor", "mona": "manager", "omar": "tenant_admin"}}
	const higher = "ask somebody with a higher limit"
	for name, tc := range map[string]struct {
		user string
		self bool
		step Step
		want string
	}{
		"a supervisor within their limit": {user: "samir", step: Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(25)}},
		"a supervisor beyond it":          {user: "samir", step: Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(50)}, want: "this approver's limit is 25% and the discount is 50%; " + higher},
		"told on their own device":        {user: "samir", self: true, step: Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(33.333)}, want: "your limit is 25% and the discount is 33.33%; leave it for somebody with a higher limit"},
		"a manager at their limit":        {user: "mona", step: Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(50)}},
		"a manager beyond it":             {user: "mona", step: Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(50.01)}, want: "this approver's limit is 50% and the discount is 50.01%; " + higher},
		"an owner":                        {user: "omar", step: Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(100)}},
		"a till that names no percentage": {user: "samir", step: Step{Action: approval.ActionApplyDiscount}},
		"a refund within the limit":       {user: "samir", step: Step{Action: approval.ActionProcessReturn, Amount: f(500)}},
		"a refund beyond it":              {user: "samir", step: Step{Action: approval.ActionProcessReturn, Amount: f(500.5)}, want: "this approver's limit is 500.00 and the refund is 500.50; " + higher},
		"cash for a card sale":            {user: "samir", step: Step{Action: approval.ActionCashRefund, Amount: f(900)}},
		"no right to the step":            {user: "nobody", step: Step{Action: approval.ActionProcessReturn, Amount: f(1)}, want: "this approver's role does not cover this step; ask a manager"},
		"a step without a limit":          {user: "nobody", step: Step{Action: approval.ActionOpenSession, Amount: f(1000)}},
	} {
		got, err := Problem(context.Background(), auth, settings{}, Approver{UserID: tc.user, TenantID: "t1", CompanyID: "c1", Self: tc.self}, tc.step)
		if err != nil || got != tc.want {
			t.Errorf("%s: got (%q, %v), want %q", name, got, err, tc.want)
		}
	}
}

func TestProblemReadsTheCompanysOwnCaps(t *testing.T) {
	auth := people{roles: map[string]string{"samir": "supervisor"}}
	rows := []map[string]any{{"setting_key": possettings.KeyMaxDiscountPctSupervisor, "setting_value": 60}}
	got, err := Problem(context.Background(), auth, settings{rows: rows}, Approver{UserID: "samir", TenantID: "t1", CompanyID: "c1"},
		Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(50)})
	if err != nil || got != "" {
		t.Fatalf("got (%q, %v), want the company's 60%% cap to cover it", got, err)
	}
}

func TestProblemNeverGuessesPastAFailedRead(t *testing.T) {
	step := Step{Action: approval.ActionApplyDiscount, DiscountPercent: f(50)}
	who := Approver{UserID: "x", TenantID: "t1", CompanyID: "c1"}
	if _, err := Problem(context.Background(), people{roles: map[string]string{"x": "broken"}}, settings{}, who, step); err == nil {
		t.Error("unreadable limits passed")
	}
	if _, err := Problem(context.Background(), people{roles: map[string]string{"x": "supervisor"}}, settings{err: errors.New("down")}, who, step); err == nil {
		t.Error("unreadable settings passed")
	}
}
