package credentials

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A manager credential never mints an unbound token (every consumer refuses
// it), a login MFA-enrollment token, a gift-card redemption token, or an
// arbitrary/unknown action.
func TestAttachApprovalToken_OnlyForManagerActions(t *testing.T) {
	approval.SetSigningSecret("attach-approval-test-secret")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	for _, tc := range []struct {
		action  string
		want    bool
		wantErr bool
	}{
		{"", false, false},
		{"  ", false, false},
		{approval.ActionMFAEnrollment, false, true},
		{" MFA_Enrollment ", false, true},
		{approval.ActionRedeemGiftCard, false, true},
		{"oidc_mfa_challenge", false, true},
		{"unknown_action", false, true},
		{approval.ActionVoidSale, true, false},
		{approval.ActionOpenSession, true, false},
	} {
		data := map[string]any{}
		err := (&Service{}).attachApprovalToken(context.Background(), data, "mgr-1", "t1", "c1",
			types.ApprovalTarget{ApprovalAction: tc.action, ApprovalResourceID: "mgr-1"})
		if tc.wantErr {
			if apperr.ToCode(err) != apperr.CodeBadRequest {
				t.Fatalf("action %q: err = %v, want bad_request", tc.action, err)
			}
		} else if err != nil {
			t.Fatalf("action %q: unexpected err = %v", tc.action, err)
		}
		token, got := data["approval_token"].(string)
		if got != tc.want {
			t.Fatalf("action %q: token issued = %v, want %v", tc.action, got, tc.want)
		}
		if got {
			c, err := approval.Verify(token, "t1", "c1", time.Now())
			if err != nil || c.Action != tc.action {
				t.Fatalf("action %q: claims %+v err %v", tc.action, c, err)
			}
		}
	}
}

// limitsPort answers one approver's limits.
type limitsPort struct {
	plugincaps.AuthorizationPort
	limits plugincaps.RoleLimits
}

func (l limitsPort) RoleLimitsForUser(context.Context, plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return l.limits, nil
}

// The right PIN of somebody whose own limit is lower approves nothing.
func TestAttachApprovalToken_RefusesBeyondTheApproversLimit(t *testing.T) {
	approval.SetSigningSecret("attach-approval-test-secret")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, limitsPort{limits: plugincaps.RoleLimits{MaxDiscountPercent: 25}})
	svc := &Service{registry: registry}

	for pct, want := range map[float64]bool{25: true, 25.5: false, 50: false} {
		data := map[string]any{}
		err := svc.attachApprovalToken(context.Background(), data, "sup-1", "t1", "",
			types.ApprovalTarget{ApprovalAction: approval.ActionApplyDiscount, ApprovalResourceID: "s1", ApprovalDiscountPct: &pct})
		if got := err == nil && data["approval_token"] != nil; got != want {
			t.Errorf("%v%%: approved = %v (%v), want %v", pct, got, err, want)
		}
		if !want && data["approval_token"] != nil {
			t.Errorf("%v%%: a refusal carried a token", pct)
		}
	}
}
