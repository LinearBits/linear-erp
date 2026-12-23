package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Per-call capability proxies. Each proxy resolves its capability on every
// method call (see Resolve), so the per-tenant enablement gate and the
// requires gate apply to each use, and a resolve failure is returned to the
// caller as the method error.
//
// Finance/reporting/tax proxies live in capability_proxies_finance.go,
// catalog/inventory/purchasing proxies in capability_proxies_inventory.go,
// and sales/POS/loyalty/promotions proxies in capability_proxies_commerce.go.

// AuthServiceFromRegistry returns a AuthServicePort that resolves CapAuthService through registry
// on every call.
func AuthServiceFromRegistry(registry ServiceRegistry) plugincaps.AuthServicePort {
	return &authServiceProxy{resolve: NewPort(registry, AuthServiceCapability).Resolve}
}

type authServiceProxy struct {
	resolve func(context.Context) (plugincaps.AuthServicePort, error)
}

func (p *authServiceProxy) CreateUser(ctx context.Context, input plugincaps.AuthServiceCreateUserInput) (*plugincaps.AuthServiceUser, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.CreateUser(ctx, input)
}

func (p *authServiceProxy) SendEmailVerification(ctx context.Context, userID string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.SendEmailVerification(ctx, userID)
}

func (p *authServiceProxy) SendAccountSetupEmail(ctx context.Context, userID string) (bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return false, err
	}
	return port.SendAccountSetupEmail(ctx, userID)
}

var _ plugincaps.AuthServicePort = (*authServiceProxy)(nil)

// HRLookupFromRegistry returns a HRLookupPort that resolves CapHRLookup through registry
// on every call.
func HRLookupFromRegistry(registry ServiceRegistry) plugincaps.HRLookupPort {
	return &hRLookupProxy{resolve: NewPort(registry, HRLookupCapability).Resolve}
}

type hRLookupProxy struct {
	resolve func(context.Context) (plugincaps.HRLookupPort, error)
}

func (p *hRLookupProxy) GetEmployee(ctx context.Context, tenantID string, companyID string, employeeID string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetEmployee(ctx, tenantID, companyID, employeeID)
}

func (p *hRLookupProxy) FindEmployeeByUser(ctx context.Context, tenantID string, companyID string, userID string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.FindEmployeeByUser(ctx, tenantID, companyID, userID)
}

func (p *hRLookupProxy) ListEmployees(ctx context.Context, filters map[string]any, limit int32, offset int32) ([]map[string]any, int64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListEmployees(ctx, filters, limit, offset)
}

var _ plugincaps.HRLookupPort = (*hRLookupProxy)(nil)

// SystemLookupFromRegistry returns a SystemLookupPort that resolves CapSystemLookup through registry
// on every call.
func SystemLookupFromRegistry(registry ServiceRegistry) plugincaps.SystemLookupPort {
	return &systemLookupProxy{resolve: NewPort(registry, SystemLookupCapability).Resolve}
}

type systemLookupProxy struct {
	resolve func(context.Context) (plugincaps.SystemLookupPort, error)
}

func (p *systemLookupProxy) GetCompany(ctx context.Context, tenantID string, companyID string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetCompany(ctx, tenantID, companyID)
}

func (p *systemLookupProxy) GetTenant(ctx context.Context, tenantID string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetTenant(ctx, tenantID)
}

func (p *systemLookupProxy) GetTenantByHosts(ctx context.Context, hosts []string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetTenantByHosts(ctx, hosts)
}

func (p *systemLookupProxy) ListTenants(ctx context.Context, limit int32, offset int32) ([]map[string]any, int64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListTenants(ctx, limit, offset)
}

func (p *systemLookupProxy) ListCompanies(ctx context.Context, tenantID string, limit int32, offset int32) ([]map[string]any, int64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListCompanies(ctx, tenantID, limit, offset)
}

var _ plugincaps.SystemLookupPort = (*systemLookupProxy)(nil)

// UserWriteFromRegistry returns a UserWritePort that resolves CapUserWrite through registry
// on every call.
func UserWriteFromRegistry(registry ServiceRegistry) plugincaps.UserWritePort {
	return &userWriteProxy{resolve: NewPort(registry, UserWriteCapability).Resolve}
}

type userWriteProxy struct {
	resolve func(context.Context) (plugincaps.UserWritePort, error)
}

func (p *userWriteProxy) FindByEmail(ctx context.Context, email string) (*plugincaps.UserWriteInfo, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.FindByEmail(ctx, email)
}

func (p *userWriteProxy) FindByIDForAuth(ctx context.Context, id string) (*plugincaps.UserWriteInfo, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.FindByIDForAuth(ctx, id)
}

func (p *userWriteProxy) AddCompanyAccess(ctx context.Context, access plugincaps.UserCompanyAccessWrite) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.AddCompanyAccess(ctx, access)
}

func (p *userWriteProxy) GetCompanyTenantID(ctx context.Context, companyID string) (string, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.GetCompanyTenantID(ctx, companyID)
}

func (p *userWriteProxy) GetCompanyDisplayName(ctx context.Context, companyID string) (string, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.GetCompanyDisplayName(ctx, companyID)
}

func (p *userWriteProxy) CreateUser(ctx context.Context, input plugincaps.UserCreateInput) (*plugincaps.UserWriteInfo, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.CreateUser(ctx, input)
}

func (p *userWriteProxy) VerifyPassword(ctx context.Context, email string, password string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.VerifyPassword(ctx, email, password)
}

func (p *userWriteProxy) IsCompanyMember(ctx context.Context, userID, companyID string) (bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return false, err
	}
	return port.IsCompanyMember(ctx, userID, companyID)
}

func (p *userWriteProxy) CheckRolesToGive(ctx context.Context, companyID string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.CheckRolesToGive(ctx, companyID, roles)
}

func (p *userWriteProxy) SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.SyncEmployeeLoginStatus(ctx, employeeID, employmentStatus)
}

func (p *userWriteProxy) CheckEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.CheckEmployeeLoginStatus(ctx, employeeID, employmentStatus)
}

var _ plugincaps.UserWritePort = (*userWriteProxy)(nil)
