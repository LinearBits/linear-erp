package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ReorderJob drafts each morning's purchase orders for the companies that
// asked for it (Settings → Purchasing, off by default). Schedule it with
// jobs.RunDailyAt: a day that is run again finds its orders and drafts none.
type ReorderJob struct {
	svc           *DomainService
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

// NewReorderJob builds the job. pluginEnabled skips companies without the
// purchasing plugin.
func NewReorderJob(svc *DomainService, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *ReorderJob {
	return &ReorderJob{svc: svc, pluginEnabled: pluginEnabled, now: time.Now}
}

// RunDaily drafts the orders of every company that asked for it. One company's
// failure is logged and does not stop the others.
func (j *ReorderJob) RunDaily(ctx context.Context) error {
	companies, err := j.svc.repo.CompaniesDraftingReorders(ctx)
	if err != nil {
		return err
	}
	runID := "daily:" + j.now().UTC().Format(time.DateOnly)
	drafted, skipped, failed := 0, 0, 0
	for _, company := range companies {
		if !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, company.TenantID, company.CompanyID, "purchasing") {
			continue
		}
		out, err := j.draft(tenant.WithScope(ctx, tenant.Scope{TenantID: company.TenantID, CompanyID: company.CompanyID}), company, runID)
		if err != nil {
			failed++
			logging.InfraEvent(ctx, slog.LevelError, "purchasing.reorder_drafts.company_failed", logging.ErrorAttr(err),
				slog.String("tenant_id", company.TenantID), slog.String("company_id", company.CompanyID))
			continue
		}
		drafted += len(out.Orders)
		skipped += len(out.Skipped)
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "purchasing.reorder_drafts.completed",
		slog.Int("orders", drafted), slog.Int("skipped", skipped), slog.Int("companies_failed", failed))
	if failed > 0 {
		return fmt.Errorf("purchase orders could not be drafted for %d companies", failed)
	}
	return nil
}

func (j *ReorderJob) draft(ctx context.Context, company types.CompanyRef, runID string) (*types.DraftReorderResult, error) {
	settings, err := inventorysettings.ReadPurchasing(ctx, j.svc.deps.CRUD, company.TenantID, company.CompanyID)
	if err != nil {
		return nil, err
	}
	if !settings.AutoDraftOrders {
		return &types.DraftReorderResult{}, nil
	}
	return j.svc.draftReorder(ctx, plugincaps.ReorderQuery{TenantID: company.TenantID, CompanyID: company.CompanyID},
		types.DraftReorderRequest{RequestID: runID})
}
