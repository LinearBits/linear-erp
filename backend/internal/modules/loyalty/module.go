package loyalty

import (
	"context"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	loyaltyhttp "github.com/LinearBits/linear-erp/internal/modules/loyalty/handlers/http"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	loyaltytypes "github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		svc := loyaltysvc.NewService(deps, NewRepository(deps))
		RegisterCRUDServices(deps.EntityCRUD, svc)
		return NewModule(deps, svc, loyaltysvc.NewDomain(deps))
	})
}

// NewRepository is the points store that keeps the customer's own balance in
// step and tells memberships when it moved.
func NewRepository(deps pluginkit.ServiceDeps) loyaltytypes.Repository {
	return loyaltyrepo.NewPostgresRepository(deps.DB, customerPointsMirror{registry: deps.Registry})
}

type Module struct {
	pluginkit.NoOpMethods
	svc    loyaltytypes.Service
	deps   pluginkit.ServiceDeps
	domain *loyaltysvc.DomainService
}

func NewModule(deps pluginkit.ServiceDeps, svc loyaltytypes.Service, domain *loyaltysvc.DomainService) *Module {
	mod := &Module{svc: svc, deps: deps, domain: domain}
	return mod
}

func (m *Module) Name() string { return "loyalty" }

func (m *Module) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "loyalty")
	loyaltysvc.RegisterFunctions(reg, m.domain, m.svc)
}

func (m *Module) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "loyalty")
	router.Route("/loyalty", func(r chi.Router) {
		loyaltyhttp.NewRoutes(m.svc, pluginkit.AuthorizationFromRegistry(m.deps.Registry)).
			Mount(r)

		crud.RegisterEntityWithNormalizers(
			loyaltytypes.EntityLoyaltyProgram,
			"loyalty",
			m.deps,
			loyaltysvc.NormalizeLoyaltyProgramCreate,
			loyaltysvc.NormalizeLoyaltyProgramUpdate,
		)
		rewardCfg := crud.EntityConfigFor(loyaltytypes.EntityLoyaltyReward, "loyalty")
		rewardCfg.BeforeCreate = loyaltysvc.NormalizeLoyaltyRewardCreate
		rewardCfg.NormalizeUpdate = func(ctx context.Context, id string, _ map[string]any) error {
			_, _, err := m.deps.CRUD.ListForUpdate(ctx, loyaltytypes.EntityLoyaltyReward, map[string]any{"id": id}, 1, 0)
			return err
		}
		rewardCfg.BeforeUpdate = func(ctx context.Context, id string, merged map[string]any) error {
			var stored map[string]any
			if m.deps.CRUD != nil && strings.TrimSpace(id) != "" {
				row, err := m.deps.CRUD.Get(ctx, loyaltytypes.EntityLoyaltyReward, id)
				if err != nil && !apperr.IsNotFound(err) {
					return err
				}
				stored = row
			}
			return loyaltysvc.GuardLoyaltyRewardUpdate(ctx, merged, stored)
		}
		crud.RegisterConfiguredEntity(rewardCfg, m.deps)
	})
}

// RegisterSubscribers wires the error-returning handlers so a transient
// failure is redelivered by the outbox; every handler is idempotent through
// the loyalty ledger's per-reference rows. A return and a void are not gated:
// they only take back points the sale earned, and a customer would keep them for
// good if that were skipped while loyalty is off.
func (m *Module) RegisterSubscribers(bus *events.Bus) {
	bus.Subscribe(events.SaleCreated, "loyalty.earn", events.WithSubscriberPluginGate("loyalty", m.deps.PluginEnabled, m.onSaleCreated))
	bus.Subscribe(events.SaleVoided, "loyalty.void", m.onSaleVoided)
	bus.Subscribe(events.ReturnCompleted, "loyalty.return", m.onReturnCompleted)
	bus.Subscribe(events.InvoicePaid, "loyalty.earn_invoice", events.WithSubscriberPluginGate("loyalty", m.deps.PluginEnabled, m.onInvoicePaid))
	bus.Subscribe(events.InvoiceVoided, "loyalty.void_invoice", m.onInvoiceVoided)
	bus.Subscribe(events.CreditNoteIssued, "loyalty.credit_note", m.onCreditNoteIssued)
	bus.Subscribe(events.CustomerCreated, "loyalty.welcome", events.WithSubscriberPluginGate("loyalty", m.deps.PluginEnabled, m.onCustomerCreated))
}
