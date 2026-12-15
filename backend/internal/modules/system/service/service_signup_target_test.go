package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// hostTenants answers only the host lookup signup makes.
type hostTenants struct {
	repository.Repository
	byHost map[string]string
}

func (h hostTenants) GetTenantByHosts(_ context.Context, hosts []string) (*systemtypes.Tenant, error) {
	for _, host := range hosts {
		if id, ok := h.byHost[host]; ok {
			return &systemtypes.Tenant{BaseModel: store.BaseModel{ID: id}}, nil
		}
	}
	return nil, nil
}

func signupCtx(mode, tenantID, hint string) context.Context {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{SignupMode: mode, TenantID: tenantID})
	return tenant.WithSignupHint(ctx, hint)
}

func TestSignupTarget(t *testing.T) {
	s := &DefaultService{systemRepo: hostTenants{byHost: map[string]string{"noor": "11111111-1111-1111-1111-111111111111"}}}
	cases := []struct {
		name, mode, tenantID, hint string
		wantMode, wantTenant       string
	}{
		{"store host", tenant.SignupModeCustomer, "22222222-2222-2222-2222-222222222222", "", tenant.SignupModeCustomer, "22222222-2222-2222-2222-222222222222"},
		{"main host, no hint: owner", tenant.SignupModeTenantBootstrap, "", "", tenant.SignupModeTenantBootstrap, ""},
		{"API host, store hint: customer of that store", tenant.SignupModeTenantBootstrap, "", "noor", tenant.SignupModeCustomer, "11111111-1111-1111-1111-111111111111"},
	}
	for _, c := range cases {
		ctx, mode, err := s.signupTarget(signupCtx(c.mode, c.tenantID, c.hint))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		scope := tenant.FromContext(ctx)
		if mode != c.wantMode || scope.TenantID != c.wantTenant || scope.SignupMode != c.wantMode {
			t.Errorf("%s: mode=%q tenant=%q scope mode=%q, want %q %q", c.name, mode, scope.TenantID, scope.SignupMode, c.wantMode, c.wantTenant)
		}
	}
}

func TestSignupTarget_UnknownStoreHintIsRefusedNotAnOwner(t *testing.T) {
	s := &DefaultService{systemRepo: hostTenants{}}
	_, _, err := s.signupTarget(signupCtx(tenant.SignupModeTenantBootstrap, "", "nosuchstore"))
	if apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("err = %v, want a validation error", err)
	}
}
