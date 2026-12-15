package service

import (
	"context"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// metricsReader is the read side of the dashboard figures: the modules that
// own the rows compute them (dashboardrepo.PortReader).
type metricsReader interface {
	DailyRevenue(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.DailyRevenue, error)
	RevenueByTender(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.TenderRevenue, error)
	RevenueByCashier(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.CashierRevenue, error)
	RevenueByProduct(ctx context.Context, w dashboardrepo.SalesWindow, limit int) ([]types.ProductRevenue, error)
	RevenueByCategory(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.CategoryRevenue, error)
	LowStockCountAndSample(ctx context.Context, tenantID, companyID string, sampleLimit int, productScope dashboardrepo.RowScope) (int64, []map[string]any, error)
}

// DefaultService is the production implementation of the dashboard [types.Service].
type DefaultService struct {
	repo          plugincaps.CRUDPort
	rdb           *redis.Client
	bus           *events.Bus
	metrics       metricsReader
	shop          shopReader
	auth          plugincaps.AuthorizationPort
	pluginEnabled events.PluginEnabledFn

	kpiSF singleflight.Group
}

// NewService constructs a dashboard [DefaultService] and subscribes to events.
func NewService(deps pluginkit.ServiceDeps) types.Service {
	svc := &DefaultService{
		repo:          deps.CRUD,
		rdb:           deps.Redis,
		bus:           deps.EventBus,
		metrics:       dashboardrepo.NewPortReader(deps.Registry),
		shop:          dashboardrepo.NewPortReader(deps.Registry),
		auth:          pluginkit.AuthorizationFromRegistry(deps.Registry),
		pluginEnabled: deps.PluginEnabled,
	}
	svc.subscribeToEvents()
	return svc
}

func (s *DefaultService) subscribeToEvents() {
	handler := events.WithSubscriberPluginGate("dashboard", s.pluginEnabled, func(ctx context.Context, event events.Event) error {
		s.invalidateDashboardCache(ctx, event.TenantID, event.CompanyID)
		return nil
	})
	for _, t := range []events.Type{
		events.SaleCreated, events.SaleVoided, events.ReturnCompleted, events.InvoiceCreated, events.InvoicePaid,
		events.ProductCreated, events.ProductUpdated, events.CustomerCreated, events.CustomerUpdated,
	} {
		s.bus.Subscribe(t, "dashboard.cache", handler)
	}
}
