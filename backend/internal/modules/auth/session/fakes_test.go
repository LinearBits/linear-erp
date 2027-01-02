package session

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/authevents"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// newTestService builds a Service from d, filling any unset collaborator the
// tests do not care about with a no-op fake.
func newTestService(d Deps) *Service {
	if d.RefreshStore == nil {
		d.RefreshStore = platformauth.NewMemoryRefreshTokenStore()
	}
	if d.Events == nil {
		d.Events = authevents.NewPublisher(nil, nil)
	}
	if d.Tenants == nil {
		d.Tenants = &fakeTenants{}
	}
	if d.MFA == nil {
		d.MFA = &fakeMFA{}
	}
	if d.Preferences == nil {
		d.Preferences = &fakePreferences{}
	}
	if d.Roles == nil {
		d.Roles = &fakeRoles{}
	}
	return NewService(d)
}

// fakeUserRepo overrides only the repository methods the tests need; calling
// any other method panics on the nil embedded interface.
type fakeUserRepo struct {
	authrepo.UserRepository
	findByID                    func(ctx context.Context, id string) (*authtypes.User, error)
	findByIDForAuth             func(ctx context.Context, id string) (*authtypes.User, error)
	getCompanyTenantID          func(ctx context.Context, companyID string) (string, error)
	userHasActiveRoleForCompany func(ctx context.Context, userID, companyID string) (bool, error)
	getRoleForCompany           func(ctx context.Context, userID, companyID string) (*authrepo.ResolvedRoleIdentity, error)
	getEffectiveRoleForUser     func(ctx context.Context, userID string) (string, error)
	getTenantMFAEnforcement     func(ctx context.Context, tenantID string) (string, error)
	tenantLifecycle             string
}

// GetTenantMFAEnforcement is "off" for every tenant unless the func is set.
func (f *fakeUserRepo) GetTenantLifecycle(context.Context, string) (string, error) {
	return f.tenantLifecycle, nil
}

func (f *fakeUserRepo) GetTenantMFAEnforcement(ctx context.Context, tenantID string) (string, error) {
	if f.getTenantMFAEnforcement == nil {
		return "off", nil
	}
	return f.getTenantMFAEnforcement(ctx, tenantID)
}

func (f *fakeUserRepo) GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error) {
	if f.getEffectiveRoleForUser != nil {
		return f.getEffectiveRoleForUser(ctx, userID)
	}
	return f.UserRepository.GetEffectiveRoleForUser(ctx, userID)
}

func (f *fakeUserRepo) FindByID(ctx context.Context, id string) (*authtypes.User, error) {
	return f.findByID(ctx, id)
}

// FindByIDForAuth falls back to findByID so existing fakes that only set
// findByID keep working after SwitchCompany moved to the cross-tenant lookup.
func (f *fakeUserRepo) FindByIDForAuth(ctx context.Context, id string) (*authtypes.User, error) {
	if f.findByIDForAuth != nil {
		return f.findByIDForAuth(ctx, id)
	}
	if f.findByID != nil {
		return f.findByID(ctx, id)
	}
	return f.UserRepository.FindByIDForAuth(ctx, id)
}

func (f *fakeUserRepo) GetCompanyTenantID(ctx context.Context, companyID string) (string, error) {
	return f.getCompanyTenantID(ctx, companyID)
}

func (f *fakeUserRepo) UserHasActiveRoleForCompany(ctx context.Context, userID, companyID string) (bool, error) {
	return f.userHasActiveRoleForCompany(ctx, userID, companyID)
}

func (f *fakeUserRepo) GetRoleForCompany(
	ctx context.Context,
	userID, companyID string,
) (*authrepo.ResolvedRoleIdentity, error) {
	return f.getRoleForCompany(ctx, userID, companyID)
}

type fakeMFA struct {
	twoFactorEnabled     func(ctx context.Context, user *authtypes.User, tenantID string) bool
	verifyToken          func(ctx context.Context, user *authtypes.User, tenantID, token string) bool
	issueEnrollmentToken func(ctx context.Context, user *authtypes.User, tenantID string) string
}

func (f *fakeMFA) TwoFactorEnabled(ctx context.Context, user *authtypes.User, tenantID string) bool {
	if f.twoFactorEnabled == nil {
		return false
	}
	return f.twoFactorEnabled(ctx, user, tenantID)
}

func (f *fakeMFA) VerifyToken(ctx context.Context, user *authtypes.User, tenantID, token string) bool {
	if f.verifyToken == nil {
		return false
	}
	return f.verifyToken(ctx, user, tenantID, token)
}

func (f *fakeMFA) IssueEnrollmentToken(ctx context.Context, user *authtypes.User, tenantID string) string {
	if f.issueEnrollmentToken == nil {
		return ""
	}
	return f.issueEnrollmentToken(ctx, user, tenantID)
}

type fakePreferences struct {
	sync func(ctx context.Context, user *authtypes.User, patch authtypes.UserPreferencesPatch) error
}

func (*fakePreferences) Hydrate(context.Context, *authtypes.User) {}

func (f *fakePreferences) Sync(ctx context.Context, user *authtypes.User, patch authtypes.UserPreferencesPatch) error {
	if f.sync == nil {
		return nil
	}
	return f.sync(ctx, user, patch)
}

type fakeRoles struct {
	findActiveUserRole func(ctx context.Context, userID, tenantID, companyID, roleType string) (map[string]any, error)
	ensureUserRole     func(ctx context.Context, userID, roleType, tenantID, companyID string) error
}

func (f *fakeRoles) FindActiveUserRole(ctx context.Context, userID, tenantID, companyID, roleType string) (map[string]any, error) {
	if f.findActiveUserRole == nil {
		return nil, nil
	}
	return f.findActiveUserRole(ctx, userID, tenantID, companyID, roleType)
}

func (f *fakeRoles) EnsureUserRole(ctx context.Context, userID, roleType, tenantID, companyID string) error {
	if f.ensureUserRole == nil {
		return nil
	}
	return f.ensureUserRole(ctx, userID, roleType, tenantID, companyID)
}

// fakeTenants overrides only GetTenant; with no func set every tenant has no
// settings.
type fakeTenants struct {
	plugincaps.SystemLookupPort
	getTenant     func(ctx context.Context, tenantID string) (map[string]any, error)
	listCompanies func(ctx context.Context, tenantID string, limit, offset int32) ([]map[string]any, int64, error)
}

func (f *fakeTenants) GetTenant(ctx context.Context, tenantID string) (map[string]any, error) {
	if f.getTenant == nil {
		return nil, nil
	}
	return f.getTenant(ctx, tenantID)
}

func (f *fakeTenants) ListCompanies(ctx context.Context, tenantID string, limit, offset int32) ([]map[string]any, int64, error) {
	if f.listCompanies == nil {
		return nil, 0, nil
	}
	return f.listCompanies(ctx, tenantID, limit, offset)
}

// mfaEnforcementUsers returns a user repository whose tenants' MFA policy is
// policy(tenantID).
func mfaEnforcementUsers(policy func(tenantID string) string) *fakeUserRepo {
	return &fakeUserRepo{getTenantMFAEnforcement: func(_ context.Context, tenantID string) (string, error) {
		return policy(tenantID), nil
	}}
}
