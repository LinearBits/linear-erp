package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"golang.org/x/crypto/bcrypt"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubSessionLockout struct {
	checkErr error
	failures int
}

func (s *stubSessionLockout) Check(_ context.Context, _ string) error { return s.checkErr }
func (s *stubSessionLockout) FailureCount(_ context.Context, _ string) int {
	return s.failures
}
func (s *stubSessionLockout) RecordFailure(_ context.Context, _ string) { s.failures++ }
func (s *stubSessionLockout) RecordSuccess(_ context.Context, _ string) { s.failures = 0 }

func TestSessionCoverage_CheckUserStatusActive(t *testing.T) {
	svc := &Service{}
	if err := checkUserStatus(context.Background(), &types.User{Status: "active"}, svc); err != nil {
		t.Fatalf("active user: %v", err)
	}
}

func TestCheckUserStatus(t *testing.T) {
	svc := &Service{}
	ctx := context.Background()

	cases := []struct {
		status string
		want   error
	}{
		{"active", nil},
		{"", nil},
		{"suspended", apperr.Forbidden("user account is suspended")},
		{"deleted", apperr.Unauthorized("invalid email or password")},
		{"inactive", types.ErrUserDeactivated},
		// Every status the per-request check refuses is refused at sign-in
		// too (identity.AccountUsable): login no longer hands out tokens no
		// request accepts.
		{"pending", types.ErrUserDeactivated},
		{"invited", types.ErrUserDeactivated},
		{"some_future_status", types.ErrUserDeactivated},
	}
	for _, tc := range cases {
		err := checkUserStatus(ctx, &types.User{Status: tc.status}, svc)
		if tc.want == nil {
			if err != nil {
				t.Fatalf("status=%q: %v", tc.status, err)
			}
			continue
		}
		if err == nil || err.Error() != tc.want.Error() {
			t.Fatalf("status=%q: got %v want %v", tc.status, err, tc.want)
		}
	}
}

func TestVerifyPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	user := &types.User{ID: "u1", PasswordHash: string(hash)}
	svc := &Service{lockout: &stubSessionLockout{}}

	if err := svc.verifyPassword(context.Background(), user, "secret", "a@b.com"); err != nil {
		t.Fatalf("valid password: %v", err)
	}

	lockout := &stubSessionLockout{}
	svc.lockout = lockout
	err = svc.verifyPassword(context.Background(), user, "wrong", "a@b.com")
	if err == nil {
		t.Fatal("expected invalid password error")
	}
	if lockout.failures != 1 {
		t.Fatalf("failures=%d want 1", lockout.failures)
	}
}

func TestCheckLockout_BlocksWhenLocked(t *testing.T) {
	svc := &Service{
		lockout: &stubSessionLockout{checkErr: apperr.Forbidden("locked")},
	}
	err := svc.checkLockout(context.Background(), "user@example.com")
	if err == nil {
		t.Fatal("expected lockout error")
	}
}

func TestSwitchActiveRole(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass"), bcrypt.DefaultCost)
	user := &types.User{ID: "u1", Email: "u@example.com", PasswordHash: string(hash), TenantID: "t1"}

	t.Run("requires authentication", func(t *testing.T) {
		svc := newTestService(Deps{JWT: jwtMgr})
		_, err := svc.SwitchActiveRole(context.Background(), "cashier")
		if err == nil {
			t.Fatal("expected unauthorized")
		}
	})

	t.Run("requires role_type", func(t *testing.T) {
		svc := newTestService(Deps{JWT: jwtMgr})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})
		_, err := svc.SwitchActiveRole(ctx, "  ")
		if err == nil {
			t.Fatal("expected validation error")
		}
	})

	t.Run("forbidden when role not assigned", func(t *testing.T) {
		svc := newTestService(Deps{
			JWT: jwtMgr,
			Users: &fakeUserRepo{findByID: func(_ context.Context, userID string) (*types.User, error) {
				if userID == user.ID {
					return user, nil
				}
				return nil, errors.New("missing")
			}},
			Roles: &fakeRoles{findActiveUserRole: func(_ context.Context, _, _, _, _ string) (map[string]any, error) {
				return nil, nil
			}},
		})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})
		_, err := svc.SwitchActiveRole(ctx, "manager")
		if err == nil {
			t.Fatal("expected forbidden")
		}
	})

}

func TestPersistCurrentSessionRole(t *testing.T) {
	var synced bool
	svc := &Service{
		preferences: &fakePreferences{
			sync: func(_ context.Context, u *types.User, patch types.UserPreferencesPatch) error {
				if u.ID != "u1" || patch.CurrentSession == nil {
					t.Fatalf("unexpected sync user=%s patch=%+v", u.ID, patch)
				}
				synced = true
				return nil
			},
		},
	}
	svc.persistCurrentSessionRole(context.Background(), &types.User{ID: "u1"}, &Identity{
		TenantID: "t1", CompanyID: "c1", Role: "cashier",
	})
	if !synced {
		t.Fatal("expected preferences sync")
	}
}

func TestCheckUserStatusRejectsDisabledActiveAccount(t *testing.T) {
	disabled := false
	svc := &Service{}
	err := checkUserStatus(context.Background(), &types.User{Status: "active", IsActive: &disabled}, svc)
	if err == nil {
		t.Fatal("disabled user must not authenticate")
	}
}

// unknownEmailRepo finds no account for any email.
type unknownEmailRepo struct{ fakeUserRepo }

func (unknownEmailRepo) FindByEmail(context.Context, string) (*types.User, error) {
	return nil, types.ErrUserNotFound
}

// An unknown email counts toward the lockout like a wrong password: if only
// real accounts could be locked (or asked for a CAPTCHA), the lockout would
// tell which emails have accounts.
func TestLogin_UnknownEmailCountsTowardLockout(t *testing.T) {
	lockout := &stubSessionLockout{}
	svc := newTestService(Deps{Users: &unknownEmailRepo{}, Lockout: lockout})

	_, err := svc.Login(context.Background(), "nobody@example.com", "guess", "", "")
	if !errors.Is(err, types.ErrInvalidCredentials) {
		t.Fatalf("err=%v want invalid credentials", err)
	}
	if lockout.failures != 1 {
		t.Fatalf("failures=%d want 1", lockout.failures)
	}
}
