package functions

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type spyGateAuthService struct {
	*stubAuthServiceForFunctions
	resetEmailCalls int
	updateUserCalls int
	createUserGate  plugincaps.Gate
	pinDirectGate   plugincaps.Gate
	changePINGate   plugincaps.Gate
	createPosGate   plugincaps.Gate
	updatePosGate   plugincaps.Gate
	removePosGate   plugincaps.Gate
}

func (s *spyGateAuthService) SendPasswordResetEmail(ctx context.Context, email, appURL string) error {
	s.resetEmailCalls++
	return s.stubAuthServiceForFunctions.SendPasswordResetEmail(ctx, email, appURL)
}

func (s *spyGateAuthService) UpdateUser(ctx context.Context, id string, req types.UpdateUserRequest) (*types.User, error) {
	s.updateUserCalls++
	return s.stubAuthServiceForFunctions.UpdateUser(ctx, id, req)
}

func (s *spyGateAuthService) CreateUserWithDetails(ctx context.Context, req types.CreateUserWithDetailsRequest) (*types.User, error) {
	s.createUserGate = plugincaps.GateFrom(ctx)
	return s.stubAuthServiceForFunctions.CreateUserWithDetails(ctx, req)
}

func (s *spyGateAuthService) ChangeEmployeePIN(ctx context.Context, userID, oldPIN, newPIN string) error {
	s.changePINGate = plugincaps.GateFrom(ctx)
	return s.stubAuthServiceForFunctions.ChangeEmployeePIN(ctx, userID, oldPIN, newPIN)
}

func (s *spyGateAuthService) ChangeEmployeePINDirect(ctx context.Context, employeeID, oldPIN, newPIN string) error {
	s.pinDirectGate = plugincaps.GateFrom(ctx)
	return s.stubAuthServiceForFunctions.ChangeEmployeePINDirect(ctx, employeeID, oldPIN, newPIN)
}

func (s *spyGateAuthService) CreatePosStaff(ctx context.Context, req types.CreatePosStaffRequest, setPIN func(context.Context, string) error) (*types.CreatePosStaffResponse, error) {
	s.createPosGate = plugincaps.GateFrom(ctx)
	return s.stubAuthServiceForFunctions.CreatePosStaff(ctx, req, setPIN)
}

func (s *spyGateAuthService) UpdatePosStaff(ctx context.Context, req types.UpdatePosStaffRequest) (*types.CreatePosStaffResponse, error) {
	s.updatePosGate = plugincaps.GateFrom(ctx)
	return s.stubAuthServiceForFunctions.UpdatePosStaff(ctx, req)
}

func (s *spyGateAuthService) RemovePosStaff(ctx context.Context, req types.RemovePosStaffRequest) error {
	s.removePosGate = plugincaps.GateFrom(ctx)
	return s.stubAuthServiceForFunctions.RemovePosStaff(ctx, req)
}

func TestSecurityFunctions_DelegatedPlatformOperatorRefused(t *testing.T) {
	spy := &spyGateAuthService{stubAuthServiceForFunctions: &stubAuthServiceForFunctions{}}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, Deps{Users: spy, Credentials: spy, RBAC: spy, Sessions: spy})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:                  "t-1",
		UserID:                    "op-1",
		Role:                      "platform_admin",
		DelegatedPlatformOperator: true,
	})
	for _, tc := range []struct {
		name string
		body string
	}{
		{"sendPasswordResetEmail", `{"user_id":"u-1"}`},
		{"resetUserPassword", `{"user_id":"u-1","new_password":"StrongPassword123!"}`},
	} {
		_, err := reg.Dispatch(ctx, tc.name, json.RawMessage(tc.body))
		if apperr.HTTPStatus(err) != http.StatusForbidden {
			t.Fatalf("%s for delegated platform operator: err=%v, want 403", tc.name, err)
		}
	}
	if spy.resetEmailCalls != 0 || spy.updateUserCalls != 0 {
		t.Fatalf("expected credentials calls blocked, got reset=%d update=%d", spy.resetEmailCalls, spy.updateUserCalls)
	}
}

func TestEmployeeAndPosStaffFunctions_PropagateMatchedGate(t *testing.T) {
	spy := &spyGateAuthService{stubAuthServiceForFunctions: &stubAuthServiceForFunctions{}}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, Deps{Users: spy, Credentials: spy, RBAC: spy, Sessions: spy})

	// Company admin holds pos:manage, so POS staff functions record pos:manage while changeEmployeePIN records employee:edit,
	// and createUserWithDetails keeps user:create for CreateUserWithDetails while passing pos:manage to ChangeEmployeePINDirect.
	adminCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "co-1", UserID: "adm-1", Role: "company_admin"})
	if _, err := reg.Dispatch(adminCtx, "changeEmployeePIN", json.RawMessage(`{"user_id":"u-1","new_pin":"4829"}`)); err != nil {
		t.Fatalf("changeEmployeePIN: %v", err)
	}
	if want := (plugincaps.Gate{Resource: "employee", Action: "edit"}); spy.changePINGate != want {
		t.Fatalf("changeEmployeePIN gate = %+v, want %+v", spy.changePINGate, want)
	}
	if _, err := reg.Dispatch(adminCtx, "createPosStaff", json.RawMessage(`{"full_name":"Noor","pos_role":"cashier","pin":"4829"}`)); err != nil {
		t.Fatalf("createPosStaff: %v", err)
	}
	if want := (plugincaps.Gate{Resource: "pos", Action: "manage"}); spy.createPosGate != want || spy.pinDirectGate != want {
		t.Fatalf("createPosStaff gates: create=%+v pin=%+v, want %+v", spy.createPosGate, spy.pinDirectGate, want)
	}
	if _, err := reg.Dispatch(adminCtx, "updatePosStaff", json.RawMessage(`{"employee_id":"e-1"}`)); err != nil {
		t.Fatalf("updatePosStaff: %v", err)
	}
	if want := (plugincaps.Gate{Resource: "pos", Action: "manage"}); spy.updatePosGate != want {
		t.Fatalf("updatePosStaff gate = %+v, want %+v", spy.updatePosGate, want)
	}
	if _, err := reg.Dispatch(adminCtx, "removePosStaff", json.RawMessage(`{"employee_id":"e-1"}`)); err != nil {
		t.Fatalf("removePosStaff: %v", err)
	}
	if want := (plugincaps.Gate{Resource: "pos", Action: "manage"}); spy.removePosGate != want {
		t.Fatalf("removePosStaff gate = %+v, want %+v", spy.removePosGate, want)
	}
	spy.pinDirectGate = plugincaps.Gate{}
	if _, err := reg.Dispatch(adminCtx, "createUserWithDetails", json.RawMessage(`{"email":"p@shop.lb","role_type":"cashier","pos_pin":"4829"}`)); err != nil {
		t.Fatalf("createUserWithDetails: %v", err)
	}
	if wantCreate := (plugincaps.Gate{Resource: "user", Action: "create"}); spy.createUserGate != wantCreate {
		t.Fatalf("createUserWithDetails gate = %+v, want %+v", spy.createUserGate, wantCreate)
	}
	if wantPin := (plugincaps.Gate{Resource: "pos", Action: "manage"}); spy.pinDirectGate != wantPin {
		t.Fatalf("createUserWithDetails PIN gate = %+v, want %+v", spy.pinDirectGate, wantPin)
	}

	// Verify manager fallback if pos:manage is absent and employee:* is granted.
	if !platformauth.HasPermission("manager", "pos", platformauth.ActionManage) {
		mgrCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "co-1", UserID: "mgr-1", Role: "manager"})
		if _, err := reg.Dispatch(mgrCtx, "createPosStaff", json.RawMessage(`{"full_name":"Tariq","pos_role":"cashier","pin":"1357"}`)); err != nil {
			t.Fatalf("manager createPosStaff: %v", err)
		}
		if want := (plugincaps.Gate{Resource: "employee", Action: "create"}); spy.createPosGate != want || spy.pinDirectGate != want {
			t.Fatalf("manager createPosStaff gates: create=%+v pin=%+v, want %+v", spy.createPosGate, spy.pinDirectGate, want)
		}
		if _, err := reg.Dispatch(mgrCtx, "updatePosStaff", json.RawMessage(`{"employee_id":"e-1"}`)); err != nil {
			t.Fatalf("manager updatePosStaff: %v", err)
		}
		if want := (plugincaps.Gate{Resource: "employee", Action: "edit"}); spy.updatePosGate != want {
			t.Fatalf("manager updatePosStaff gate = %+v, want %+v", spy.updatePosGate, want)
		}
	}
}
