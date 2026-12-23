package capabilities

import (
	"context"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PasswordVerifier checks an account password under the login lockout
// (auth/credentials).
type PasswordVerifier interface {
	VerifyAccountPassword(ctx context.Context, email, password string) error
}

// UserAccounts creates accounts and keeps a linked employee's login in step
// with their employment (auth/users).
type UserAccounts interface {
	UserCreator
	SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error
	CheckEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error
	EnsureCompanyEmployee(ctx context.Context, userID, tenantID, companyID, roleType string) error
}

// RoleGiver decides which roles a caller may give (auth/rbac).
type RoleGiver interface {
	CheckRolesToGive(ctx context.Context, companyID string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error)
}

type userWritePort struct {
	repo      authrepo.UserRepository
	users     UserAccounts
	passwords PasswordVerifier
	roles     RoleGiver
}

// NewUserWritePort adapts the auth user repository, user accounts, password
// checks and role rules to plugincaps.UserWritePort.
func NewUserWritePort(repo authrepo.UserRepository, users UserAccounts, passwords PasswordVerifier, roles RoleGiver) plugincaps.UserWritePort {
	return &userWritePort{repo: repo, users: users, passwords: passwords, roles: roles}
}

func (p *userWritePort) CheckRolesToGive(ctx context.Context, companyID string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	return p.roles.CheckRolesToGive(ctx, companyID, roles)
}

func (p *userWritePort) FindByEmail(ctx context.Context, email string) (*plugincaps.UserWriteInfo, error) {
	u, err := p.repo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	return userWriteInfoFromUser(u), nil
}

func (p *userWritePort) FindByIDForAuth(ctx context.Context, id string) (*plugincaps.UserWriteInfo, error) {
	u, err := p.repo.FindByIDForAuth(ctx, id)
	if err != nil {
		return nil, err
	}
	return userWriteInfoFromUser(u), nil
}

// AddCompanyAccess grants the role and gives the member an employee record in
// the company (an accepted invitation to a second company).
func (p *userWritePort) AddCompanyAccess(ctx context.Context, access plugincaps.UserCompanyAccessWrite) error {
	if err := entitlements.AdmitPeople(ctx, tenant.FromContext(ctx).TenantID, func() error {
		return p.repo.AddCompanyAccess(ctx, userCompanyAccessFromWrite(access))
	}); err != nil {
		return err
	}
	return p.users.EnsureCompanyEmployee(ctx, access.UserID, tenant.FromContext(ctx).TenantID, access.CompanyID, access.RoleType)
}

func (p *userWritePort) GetCompanyTenantID(ctx context.Context, companyID string) (string, error) {
	return p.repo.GetCompanyTenantID(ctx, companyID)
}

func (p *userWritePort) GetCompanyDisplayName(ctx context.Context, companyID string) (string, error) {
	return p.repo.GetCompanyDisplayName(ctx, companyID)
}

func (p *userWritePort) CreateUser(ctx context.Context, input plugincaps.UserCreateInput) (*plugincaps.UserWriteInfo, error) {
	// The employee record takes the strongest role as its till role, as with a
	// single one.
	roleType := ""
	if len(input.Roles) > 0 {
		input.Role, roleType = "", input.Roles[0].RoleType
	}
	u, err := p.users.CreateUser(ctx, types.CreateUserInput{
		Email:     input.Email,
		Password:  input.Password,
		TenantID:  input.TenantID,
		CompanyID: input.CompanyID,
		FullName:  input.FullName,
		Role:      input.Role,
		RoleType:  roleType,
		Roles:     input.Roles,

		LinearBitsMember: input.LinearBitsMember,
		EmailVerified:    input.EmailVerified,
	})
	if err != nil {
		return nil, err
	}
	return userWriteInfoFromUser(u), nil
}

func (p *userWritePort) VerifyPassword(ctx context.Context, email, password string) error {
	return p.passwords.VerifyAccountPassword(ctx, email, password)
}

func (p *userWritePort) IsCompanyMember(ctx context.Context, userID, companyID string) (bool, error) {
	return p.repo.UserHasActiveRoleForCompany(ctx, userID, companyID)
}

func (p *userWritePort) SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	return p.users.SyncEmployeeLoginStatus(ctx, employeeID, employmentStatus)
}

func (p *userWritePort) CheckEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	return p.users.CheckEmployeeLoginStatus(ctx, employeeID, employmentStatus)
}

var _ plugincaps.UserWritePort = (*userWritePort)(nil)
