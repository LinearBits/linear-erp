package mfa

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/pquerna/otp/totp"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestLoginMFAEnrollment_TokenFlow(t *testing.T) {
	approval.SetSigningSecret("mfa-enrollment-test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	user := &types.User{ID: "u1", Email: "user@example.com", TenantID: "t1", Status: "active"}
	repo := newTestRepo(user)
	svc := newTestService(repo)
	ctx := context.Background()

	token := svc.IssueEnrollmentToken(ctx, user, "t1")
	if !strings.HasPrefix(token, "t1:") {
		t.Fatalf("token = %q", token)
	}

	for name, bad := range map[string]string{
		"empty":           "",
		"no tenant part":  strings.TrimPrefix(token, "t1:"),
		"other tenant":    "t2:" + strings.TrimPrefix(token, "t1:"),
		"tampered":        token[:len(token)-2] + "xx",
		"approval token":  mustIssue(t, "u1", "t1", approval.Binding{Action: approval.ActionVoidSale, ResourceID: "u1"}),
		"other user bind": mustIssue(t, "u1", "t1", approval.Binding{Action: approval.ActionMFAEnrollment, ResourceID: "u2"}),
	} {
		if _, err := svc.BeginLogin(ctx, bad); apperr.HTTPStatus(err) != http.StatusUnauthorized {
			t.Errorf("%s: want unauthorized, got %v", name, err)
		}
	}

	begin, err := svc.BeginLogin(ctx, token)
	if err != nil || begin.OtpauthURL == "" {
		t.Fatalf("begin: %v %+v", err, begin)
	}
	settings, _ := repo.prefs.get(ctx, "t1", "u1")
	pending := svc.storedSecret(ctx, "u1", parseSettings(settings.SecuritySettings), keyTOTPPending)
	code, err := totp.GenerateCode(pending, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmLogin(ctx, token, "000000"); err == nil {
		t.Fatal("wrong code accepted")
	}
	status, err := svc.ConfirmLogin(ctx, token, code)
	if err != nil || !status.Enrolled {
		t.Fatalf("confirm: %v %+v", err, status)
	}

	// Once enrolled, the token cannot restart or replace the authenticator.
	if _, err := svc.BeginLogin(ctx, token); err == nil {
		t.Fatal("enrollment token reused after enrollment")
	}
}

type errNonceStore struct{}

func (errNonceStore) Claim(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("nonce store down")
}

func TestLoginMFAEnrollment_PropagatesConsumeError(t *testing.T) {
	approval.SetSigningSecret("mfa-enrollment-test-secret")
	approval.SetNonceStore(errNonceStore{})
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	user := &types.User{ID: "u1", Email: "user@example.com", TenantID: "t1", Status: "active"}
	repo := newTestRepo(user)
	svc := newTestService(repo)
	ctx := context.Background()
	token := svc.IssueEnrollmentToken(ctx, user, "t1")
	begin, err := svc.BeginLogin(ctx, token)
	if err != nil || begin.OtpauthURL == "" {
		t.Fatalf("begin: %v %+v", err, begin)
	}
	settings, _ := repo.prefs.get(ctx, "t1", "u1")
	pending := svc.storedSecret(ctx, "u1", parseSettings(settings.SecuritySettings), keyTOTPPending)
	code, err := totp.GenerateCode(pending, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmLogin(ctx, token, code); err == nil {
		t.Fatal("nonce store error was swallowed")
	}
	// An authenticator that goes on without the answer would keep its recovery
	// codes from the user for good.
	if svc.TwoFactorEnabled(ctx, user, "t1") {
		t.Fatal("the authenticator went on, and the user was never shown the recovery codes")
	}
}

func TestLoginMFAEnrollment_RefusesInactiveUser(t *testing.T) {
	approval.SetSigningSecret("mfa-enrollment-test-secret")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	user := &types.User{ID: "u1", Email: "user@example.com", TenantID: "t1", Status: "suspended"}
	repo := newTestRepo(user)
	svc := newTestService(repo)
	token := svc.IssueEnrollmentToken(context.Background(), user, "t1")
	if _, err := svc.BeginLogin(context.Background(), token); !apperr.IsForbidden(err) {
		t.Fatalf("suspended user: want forbidden, got %v", err)
	}
}

func mustIssue(t *testing.T, user, tenantID string, b approval.Binding) string {
	t.Helper()
	tok, err := approval.Issue(user, tenantID, "", b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tenantID + ":" + tok
}
