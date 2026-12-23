package workspacedata

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/signedlink"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service copies, restores and erases workspaces.
type Service struct {
	db      dbpkg.Pool
	tx      dbpkg.TxManager
	storage func() (storage.Storage, error)
	now     func() time.Time

	graceDays      int
	keepDays       int
	erasureEnabled bool
	links          signedlink.Signer
}

// New returns the service on the server's database and file storage.
func New(cfg config.Config, db dbpkg.Pool, tx dbpkg.TxManager) *Service {
	return &Service{
		db:             db,
		tx:             tx,
		storage:        func() (storage.Storage, error) { return storage.ForConfig(cfg) },
		now:            time.Now,
		graceDays:      cfg.WorkspaceDeletionGraceDays,
		keepDays:       cfg.WorkspaceExportKeepDays,
		erasureEnabled: cfg.WorkspaceErasureEnabled,
		links:          signedlink.New(cfg, "workspace-exports"),
	}
}

// GraceDays is how long a deleted workspace can be restored by its owner.
func (s *Service) GraceDays() int { return s.graceDays }

// ErasureEnabled reports whether this server erases deleted workspaces.
func (s *Service) ErasureEnabled() bool { return s.erasureEnabled }

func (s *Service) querier(ctx context.Context) dbpkg.DBTX { return dbpkg.Querier(ctx, s.db) }

// ApplyToSessions makes a deletion or a restore count on the next request of
// everyone in the workspace instead of when a cache runs out.
func ApplyToSessions(ctx context.Context, tenantID string, closed bool) {
	platformhttp.InvalidateTenantCache(tenantID)
	authcore.ForgetTenantUserStatus(tenantID)
	if closed {
		authcore.DisconnectTenantWS(tenantID)
	}
	authcore.PublishRBACPolicyInvalidation(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID}), "")
}

func filesFolder(tenantID string) string { return strings.ToLower(tenantID) + "/" }
func exportsFolder(tenantID string) string {
	return "workspace-exports/" + strings.ToLower(tenantID) + "/"
}
