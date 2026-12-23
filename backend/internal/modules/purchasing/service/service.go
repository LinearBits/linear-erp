package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// DefaultService is the PurchaseOrder / PurchaseOrderItem CRUD surface.
type DefaultService struct {
	*crud.CompositeService
	items *crud.CompositeService
	deps  pluginkit.ServiceDeps
	hooks purchaseOrderHooks
}

func NewService(deps pluginkit.ServiceDeps) types.Service {
	return newServiceWithNumber(deps, func(ctx context.Context, tenantID, companyID string) (string, error) {
		return docnumber.NextFormatted(ctx, deps.DB, tenantID, companyID, "purchase_order", "PO")
	})
}

func newServiceWithNumber(deps pluginkit.ServiceDeps, number func(context.Context, string, string) (string, error)) types.Service {
	hooks := purchaseOrderHooks{
		port:    deps.CRUD,
		tax:     pluginkit.TaxCalculationFromRegistry(deps.Registry),
		catalog: pluginkit.CatalogLookupFromRegistry(deps.Registry),
		vendors: pluginkit.NewPort(deps.Registry, pluginkit.VendorLookupCapability),
		number:  number,
	}

	poCfg := crud.EntityConfigFor(types.EntityPurchaseOrder, "purchasing")
	poCfg.NormalizeCreate = hooks.normalizeOrderCreate
	poCfg.NormalizeUpdate = hooks.normalizeOrderUpdate
	poCfg.BeforeDelete = hooks.beforeOrderDelete
	// approvePurchaseOrder and its chain outcomes persist through the raw CRUD
	// port inside crud.ApplyEntityActionLocked, which publishes these status
	// events in the action's transaction (crud.PublishStatusChange); receiving
	// publishes received the same way.
	poCfg.EventCreated = events.OrderCreated
	poCfg.StatusEvents = map[string]events.Type{
		"submitted": events.PurchaseOrderSubmitted,
		"approved":  events.PurchaseOrderApproved,
		"rejected":  events.PurchaseOrderRejected,
		"sent":      events.PurchaseOrderSent,
		"received":  events.PurchaseOrderReceived,
		"closed":    events.PurchaseOrderClosed,
		"cancelled": events.PurchaseOrderCancelled,
	}

	itemCfg := crud.EntityConfigFor(types.EntityPurchaseOrderItem, "purchasing")
	itemCfg.NormalizeCreate = hooks.normalizeLineCreate
	itemCfg.NormalizeUpdate = hooks.normalizeLineUpdate
	itemCfg.BeforeDelete = hooks.beforeLineDelete
	itemCfg.AfterCreate = hooks.afterLineCreate
	itemCfg.AfterUpdate = hooks.afterLineUpdate

	return &DefaultService{
		CompositeService: crud.NewCompositeServiceFromDeps(poCfg, deps),
		items:            crud.NewCompositeServiceFromDeps(itemCfg, deps),
		deps:             deps,
		hooks:            hooks,
	}
}

func (s *DefaultService) PurchaseOrderItems() crud.Service {
	return s.items
}
