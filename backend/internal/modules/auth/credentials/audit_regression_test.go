package credentials

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type auditFailingTokens struct{ TokenStore }

func (auditFailingTokens) Issue(context.Context, TokenKind, string, string, string, time.Time) error {
	return errors.New("token storage unavailable")
}

func TestAuditVerificationFailurePreservesAccountState(t *testing.T) {
	for _, cause := range []string{"mail unavailable", "token issue failed"} {
		t.Run(cause, func(t *testing.T) {
			yes := true
			user := &types.User{ID: "U1", Email: "user@example.com", IsVerified: &yes}
			users := &fakeUsers{usersByID: map[string]*types.User{"U1": user}}
			deps := Deps{Users: users}
			if cause == "token issue failed" {
				deps.Email = testMailer()
				deps.Tokens = auditFailingTokens{}
			}
			s := newTestService(t, deps)
			if err := s.SendEmailVerification(context.Background(), "U1"); err == nil {
				t.Fatal("expected delivery preparation failure")
			}
			if !*user.IsVerified || !*users.usersByID["U1"].IsVerified {
				t.Fatal("failed verification request disabled the account")
			}
		})
	}
}

func TestAuditCredentialEmailLookupsNormalizeInput(t *testing.T) {
	no := false
	user := &types.User{ID: "U1", Email: "user@example.com", IsVerified: &no}
	users := &fakeUsers{usersByID: map[string]*types.User{"U1": user}, usersByEmail: map[string]*types.User{user.Email: user}}
	tokens := newMemoryTokenStore()
	s := newTestService(t, Deps{Users: users, Tokens: tokens, Email: testMailer()})
	ctx := context.Background()
	if err := s.ResendVerificationEmail(ctx, " User@Example.COM ", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SendPasswordResetEmail(ctx, " User@Example.COM ", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if tokens.count("U1", TokenEmailVerify) != 1 || tokens.count("U1", TokenPasswordReset) != 1 {
		t.Fatal("normalized account did not receive both tokens")
	}
}

type auditPasswordUsers struct {
	authrepo.UserRepository
	err error
}

func (u auditPasswordUsers) FindByID(context.Context, string) (*types.User, error) { return nil, u.err }

func TestAuditPasswordChangeDistinguishesLookupFailure(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{
		{errors.New("database unavailable"), http.StatusInternalServerError},
		{types.ErrUserNotFound, http.StatusNotFound},
	} {
		s := newTestService(t, Deps{Users: auditPasswordUsers{err: tc.err}})
		err := s.ChangePassword(context.Background(), "U1", "Current-Pass-123", "Brand-New-Pass-9")
		if apperr.HTTPStatus(err) != tc.status {
			t.Fatalf("lookup %v: status=%d (%v)", tc.err, apperr.HTTPStatus(err), err)
		}
	}
}
