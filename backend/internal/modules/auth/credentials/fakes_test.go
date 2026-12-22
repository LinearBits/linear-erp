package credentials

import (
	"context"
	"strings"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// testAppBaseURL is the server app URL tests get unless they set their own.
const testAppBaseURL = "https://app.example.com"

// newTestService builds a Service from d, filling every unset collaborator
// except Email and Lockout with a simple in-memory fake.
func newTestService(t *testing.T, d Deps) *Service {
	t.Helper()
	if d.Users == nil {
		d.Users = &fakeUsers{}
	}
	if d.Tokens == nil {
		d.Tokens = newMemoryTokenStore()
	}
	if d.AppBaseURL == "" {
		d.AppBaseURL = testAppBaseURL
	}
	if d.Sessions == nil {
		d.Sessions = &fakeSessions{}
	}
	if d.MFA == nil {
		d.MFA = fakeMFA{}
	}
	if d.RateLimiter == nil {
		rl := resilience.NewInMemoryRateLimiter()
		t.Cleanup(rl.Stop)
		d.RateLimiter = rl
	}
	if d.Audit == nil {
		d.Audit = platformaudit.NullWriter{}
	}
	if d.CRUD == nil {
		d.CRUD = crud.NewCRUDPort(testutil.NewMockEntityRepository())
	}
	if d.HR == nil {
		d.HR = plugincaps.NewCRUDHRLookup(d.CRUD)
	}
	if d.Registry == nil {
		reg := pluginkit.NewServiceRegistry()
		reg.Register(plugincaps.CapAuthorization, plugincaps.AuthorizationPort(authztest.DenyAll{}))
		d.Registry = reg
	}
	return NewService(d)
}

// testMailer returns an email service that accepts every message without
// sending it.
func testMailer() *platformemail.Service { return platformemail.NewService(acceptAllMailer{}) }

type acceptAllMailer struct{}

func (acceptAllMailer) Available() bool                                    { return true }
func (acceptAllMailer) Send(context.Context, string, string, string) error { return nil }

// fakeUsers keeps users in maps and implements only the repository methods
// the credential flows call; any other method panics on the nil embedded
// interface.
type fakeUsers struct {
	authrepo.UserRepository
	usersByID        map[string]*types.User
	usersByEmail     map[string]*types.User
	branchesByUserID map[string][]string
	rolesByUserID    map[string]string
	// activeCompanyRoles lists company IDs (per user) for UserHasActiveRoleForCompany.
	activeCompanyRoles map[string][]string
}

func (f *fakeUsers) FindByID(_ context.Context, id string) (*types.User, error) {
	if u, ok := f.usersByID[id]; ok {
		return u, nil
	}
	return nil, types.ErrUserNotFound
}

func (f *fakeUsers) FindByEmail(_ context.Context, email string) (*types.User, error) {
	if u, ok := f.usersByEmail[email]; ok {
		return u, nil
	}
	return nil, types.ErrUserNotFound
}

func (f *fakeUsers) Update(_ context.Context, u *types.User) error {
	if f.usersByID == nil {
		f.usersByID = make(map[string]*types.User)
	}
	if f.usersByEmail == nil {
		f.usersByEmail = make(map[string]*types.User)
	}
	cp := *u
	f.usersByID[u.ID] = &cp
	f.usersByEmail[u.Email] = &cp
	return nil
}

// UpdatePassword changes only the stored user's hash, as the repository does.
func (f *fakeUsers) UpdatePassword(_ context.Context, u *types.User) error {
	stored, ok := f.usersByID[u.ID]
	if !ok {
		return types.ErrUserNotFound
	}
	stored.PasswordHash = u.PasswordHash
	return nil
}

// GetEffectiveRolesForUser returns the user's mapped roles (comma separated),
// or "viewer".
func (f *fakeUsers) GetEffectiveRolesForUser(_ context.Context, userID string) ([]string, error) {
	if r, ok := f.rolesByUserID[userID]; ok {
		return strings.Split(r, ","), nil
	}
	return []string{"viewer"}, nil
}

func (f *fakeUsers) GetResolvedRoleIdentity(ctx context.Context, userID string) (*authrepo.ResolvedRoleIdentity, error) {
	roles, err := f.GetEffectiveRolesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	held := &authrepo.ResolvedRoleIdentity{WarehouseIDs: f.branchesByUserID[userID]}
	held.RoleType = roles[0]
	for _, role := range roles[1:] {
		held.Others = append(held.Others, tenant.RoleGrant{Role: role})
	}
	return held, nil
}

func (f *fakeUsers) UserHasActiveRoleForCompany(_ context.Context, userID, companyID string) (bool, error) {
	want := strings.TrimSpace(companyID)
	for _, c := range f.activeCompanyRoles[userID] {
		if strings.EqualFold(strings.TrimSpace(c), want) {
			return true, nil
		}
	}
	return false, nil
}

// fakeSessions records whose credentials were revoked.
type fakeSessions struct {
	revoked []string
}

func (f *fakeSessions) RevokeAllUserCredentials(_ context.Context, userID string) error {
	f.revoked = append(f.revoked, userID)
	return nil
}

// fakeMFA reports that no user has two-factor authentication enabled.
type fakeMFA struct{}

func (fakeMFA) TwoFactorEnabled(context.Context, *types.User, string) bool    { return false }
func (fakeMFA) VerifyToken(context.Context, *types.User, string, string) bool { return false }
