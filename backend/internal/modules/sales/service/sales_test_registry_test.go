package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// permissiveAuthPort is a fail-open AuthorizationPort for service unit tests.
type permissiveAuthPort struct{}

func (permissiveAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (permissiveAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	return nil
}

func (permissiveAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{
		MaxDiscountPercent: 100,
		CanVoidSale:        true,
		CanRefund:          true,
		CanAdjustStock:     true,
		CanApproveOrders:   true,
		CanManageUsers:     true,
		CanExportData:      true,
		CanConfigureSystem: true,
	}, nil
}

// RoleLimitsForUser grants every approver unlimited refunds.
func (p permissiveAuthPort) RoleLimitsForUser(ctx context.Context, _ plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return permissiveAuthPort{}.CheckPermissionWithLimits(ctx, "", "")
}

func (permissiveAuthPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (permissiveAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (permissiveAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (permissiveAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (permissiveAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

func (permissiveAuthPort) BranchLimit(context.Context, string, string) ([]string, bool) {
	return nil, false
}

func (permissiveAuthPort) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

// newServiceWith is NewService on a test sale store.
func newServiceWith(deps pluginkit.ServiceDeps, store saleStore) Service {
	return newService(deps, store)
}

func salesTestRegistry(crudPort plugincaps.CRUDPort) pluginkit.ServiceRegistry {
	reg := pluginkit.NewServiceRegistry()
	registerSalesTestCapabilities(reg, crudPort)
	post := &fakeFinancePost{repo: crudPort}
	reg.Register(plugincaps.CapFinancePost, post)
	reg.Register(plugincaps.CapJournalRequests, postingRequests{post: post})
	reg.Register(plugincaps.CapFinanceReceivables, newFakeReceivables(crudPort))
	return reg
}

func registerSalesTestCapabilities(reg pluginkit.ServiceRegistry, crudPort plugincaps.CRUDPort) {
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	reg.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(crudPort))
	reg.Register(plugincaps.CapPromotionsLookup, testPromotionsLookup{repo: crudPort})
	reg.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(crudPort))
	reg.Register(plugincaps.CapInventoryStock, crudInventoryWrite{crud: crudPort})
	reg.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(crudPort))
	reg.Register(plugincaps.CapAuthorization, permissiveAuthPort{})
	reg.Register(plugincaps.CapGiftCard, crudGiftCardPort{crud: crudPort})
	reg.Register(plugincaps.CapLoyaltyPoints, crudLoyaltyPointsPort{crud: crudPort})
	reg.Register(plugincaps.CapPOSLookup, stubPOSLookupPort{crud: crudPort})
}

// crudInventoryWrite applies AtomicStockUpdate against the test CRUD mock.
type crudInventoryWrite struct {
	crud plugincaps.CRUDPort
}

func (p crudInventoryWrite) AtomicStockUpdate(ctx context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	for _, item := range req.Items {
		delta := item.Delta
		filters := map[string]any{
			"product_id":   item.ProductID,
			"warehouse_id": item.WarehouseID,
		}
		if req.TenantID != "" {
			filters["tenant_id"] = req.TenantID
		}
		if req.CompanyID != "" {
			filters["company_id"] = req.CompanyID
		}
		rows, _, err := p.crud.List(ctx, "StockLevel", filters, 1, 0)
		if err != nil {
			return plugincaps.StockUpdateResult{}, err
		}
		if len(rows) > 0 {
			onHand := conv.ToFloat64(rows[0]["quantity_on_hand"]) + delta
			avail := conv.ToFloat64(rows[0]["quantity_available"]) + delta
			_, err = p.crud.Update(ctx, "StockLevel", crud.Stringify(rows[0]["id"]), map[string]any{
				"quantity_on_hand":   onHand,
				"quantity_available": avail,
			})
			return plugincaps.StockUpdateResult{}, err
		}
		if delta < 0 {
			return plugincaps.StockUpdateResult{}, nil
		}
		_, err = p.crud.Create(ctx, "StockLevel", map[string]any{
			"tenant_id":          req.TenantID,
			"company_id":         req.CompanyID,
			"product_id":         item.ProductID,
			"warehouse_id":       item.WarehouseID,
			"quantity_on_hand":   delta,
			"quantity_available": delta,
			"quantity_reserved":  0.0,
		})
		if err != nil {
			return plugincaps.StockUpdateResult{}, err
		}
	}
	return plugincaps.StockUpdateResult{}, nil
}

// postingRequests is finance's journal request ledger when the ledger takes
// every entry at once: it hands each one to the finance post port. A refusal
// stays pending, as finance keeps it.
type postingRequests struct{ post plugincaps.FinancePostPort }

func (p postingRequests) PostOrQueue(ctx context.Context, req plugincaps.JournalRequest) (plugincaps.JournalRequestOutcome, error) {
	res, err := p.post.PostJournalEntry(ctx, req.Entry)
	if err != nil {
		return plugincaps.JournalRequestOutcome{}, err
	}
	if !res.Posted {
		return plugincaps.JournalRequestOutcome{Pending: true, LastError: strings.Join(res.ValidationErrors, "; ")}, nil
	}
	return plugincaps.JournalRequestOutcome{Posted: true, JournalID: res.EntryID}, nil
}

func (p postingRequests) ReverseOrCancel(context.Context, plugincaps.JournalReversal) (plugincaps.JournalRequestOutcome, error) {
	return plugincaps.JournalRequestOutcome{Cancelled: true}, nil
}

func (p postingRequests) ListRequests(context.Context, []string, string, int, int) ([]plugincaps.JournalRequestRecord, int64, error) {
	return nil, 0, nil
}

func (p postingRequests) RetryPending(context.Context, []string, int) (int, int, error) {
	return 0, 0, nil
}
