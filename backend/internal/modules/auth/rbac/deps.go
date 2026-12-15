package rbac

import (
	"context"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RateLimiter limits repeated role switches.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// Deps are the RBAC service's collaborators.
type Deps struct {
	Directory       *authrepo.RoleAssignmentDirectory
	AccessSummaries *authrepo.UserAccessSummary
	CRUD            plugincaps.CRUDPort
	Users           authrepo.UserRepository
	TxMgr           db.TxManager
	RateLimiter     RateLimiter
	Audit           platformaudit.Writer
	// Tokens ends the access tokens of a user whose roles changed; nil
	// leaves them to expire.
	Tokens TokenRevoker
}

// Service orchestrates role assignment, permission validation, and custom role CRUD.
type Service struct {
	directory       *authrepo.RoleAssignmentDirectory
	accessSummaries *authrepo.UserAccessSummary
	crud            plugincaps.CRUDPort
	users           authrepo.UserRepository
	txMgr           db.TxManager
	rateLimiter     RateLimiter
	audit           platformaudit.Writer
	tokens          TokenRevoker
}

// NewService wires RBAC orchestration over its dependencies.
func NewService(d Deps) *Service {
	return &Service{directory: d.Directory, accessSummaries: d.AccessSummaries, crud: d.CRUD, users: d.Users, txMgr: d.TxMgr, rateLimiter: d.RateLimiter, audit: d.Audit, tokens: d.Tokens}
}

// withTx runs fn in a transaction; RBAC writes always need one.
func (s *Service) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.txMgr.WithTx(ctx, fn)
}

func (s *Service) logInfraError(ctx context.Context, op string, err error) error {
	return logging.LogInfraErrorAndReturn(ctx, "auth."+op+".failed", "auth.service", op, err)
}

// setUserDefaultCompany points the user's default at companyID in the tenant
// of ctx, or clears it. A default company is stored with its tenant.
func (s *Service) setUserDefaultCompany(ctx context.Context, userID, companyID string) error {
	updates := map[string]any{"default_company_id": nil}
	if companyID != "" {
		updates["default_company_id"] = companyID
		updates["default_tenant_id"] = tenant.FromContext(ctx).TenantID
	}
	_, err := s.crud.Update(ctx, "User", userID, updates)
	return err
}
