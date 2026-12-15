package rbac

import (
	"context"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fakeUserRepo implements the authrepo.UserRepository methods RBAC uses.
// Calling any other method panics on the nil embedded interface.
type fakeUserRepo struct {
	authrepo.UserRepository
	findByID                func(ctx context.Context, id string) (*authtypes.User, error)
	getResolvedRoleIdentity func(ctx context.Context, userID string) (*authrepo.ResolvedRoleIdentity, error)
	getCompanyTenantID      func(ctx context.Context, companyID string) (string, error)
}

func (f *fakeUserRepo) FindByID(ctx context.Context, id string) (*authtypes.User, error) {
	return f.findByID(ctx, id)
}

func (f *fakeUserRepo) GetResolvedRoleIdentity(
	ctx context.Context, userID string,
) (*authrepo.ResolvedRoleIdentity, error) {
	return f.getResolvedRoleIdentity(ctx, userID)
}

func (f *fakeUserRepo) GetCompanyTenantID(ctx context.Context, companyID string) (string, error) {
	return f.getCompanyTenantID(ctx, companyID)
}

// activeUsersIn returns a FindByID func that reports every user as active in tenantID.
func activeUsersIn(tenantID string) func(context.Context, string) (*authtypes.User, error) {
	return func(_ context.Context, userID string) (*authtypes.User, error) {
		return &authtypes.User{ID: userID, TenantID: tenantID, Status: "active"}, nil
	}
}

// fakeRateLimiter delegates to allow.
type fakeRateLimiter struct {
	allow func(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

func (f fakeRateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	return f.allow(ctx, key, limit, window)
}

// funcAuditWriter records Write calls through write; other methods are no-ops.
type funcAuditWriter struct {
	platformaudit.NullWriter
	write func(ctx context.Context, entityType, entityID, action string, payload map[string]any)
}

func (w funcAuditWriter) Write(ctx context.Context, entityType, entityID, action string, payload map[string]any) {
	w.write(ctx, entityType, entityID, action, payload)
}

// funcTxManager runs WithTx through withTx.
type funcTxManager struct {
	withTx func(ctx context.Context, fn db.TxFunc) error
}

func (m funcTxManager) WithTx(ctx context.Context, fn db.TxFunc) error { return m.withTx(ctx, fn) }

func (m funcTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.withTx(ctx, fn)
}

// userUpdateCRUD intercepts Update calls on the User entity (the landing
// company sync) and passes everything else to the wrapped port.
type userUpdateCRUD struct {
	plugincaps.CRUDPort
	onUserUpdate func(ctx context.Context, id string, payload map[string]any)
}

func (c userUpdateCRUD) Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	if entity == "User" {
		c.onUserUpdate(ctx, id, payload)
		return payload, nil
	}
	return c.CRUDPort.Update(ctx, entity, id, payload)
}

// repositoryRoleRows applies the entity repository's rules the in-memory mock
// lacks: a caller that is not a tenant-wide administrator lists only its own
// company's and tenant-wide UserRole rows, a user holds one default assignment
// per tenant, and a Role is archived, never deleted.
type repositoryRoleRows struct {
	plugincaps.CRUDPort
}

func (c repositoryRoleRows) ListForUpdate(
	ctx context.Context, entity string, filters map[string]any, limit, offset int32,
) ([]map[string]any, int64, error) {
	rows, total, err := c.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
	scope := tenant.FromContext(ctx)
	if err != nil || entity != "UserRole" || tenant.IsTenantAdminRole(scope.Role) || scope.IsSetupAdmin() {
		return rows, total, err
	}
	visible := rows[:0]
	for _, row := range rows {
		if company := conv.AsString(row["company_id"]); company == "" || company == scope.CompanyID {
			visible = append(visible, row)
		}
	}
	return visible, int64(len(visible)), nil
}

func (c repositoryRoleRows) Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	if entity == "UserRole" && conv.ToBool(payload["is_default"]) {
		row, err := c.CRUDPort.Get(ctx, entity, id)
		if err != nil {
			return nil, err
		}
		defaults, _, err := c.CRUDPort.List(ctx, entity, map[string]any{
			"auth_user_id": row["auth_user_id"], "tenant_id": row["tenant_id"], "is_default": true,
		}, 10, 0)
		if err != nil {
			return nil, err
		}
		for _, other := range defaults {
			if conv.AsString(other["id"]) != id {
				return nil, apperr.Conflict("active role already exists for this user and company")
			}
		}
	}
	return c.CRUDPort.Update(ctx, entity, id, payload)
}

func (c repositoryRoleRows) Delete(ctx context.Context, entity, id string) (bool, error) {
	if entity == "Role" {
		return false, apperr.Conflict("role must be archived, not deleted")
	}
	return c.CRUDPort.Delete(ctx, entity, id)
}
