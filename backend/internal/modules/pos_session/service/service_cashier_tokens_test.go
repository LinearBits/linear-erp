package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type infraFailJWT struct {
	*stubJWTManager
}

func (infraFailJWT) ValidateToken(context.Context, string) (*authclaims.Claims, error) {
	return nil, authclaims.ErrAuthInfraFailure
}

func TestIssueSessionToken_RejectsMissingCompany(t *testing.T) {
	svc := &service{deps: pluginkit.ServiceDeps{JWT: newStubJWTManager()}, sessionTTL: 30 * time.Minute}
	for _, role := range []string{types.RoleCashier, types.RoleSupervisor, types.RolePosAdmin} {
		for _, companyID := range []string{"", " \t "} {
			token, err := svc.signSessionToken(&authclaims.Claims{UserID: "cashier", TenantID: "tenant", CompanyID: companyID, Role: role})
			if token != "" || apperr.ToCode(err) != apperr.CodeUnauthorized {
				t.Fatalf("role %s company %q: token must be empty and issuance unauthorized, got %v", role, companyID, err)
			}
		}
	}
}

func TestAuthInfraFailureMapsToServiceUnavailable(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	svc.deps.JWT = infraFailJWT{stubJWTManager: svc.deps.JWT.(*stubJWTManager)}
	ctx := adminCtx()

	if _, err := svc.VerifyDevice(ctx, "tok-any", "127.0.0.1", nil); apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("VerifyDevice infra error status = %d (%v), want 503", apperr.HTTPStatus(err), err)
	}
	if _, err := svc.CashierRefresh(ctx, types.CashierRefreshRequest{SessionToken: "sess-any"}, "127.0.0.1"); apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("CashierRefresh infra error status = %d (%v), want 503", apperr.HTTPStatus(err), err)
	}
}

func TestIdentifyAtTill_TrimsPINAndUncountsWrongRegister(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	withPIN(t, svc, "user-1", "1234", "cashier")
	if _, err := svc.CashierLogin(ctx, CashierLoginRequest{
		DeviceToken: bound.DeviceToken,
		UserID:      "user-1",
		PIN:         " 1234 ",
	}, ""); err != nil {
		t.Fatalf("trimmed PIN login failed: %v", err)
	}

	// Valid PIN assigned to a different register must return 403 without burning lockout attempts.
	origLoad := svc.loadPin
	svc.loadPin = func(c context.Context, till *types.DeviceRecord, uid string) (*types.PinRecord, error) {
		p, err := origLoad(c, till, uid)
		if p != nil {
			p.AllowedRegisterIDs = []string{"other-reg"}
		}
		return p, err
	}
	for i := 0; i < repository.MaxAttemptsBeforeLk+2; i++ {
		_, err := svc.CashierLogin(ctx, CashierLoginRequest{
			DeviceToken: bound.DeviceToken,
			UserID:      "user-1",
			PIN:         "1234",
		}, "")
		if err == nil || apperr.HTTPStatus(err) != http.StatusForbidden {
			t.Fatalf("attempt %d: got %v (status %d), want 403 forbidden without lockout", i, err, apperr.HTTPStatus(err))
		}
	}
}

func TestClaimDeviceLink_RejectsEmptyNFCPrefix(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	_, err := svc.ClaimDeviceLink(context.Background(), DeviceLinkClaimRequest{PairingToken: " lb-pair:   "}, "127.0.0.1")
	if err == nil || apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("got %v (code %q), want BadRequest", err, apperr.ToCode(err))
	}
}

var _ plugincaps.AuthorizationPort = (*stubAuth)(nil)

type stubAuth struct{ plugincaps.AuthorizationPort }
