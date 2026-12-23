package auth

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func testDeps(
	repo plugincaps.CRUDPort,
	userRepo authrepo.UserRepository,
	jwtMgr pluginkit.JWTManager,
) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	if repo != nil {
		reg.Register(plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(repo))
		systemPort := plugincaps.SystemLookupPort(plugincaps.NewCRUDSystemLookup(repo))
		if provider, ok := any(repo).(interface {
			SystemLookupPort() plugincaps.SystemLookupPort
		}); ok {
			if p := provider.SystemLookupPort(); p != nil {
				systemPort = p
			}
		}
		reg.Register(plugincaps.CapSystemLookup, systemPort)
	}
	// The deny-all port stands in for auth.authorization; tests that need
	// real permission resolution replace it (see withAuthorization).
	reg.Register(plugincaps.CapAuthorization, plugincaps.AuthorizationPort(authztest.DenyAll{}))

	if jwtMgr == nil {
		jwtMgr = platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	}
	cfg := testutil.Config()
	cfg.AppBaseURL = "https://app.example.com"
	return depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     repo,
		JWT:      jwtMgr,
		Registry: reg,
		TxMgr:    testutil.NoOpTxManager{},
		Config:   cfg,
	})
}

// withTestMailer gives the service an email sender that accepts every message.
func withTestMailer() Option { return WithEmailService(platformemail.NewService(testMailer{})) }

// testMailer accepts every message without sending it.
type testMailer struct{}

func (testMailer) Available() bool                                    { return true }
func (testMailer) Send(context.Context, string, string, string) error { return nil }

func (s *stubUserRepo) GetResolvedRoleIdentity(
	_ context.Context,
	userID string,
) (*authrepo.ResolvedRoleIdentity, error) {
	if role, ok := s.rolesByUserID[userID]; ok && role != "" {
		return &authrepo.ResolvedRoleIdentity{RoleType: role}, nil
	}
	return nil, nil
}

func (s *stubUserRepo) GetRoleForCompany(_ context.Context, _, companyID string) (*authrepo.ResolvedRoleIdentity, error) {
	if rt := s.companyRoleTypes[companyID]; rt != "" {
		return &authrepo.ResolvedRoleIdentity{RoleType: rt, CompanyID: companyID}, nil
	}
	return nil, nil
}

func (s *stubUserRepo) GetRolesForCompany(_ context.Context, _, companyID string) ([]plugincaps.CompanyRole, error) {
	if rt := s.companyRoleTypes[companyID]; rt != "" {
		return []plugincaps.CompanyRole{{RoleType: rt}}, nil
	}
	return nil, nil
}

func (s *stubUserRepo) GetUserCompaniesForJWT(_ context.Context, _ string) ([]claims.CompanyClaim, error) {
	return nil, nil
}

// withAuthorization replaces the default auth.authorization stub in deps with
// port.
func withAuthorization(deps pluginkit.ServiceDeps, port plugincaps.AuthorizationPort) pluginkit.ServiceDeps {
	deps.Registry.Deregister(plugincaps.CapAuthorization)
	deps.Registry.Register(plugincaps.CapAuthorization, port)
	return deps
}
