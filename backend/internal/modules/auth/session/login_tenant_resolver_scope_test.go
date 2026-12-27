package session

import (
	"context"
	"errors"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyScopedResolverRepo struct {
	authrepo.UserRepository
	effectiveCompanyIDs []string
	identityCompanyIDs  []string
	canonicalCompanyID  string
	tenantWideRole      string
	lastSession         string // current_session JSON stored for the user
}

func (r *companyScopedResolverRepo) GetUserPreferences(context.Context, string, string) (*authtypes.UserPreferences, error) {
	if r.lastSession == "" {
		return nil, nil
	}
	return &authtypes.UserPreferences{CurrentSession: []byte(r.lastSession)}, nil
}

func (*companyScopedResolverRepo) GetCompanyTenantID(_ context.Context, companyID string) (string, error) {
	if companyID == "company-1" || companyID == "company-2" {
		return "tenant-1", nil
	}
	return "", nil
}

func (r *companyScopedResolverRepo) GetEffectiveRoleForUser(ctx context.Context, _ string) (string, error) {
	companyID := tenant.FromContext(ctx).CompanyID
	r.effectiveCompanyIDs = append(r.effectiveCompanyIDs, companyID)
	if r.tenantWideRole != "" {
		return r.tenantWideRole, nil
	}
	if companyID == "company-1" {
		return "cashier", nil
	}
	return "company_admin", nil
}

func (r *companyScopedResolverRepo) GetResolvedRoleIdentity(
	ctx context.Context,
	_ string,
) (*authrepo.ResolvedRoleIdentity, error) {
	companyID := tenant.FromContext(ctx).CompanyID
	r.identityCompanyIDs = append(r.identityCompanyIDs, companyID)
	if companyID == "" {
		companyID = r.canonicalCompanyID
		if companyID == "" {
			companyID = "company-1"
		}
	}
	if r.tenantWideRole != "" {
		return &authrepo.ResolvedRoleIdentity{RoleType: r.tenantWideRole, CompanyID: companyID}, nil
	}
	if companyID == "company-1" {
		return &authrepo.ResolvedRoleIdentity{RoleType: "cashier", CompanyID: companyID}, nil
	}
	return &authrepo.ResolvedRoleIdentity{RoleType: "company_admin", CompanyID: "company-2"}, nil
}

func (*companyScopedResolverRepo) GetUserCompaniesForJWT(context.Context, string) ([]claims.CompanyClaim, error) {
	return []claims.CompanyClaim{}, nil
}

func TestResolveTenantAndRole_UsesDefaultCompanyRoleWithoutCrossCompanyPrivilege(t *testing.T) {
	repo := &companyScopedResolverRepo{}
	svc := newTestService(Deps{Users: repo})
	user := &authtypes.User{
		ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-1", RoleType: "company_admin",
	}

	identity, err := svc.resolveTenantAndRole(context.Background(), user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Role != "cashier" || identity.CompanyID != "company-1" {
		t.Fatalf("identity=%+v, want cashier in company-1", identity)
	}
	if len(repo.effectiveCompanyIDs) == 0 || repo.effectiveCompanyIDs[0] != "company-1" ||
		len(repo.identityCompanyIDs) < 2 || repo.identityCompanyIDs[0] != "" || repo.identityCompanyIDs[1] != "company-1" {
		t.Fatalf("role lookup scopes effective=%v identity=%v", repo.effectiveCompanyIDs, repo.identityCompanyIDs)
	}
}

type identityReadFails struct{ companyScopedResolverRepo }

func (*identityReadFails) GetResolvedRoleIdentity(context.Context, string) (*authrepo.ResolvedRoleIdentity, error) {
	return nil, errors.New("connection reset")
}

// Without the identity the token would carry the role but not the branches it
// is limited to, which reads as every branch.
func TestResolveTenantAndRole_StopsWhenRoleIdentityCannotBeRead(t *testing.T) {
	svc := newTestService(Deps{Users: &identityReadFails{}})
	user := &authtypes.User{ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-1", RoleType: "cashier"}

	for _, requested := range []string{"", "tenant-1"} {
		if identity, err := svc.resolveTenantAndRole(context.Background(), user, requested, ""); err == nil {
			t.Fatalf("requested %q: signed in as %+v without the role's branches", requested, identity)
		}
	}
}

// A sign-in opens the company of the user's last session (stored on every
// sign-in and company switch) while a role still applies there.
func TestResolveTenantAndRole_OpensLastSessionCompany(t *testing.T) {
	repo := &companyScopedResolverRepo{
		tenantWideRole: "tenant_admin",
		lastSession:    `{"tenant_id":"tenant-1","company_id":"company-2","role_type":"tenant_admin"}`,
	}
	svc := newTestService(Deps{Users: repo})
	user := &authtypes.User{ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-1", RoleType: "tenant_admin"}

	identity, err := svc.resolveTenantAndRole(context.Background(), user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if identity.CompanyID != "company-2" {
		t.Fatalf("identity=%+v, want the last session's company-2", identity)
	}

	// A last session in another tenant or a company that is gone is ignored.
	for _, stale := range []string{
		`{"tenant_id":"tenant-9","company_id":"company-2"}`,
		`{"tenant_id":"tenant-1","company_id":"company-gone"}`,
	} {
		repo.lastSession = stale
		identity, err = svc.resolveTenantAndRole(context.Background(), user, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if identity.CompanyID != "company-1" {
			t.Fatalf("stale %s: identity=%+v, want company-1", stale, identity)
		}
	}
}

func TestResolveTenantAndRoleForRefresh_UsesDefaultCompanyRoleWithoutCrossCompanyPrivilege(t *testing.T) {
	repo := &companyScopedResolverRepo{}
	svc := newTestService(Deps{Users: repo})
	user := &authtypes.User{
		ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-1", RoleType: "company_admin",
	}

	identity, err := svc.resolveTenantAndRoleForRefresh(context.Background(), user, "tenant-1", "", "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Role != "cashier" || identity.CompanyID != "company-1" {
		t.Fatalf("identity=%+v, want cashier in company-1", identity)
	}
	if len(repo.effectiveCompanyIDs) == 0 || repo.effectiveCompanyIDs[0] != "company-1" ||
		len(repo.identityCompanyIDs) < 2 || repo.identityCompanyIDs[0] != "" || repo.identityCompanyIDs[1] != "company-1" {
		t.Fatalf("role lookup scopes effective=%v identity=%v", repo.effectiveCompanyIDs, repo.identityCompanyIDs)
	}
}

func TestResolveTenantAndRole_UsesCanonicalAssignmentWhenStoredDefaultIsStale(t *testing.T) {
	repo := &companyScopedResolverRepo{canonicalCompanyID: "company-2"}
	svc := newTestService(Deps{Users: repo})
	user := &authtypes.User{
		ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-1", RoleType: "cashier",
	}

	identity, err := svc.resolveTenantAndRole(context.Background(), user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Role != "company_admin" || identity.CompanyID != "company-2" {
		t.Fatalf("identity=%+v, want canonical company-2 administrator", identity)
	}
}

func TestResolveTenantAndRole_BlankStoredDefaultUsesDeterministicCanonicalCompany(t *testing.T) {
	repo := &companyScopedResolverRepo{canonicalCompanyID: "company-1"}
	svc := newTestService(Deps{Users: repo})
	user := &authtypes.User{ID: "user-1", TenantID: "tenant-1", RoleType: "company_admin"}

	identity, err := svc.resolveTenantAndRole(context.Background(), user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Role != "cashier" || identity.CompanyID != "company-1" {
		t.Fatalf("identity=%+v, want deterministic company-1 cashier", identity)
	}
}

func TestResolveTenantAndRole_TenantWideDefaultHasLoginRefreshParity(t *testing.T) {
	for _, test := range []struct {
		name    string
		resolve func(*Service, *authtypes.User) (*Identity, error)
	}{
		{name: "login", resolve: func(svc *Service, user *authtypes.User) (*Identity, error) {
			return svc.resolveTenantAndRole(context.Background(), user, "", "")
		}},
		{name: "refresh", resolve: func(svc *Service, user *authtypes.User) (*Identity, error) {
			return svc.resolveTenantAndRoleForRefresh(context.Background(), user, "tenant-1", "", "tenant-1")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &companyScopedResolverRepo{canonicalCompanyID: "company-1", tenantWideRole: "tenant_admin"}
			svc := newTestService(Deps{Users: repo})
			user := &authtypes.User{
				ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-2", RoleType: "cashier",
			}
			identity, err := test.resolve(svc, user)
			if err != nil {
				t.Fatal(err)
			}
			if identity.Role != "tenant_admin" || identity.CompanyID != "company-1" {
				t.Fatalf("identity=%+v, want tenant_admin landing in canonical company-1", identity)
			}
		})
	}
}

// signupResolverRepo holds the role rows of a self-signup account: one
// tenant-less setup_admin row, which no tenant policy admits.
type signupResolverRepo struct {
	authrepo.UserRepository
	lookupScopes []tenant.Scope
}

func (r *signupResolverRepo) ownRows(ctx context.Context) bool {
	scope := tenant.FromContext(ctx)
	r.lookupScopes = append(r.lookupScopes, scope)
	// Row-level security: a tenant-less row is read only by a bypassing scope.
	return scope.TenantID == "" && scope.IsSuperAdmin()
}

func (r *signupResolverRepo) GetEffectiveRoleForUser(ctx context.Context, _ string) (string, error) {
	if r.ownRows(ctx) {
		return "setup_admin", nil
	}
	return "", nil
}

func (r *signupResolverRepo) ResolveTenantForUser(ctx context.Context, _ string) (string, error) {
	r.ownRows(ctx)
	return "", nil
}

func (*signupResolverRepo) GetResolvedRoleIdentity(context.Context, string) (*authrepo.ResolvedRoleIdentity, error) {
	return nil, nil
}

func (*signupResolverRepo) GetUserCompaniesForJWT(context.Context, string) ([]claims.CompanyClaim, error) {
	return []claims.CompanyClaim{}, nil
}

func TestResolveTenantAndRole_SignupAccountWithoutATenantSignsIn(t *testing.T) {
	for _, test := range []struct {
		name    string
		resolve func(*Service, *authtypes.User) (*Identity, error)
	}{
		{name: "login", resolve: func(svc *Service, user *authtypes.User) (*Identity, error) {
			return svc.resolveTenantAndRole(context.Background(), user, "", "")
		}},
		{name: "refresh", resolve: func(svc *Service, user *authtypes.User) (*Identity, error) {
			return svc.resolveTenantAndRoleForRefresh(context.Background(), user, "", "", "")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &signupResolverRepo{}
			svc := newTestService(Deps{Users: repo})
			// As the user row loads: no tenant, and no role on the row itself.
			user := &authtypes.User{ID: "signup-user"}

			identity, err := test.resolve(svc, user)
			if err != nil {
				t.Fatalf("a verified signup account could not sign in: %v", err)
			}
			if identity.Role != "setup_admin" || identity.TenantID != "" {
				t.Fatalf("identity=%+v, want a tenant-less setup_admin", identity)
			}
			for _, scope := range repo.lookupScopes {
				if scope.UserID != "signup-user" {
					t.Fatalf("own-role lookup ran for user %q", scope.UserID)
				}
			}
		})
	}
}

func TestResolveTenantAndRoleForRefresh_KeepsTheSwitchedCompany(t *testing.T) {
	user := &authtypes.User{ID: "user-1", TenantID: "tenant-1", DefaultCompanyID: "company-1"}

	// Switched to company-2, where the person still has a role: stays there.
	svc := newTestService(Deps{Users: &companyScopedResolverRepo{}})
	identity, err := svc.resolveTenantAndRoleForRefresh(context.Background(), user, "tenant-1", "company-2", "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if identity.CompanyID != "company-2" || identity.Role != "company_admin" {
		t.Fatalf("identity=%+v, want company_admin in company-2", identity)
	}

	// A company the person no longer works in: back to the landing company.
	svc = newTestService(Deps{Users: &companyScopedResolverRepo{}})
	identity, err = svc.resolveTenantAndRoleForRefresh(context.Background(), user, "tenant-1", "company-9", "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if identity.CompanyID != "company-1" || identity.Role != "cashier" {
		t.Fatalf("identity=%+v, want cashier in landing company-1", identity)
	}
}
