package credentials

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
)

// A manager credential never mints an unbound token (every consumer refuses
// it) or a login MFA-enrollment token.
func TestAttachApprovalToken_OnlyForManagerActions(t *testing.T) {
	approval.SetSigningSecret("attach-approval-test-secret")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	for _, tc := range []struct {
		action string
		want   bool
	}{
		{"", false},
		{"  ", false},
		{approval.ActionMFAEnrollment, false},
		{" MFA_Enrollment ", false},
		{approval.ActionVoidSale, true},
		{approval.ActionOpenSession, true},
	} {
		data := map[string]any{}
		attachApprovalToken(context.Background(), data, "mgr-1", "t1", "c1",
			types.ApprovalTarget{ApprovalAction: tc.action, ApprovalResourceID: "mgr-1"})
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
