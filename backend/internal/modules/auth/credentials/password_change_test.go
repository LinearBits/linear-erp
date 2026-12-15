package credentials

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"golang.org/x/crypto/bcrypt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func newChangePasswordService(t *testing.T, current string) (*Service, *types.User) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(current), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := &types.User{ID: "u1", PasswordHash: string(hash)}
	users := &fakeUsers{usersByID: map[string]*types.User{"u1": user}}
	rl := resilience.NewInMemoryRateLimiter()
	t.Cleanup(rl.Stop)
	svc := newTestService(t, Deps{Users: users, RateLimiter: rl})
	return svc, user
}

func TestChangePassword_Errors(t *testing.T) {
	const current = "Current-Pass-123"
	tests := []struct {
		name       string
		oldPw      string
		newPw      string
		wantStatus int
		wantField  string
		wantReason string
	}{
		{"wrong current password is 422 not 401", "Wrong-Pass-1234", "Brand-New-Pass-9", http.StatusUnprocessableEntity, "old_password", "invalid_current_password"},
		{"new equals current", current, current, http.StatusUnprocessableEntity, "new_password", "password_unchanged"},
		{"too short", current, "Short-1a", http.StatusUnprocessableEntity, "new_password", "weak_password"},
		{"missing special char", current, "NoSpecialChars123", http.StatusUnprocessableEntity, "new_password", "weak_password"},
		{"missing fields", "", "Brand-New-Pass-9", http.StatusUnprocessableEntity, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, user := newChangePasswordService(t, current)
			before := user.PasswordHash
			err := svc.ChangePassword(context.Background(), "u1", tc.oldPw, tc.newPw)
			var ae *apperr.AppError
			if !errors.As(err, &ae) {
				t.Fatalf("want AppError, got %v", err)
			}
			if ae.Status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (%v)", ae.Status, tc.wantStatus, err)
			}
			if tc.wantField != "" {
				details, _ := ae.Details.(map[string]any)
				if details["field"] != tc.wantField || details["reason"] != tc.wantReason {
					t.Fatalf("details = %v, want field=%s reason=%s", ae.Details, tc.wantField, tc.wantReason)
				}
			}
			if user.PasswordHash != before {
				t.Fatal("password hash must not change on a rejected request")
			}
		})
	}
}

func TestChangePassword_ThrottlesWrongCurrentPasswordGuesses(t *testing.T) {
	const current = "Current-Pass-123"
	svc, _ := newChangePasswordService(t, current)
	ctx := context.Background()
	for i := 0; i < passwordChangeAttemptLimit; i++ {
		if err := svc.ChangePassword(ctx, "u1", "Wrong-Pass-1234", "Brand-New-Pass-9"); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Fatalf("attempt %d: want 422, got %v", i, err)
		}
	}
	err := svc.ChangePassword(ctx, "u1", current, "Brand-New-Pass-9")
	if apperr.HTTPStatus(err) != http.StatusTooManyRequests {
		t.Fatalf("want 429 after %d failures even with the right password, got %v", passwordChangeAttemptLimit, err)
	}
}

func TestChangePassword_SuccessDoesNotCountAsFailure(t *testing.T) {
	const current = "Current-Pass-123"
	svc, user := newChangePasswordService(t, current)
	ctx := context.Background()
	for i := 0; i < passwordChangeAttemptLimit-1; i++ {
		_ = svc.ChangePassword(ctx, "u1", "Wrong-Pass-1234", "Brand-New-Pass-9")
	}
	if err := svc.ChangePassword(ctx, "u1", current, "Brand-New-Pass-9"); err != nil {
		t.Fatalf("change with the right password: %v", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Brand-New-Pass-9")) != nil {
		t.Fatal("new password should be stored")
	}
}

// suspendedMeanwhileUsers hands out a copy of the user and then suspends the
// stored one: an administrator's write that lands while the password hashes.
type suspendedMeanwhileUsers struct{ *fakeUsers }

func (u suspendedMeanwhileUsers) FindByID(ctx context.Context, id string) (*types.User, error) {
	stored, err := u.fakeUsers.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	read := *stored
	stored.Status = "suspended"
	return &read, nil
}

// Hashing takes about half a second; a suspension that lands in between must
// survive the password write.
func TestChangePassword_KeepsAStatusChangedWhileItHashed(t *testing.T) {
	const current = "Current-Pass-123"
	hash, err := bcrypt.GenerateFromPassword([]byte(current), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	stored := &types.User{ID: "u1", Email: "u1@example.com", Status: "active", PasswordHash: string(hash)}
	users := &fakeUsers{usersByID: map[string]*types.User{"u1": stored}}
	svc := newTestService(t, Deps{Users: suspendedMeanwhileUsers{users}})

	if err := svc.ChangePassword(context.Background(), "u1", current, "Brand-New-Pass-9"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	after := users.usersByID["u1"]
	if after.Status != "suspended" {
		t.Fatalf("status = %q: the password change wrote the old status back", after.Status)
	}
	if bcrypt.CompareHashAndPassword([]byte(after.PasswordHash), []byte("Brand-New-Pass-9")) != nil {
		t.Fatal("new password should be stored")
	}
}
