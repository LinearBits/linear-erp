package mfa

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/pquerna/otp/totp"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestMFAEnrollment_BeginConfirmDisable(t *testing.T) {
	user := &types.User{
		ID:       "u1",
		Email:    "user@example.com",
		TenantID: "t1",
	}
	repo := &mfaTestUserRepo{
		prefs: &mfaPrefsRepo{byKey: map[string]*types.UserPreferences{}},
		user:  user,
	}
	svc := newTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})

	begin, err := svc.Begin(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if begin.OtpauthURL == "" {
		t.Fatal("expected otpauth url")
	}

	loaded, err := svc.loadSettings(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	pending := svc.storedSecret(ctx, user.ID, loaded, keyTOTPPending)
	if pending == "" {
		t.Fatal("expected pending secret")
	}

	// A wrong code is a field error (422), not a permission refusal.
	if _, err := svc.Confirm(ctx, "u1", "000000"); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for a wrong code, got %v", err)
	}

	code, err := totp.GenerateCode(pending, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	status, err := svc.Confirm(ctx, "u1", code)
	if err != nil || !status.Enrolled {
		t.Fatalf("confirm failed: %v status=%+v", err, status)
	}

	// The confirm code is spent, so disabling needs the next step's code.
	code, err = totp.GenerateCode(pending, time.Now().Add(totpPeriodSeconds*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	status, err = svc.Disable(ctx, "u1", code)
	if err != nil || status.Enrolled {
		t.Fatalf("disable failed: %v status=%+v", err, status)
	}
}

func TestMFAEnrollment_BeginReturnsNotFoundForMissingUser(t *testing.T) {
	repo := &mfaTestUserRepo{prefs: &mfaPrefsRepo{byKey: map[string]*types.UserPreferences{}}}
	svc := newTestService(repo)

	_, err := svc.Begin(context.Background(), "missing-user")
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusNotFound {
		t.Fatalf("expected typed not-found error, got %v", err)
	}
}
