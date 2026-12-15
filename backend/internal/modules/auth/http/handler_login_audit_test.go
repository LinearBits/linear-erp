package authhttp

import (
	"context"
	"fmt"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

type reasonRecordingWriter struct {
	audit.NullWriter
	action, reason string
}

func (w *reasonRecordingWriter) Write(_ context.Context, _, _, action string, payload map[string]any) {
	w.action = action
	w.reason, _ = payload["reason"].(string)
}

// A suspended account's failed login is audited as such: the handler must
// recognise the error the session service returns.
func TestAuditLoginFailure_SuspendedAccount(t *testing.T) {
	w := &reasonRecordingWriter{}
	h := &AuthHandler{auditWriter: w}

	h.auditLoginFailure(context.Background(), "user@example.com", fmt.Errorf("login: %w", authtypes.ErrUserSuspended))

	if w.action != "login_failure" || w.reason != "account_suspended" {
		t.Fatalf("audited action=%q reason=%q, want login_failure/account_suspended", w.action, w.reason)
	}
}

func TestAuditLoginFailure_InvalidCredentials(t *testing.T) {
	w := &reasonRecordingWriter{}
	h := &AuthHandler{auditWriter: w}

	h.auditLoginFailure(context.Background(), "user@example.com", authtypes.ErrInvalidCredentials)

	if w.reason != "invalid_credentials" {
		t.Fatalf("reason = %q, want invalid_credentials", w.reason)
	}
}
