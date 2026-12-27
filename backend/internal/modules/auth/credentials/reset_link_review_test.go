package credentials

import (
	"context"
	"net/http"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// countingLockout records failures per email and locks when told to.
type countingLockout struct {
	locked   bool
	failures map[string]int
}

func (l *countingLockout) Check(context.Context, string) error {
	if l.locked {
		return &platformauth.AccountLockedError{}
	}
	return nil
}

func (l *countingLockout) RecordFailure(_ context.Context, email string) {
	if l.failures == nil {
		l.failures = map[string]int{}
	}
	l.failures[email]++
}

// Changing the password ends the reset links already sent: whoever saw one
// before the change must not be able to set the password again with it.
func TestChangePassword_RevokesOutstandingResetLinks(t *testing.T) {
	const current = "Current-Pass-123"
	hash, err := bcrypt.GenerateFromPassword([]byte(current), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := &types.User{ID: "u1", TenantID: "t1", Email: "user@example.com", PasswordHash: string(hash)}
	users := &fakeUsers{
		usersByID:    map[string]*types.User{"u1": user},
		usersByEmail: map[string]*types.User{"user@example.com": user},
	}
	tokens := newMemoryTokenStore()
	svc := newTestService(t, Deps{Users: users, Tokens: tokens})

	if err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", ""); err != nil {
		t.Fatalf("send reset: %v", err)
	}
	if n := tokens.count("u1", TokenPasswordReset); n != 1 {
		t.Fatalf("reset tokens before change = %d, want 1", n)
	}
	if err := svc.ChangePassword(context.Background(), "u1", current, "Brand-New-Pass-9!"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	if n := tokens.count("u1", TokenPasswordReset); n != 0 {
		t.Fatalf("reset tokens after change = %d, want 0", n)
	}
}

// A link whose account was deleted after it was sent is an invalid link
// (404), not a server error.
func TestResetPassword_DeletedAccountIsInvalidLink(t *testing.T) {
	tokens := newMemoryTokenStore()
	svc := newTestService(t, Deps{Users: &fakeUsers{}, Tokens: tokens})
	raw := "deleted-account-token"
	if err := tokens.Issue(context.Background(), TokenPasswordReset, "gone", "t1", authTokenHash(raw), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ResetUserPasswordWithEmail(context.Background(), raw, "Brand-New-Pass-9!")
	if status := apperr.HTTPStatus(err); status != http.StatusNotFound {
		t.Fatalf("status = %d (%v), want 404", status, err)
	}
}

// A LinearBits member signs in through LinearBits only: forgot-password sends
// them no link, and a link cannot give the account a local password.
func TestPasswordReset_RefusesLinearBitsMember(t *testing.T) {
	member := &types.User{ID: "m1", TenantID: "t1", Email: "member@example.com", LinearBitsMember: true}
	users := &fakeUsers{
		usersByID:    map[string]*types.User{"m1": member},
		usersByEmail: map[string]*types.User{"member@example.com": member},
	}
	tokens := newMemoryTokenStore()
	svc := newTestService(t, Deps{Users: users, Tokens: tokens})

	if err := svc.SendPasswordResetEmail(context.Background(), "member@example.com", ""); err != nil {
		t.Fatalf("send reset: %v", err)
	}
	if n := tokens.count("m1", TokenPasswordReset); n != 0 {
		t.Fatalf("member got %d reset tokens, want 0", n)
	}

	raw := "member-token"
	if err := tokens.Issue(context.Background(), TokenPasswordReset, "m1", "t1", authTokenHash(raw), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResetUserPasswordWithEmail(context.Background(), raw, "Brand-New-Pass-9!"); apperr.HTTPStatus(err) != http.StatusNotFound {
		t.Fatalf("reset for member: %v, want invalid link", err)
	}
	if member.PasswordHash != "" {
		t.Fatal("member account was given a password")
	}
}

// The till's manager approval shares the sign-in lockout: a wrong password
// counts toward it, and a locked account is refused before any compare.
func TestVerifyManagerPassword_SharesLoginLockout(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Manager-Pass-1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &types.User{ID: "mgr", TenantID: "t1", Email: "mgr@example.com", PasswordHash: string(hash)}
	users := &fakeUsers{usersByEmail: map[string]*types.User{"mgr@example.com": mgr}}

	lockout := &countingLockout{}
	svc := newTestService(t, Deps{Users: users, Lockout: lockout})
	if _, err := svc.verifyManagerPassword(context.Background(), "t1", "mgr@example.com", "wrong", ""); err == nil {
		t.Fatal("wrong password accepted")
	}
	if _, err := svc.verifyManagerPassword(context.Background(), "t1", "nobody@example.com", "wrong", ""); err == nil {
		t.Fatal("unknown email accepted")
	}
	if lockout.failures["mgr@example.com"] != 1 || lockout.failures["nobody@example.com"] != 1 {
		t.Fatalf("lockout failures = %v, want one per email", lockout.failures)
	}

	lockout.locked = true
	_, err = svc.verifyManagerPassword(context.Background(), "t1", "mgr@example.com", "Manager-Pass-1!", "")
	if apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("locked account: %v, want the generic invalid-credentials refusal", err)
	}
}

// An outage of the lockout store says nothing about the password.
func TestVerifyManagerPassword_LockoutOutageIsNotAWrongPassword(t *testing.T) {
	svc := newTestService(t, Deps{Users: &fakeUsers{}, Lockout: platformauth.NewRedisLoginLockout(nil, 0, 0, 0)})
	_, err := svc.verifyManagerPassword(context.Background(), "t1", "mgr@example.com", "Manager-Pass-1!", "")
	if apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("lockout store down: %v, want service unavailable", err)
	}
}
