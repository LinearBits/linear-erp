package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// sendWorkspaceWelcome emails the owner of a workspace just created its own
// address: the one place they and their team sign in from now on. It runs in
// the background; a failed send is logged and never fails provisioning.
func (s *DefaultService) sendWorkspaceWelcome(ctx context.Context, ownerID string, ws repository.NewWorkspace) {
	origin := platformhttp.WorkspaceOrigin(s.cfg.AppBaseURL, s.cfg.AppBaseDomain, ws.Host)
	if origin == "" || s.emailSvc == nil || !s.emailSvc.Available() {
		return
	}
	scope := tenant.Scope{TenantID: ws.TenantID, CompanyID: ws.CompanyID, UserID: ownerID}
	backgroundEmails.Go(func() {
		defer logging.Recover(ctx, "system.workspace_welcome")
		bg, cancel := context.WithTimeout(tenant.DetachedScopeContext(ctx, "system", "workspace_welcome", scope), 30*time.Second)
		defer cancel()
		var email, name string
		if err := s.dbPool.QueryRow(bg, `SELECT email, COALESCE(full_name, '') FROM workspace_members WHERE id = $1`, ownerID).Scan(&email, &name); err != nil {
			logging.InfraEvent(bg, slog.LevelWarn, "system.workspace_welcome.owner_lookup_failed", logging.ErrorAttr(err))
			return
		}
		if err := s.emailSvc.SendWelcome(bg, email, platformemail.WelcomeData{
			CompanyName:      ws.Name,
			UserName:         name,
			LoginURL:         origin + "/login",
			WorkspaceAddress: origin,
		}); err != nil {
			logging.InfraEvent(bg, slog.LevelWarn, "system.workspace_welcome.send_failed", logging.ErrorAttr(err))
		}
	})
}
