package service

import (
	"context"
	"errors"
	"time"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/LinearBits/linear-bits/shared/safe"
)

// shopReader is the read side of the shop landing tiles
// (dashboardrepo.PortReader). A tile whose owning module is unavailable fails
// with plugincaps.ErrCapabilityUnavailable and is left out.
type shopReader interface {
	SalesTotals(ctx context.Context, w dashboardrepo.SalesWindow) (types.ShopSalesTotals, error)
	OpenInvoices(ctx context.Context, tenantID, companyID string, scope dashboardrepo.RowScope) (types.ShopOpenInvoices, error)
	RecentActivity(ctx context.Context, tenantID, companyID string, saleScope, invoiceScope dashboardrepo.RowScope, limit int) ([]types.ShopActivity, error)
}

// GetShopDashboard reads the shop landing tiles for the current company:
// today's sales (company timezone, net of today's returns), open sales
// invoices and the latest sales and invoices. It is never cached, so a sale,
// payment or return shows on the next read. Figures the caller's role cannot
// see are left out; low stock comes from inventory's getLowStockItems.
func (s *DefaultService) GetShopDashboard(ctx context.Context, req types.ShopDashboardRequest) (types.ShopDashboardResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetShopDashboard")
	defer span.End()
	ctx = logging.WithOperation(ctx, "dashboard", "GetShopDashboard")
	out := types.ShopDashboardResponse{Recent: []types.ShopActivity{}, GeneratedAt: time.Now()}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return out, err
	}
	if resolved.CompanyID == "" {
		return out, apperr.BadRequest("company scope is required: select a company first")
	}
	if s.shop == nil {
		return out, apperr.Internal("shop dashboard: reader unavailable", nil)
	}

	seeSales, seeInvoices := canView(ctx, s.auth, "sale"), canView(ctx, s.auth, "invoice")
	saleScope, saleOK := sqlRowScope(saleRowScope(ctx, s.auth, resolved.CompanyID))
	invoiceScope, invoiceOK := sqlRowScope(rowScope(ctx, s.auth, "Invoice", resolved.CompanyID))
	seeSales = seeSales && saleOK
	seeInvoices = seeInvoices && invoiceOK

	g, _ := safe.NewErrGroup(ctx)
	if seeSales {
		tz := s.companyTimezone(ctx, resolved.CompanyID)
		start, end, _, _ := getPeriodRange("today", validitywindow.Location(tz))
		window := dashboardrepo.SalesWindow{
			TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, Start: start, End: end, TZ: tz, Scope: saleScope,
		}
		g.Go("dashboard.shop.sales_totals", func(gctx context.Context) error {
			totals, err := s.shop.SalesTotals(gctx, window)
			if err == nil {
				out.SalesToday = &totals
			}
			return skipUnavailable(err)
		})
	}
	if seeInvoices {
		g.Go("dashboard.shop.open_invoices", func(gctx context.Context) error {
			open, err := s.shop.OpenInvoices(gctx, resolved.TenantID, resolved.CompanyID, invoiceScope)
			if err == nil {
				out.OpenInvoices = &open
			}
			return skipUnavailable(err)
		})
	}
	if seeSales || seeInvoices {
		// A role that sees only one of the two lists gets only that one.
		recentSaleScope, recentInvoiceScope := saleScope, invoiceScope
		if !seeSales {
			recentSaleScope = dashboardrepo.RowScope{"id": noRowsID}
		}
		if !seeInvoices {
			recentInvoiceScope = dashboardrepo.RowScope{"id": noRowsID}
		}
		g.Go("dashboard.shop.recent_activity", func(gctx context.Context) error {
			recent, err := s.shop.RecentActivity(gctx, resolved.TenantID, resolved.CompanyID, recentSaleScope, recentInvoiceScope, req.RecentLimit)
			if err == nil {
				out.Recent = recent
			}
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return types.ShopDashboardResponse{}, logging.LogInfraErrorAndReturn(ctx, "dashboard.shop.query_failed", "dashboard.service", "get_shop_dashboard", err)
	}
	return out, nil
}

// skipUnavailable drops the error of a tile whose owning module is not
// available to the tenant: the tile is left out.
func skipUnavailable(err error) error {
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	return err
}
