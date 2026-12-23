//go:build integration

package http_test

import (
	"context"

	catalogmodule "github.com/LinearBits/linear-erp/internal/modules/catalog"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func init() {
	host, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		panic(err)
	}
	entitywire.ManifestEntities(host.Manifests())
}

// permissiveIntegrationAuthPort is a fail-open AuthorizationPort for HTTP
// integration tests that wire services without loading the auth pluginkit.
type permissiveIntegrationAuthPort struct{}

func (permissiveIntegrationAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (permissiveIntegrationAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	return nil
}

func (permissiveIntegrationAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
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

func (p permissiveIntegrationAuthPort) RoleLimitsForUser(ctx context.Context, _ plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return p.CheckPermissionWithLimits(ctx, "", "")
}

func (permissiveIntegrationAuthPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (permissiveIntegrationAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (permissiveIntegrationAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (permissiveIntegrationAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (permissiveIntegrationAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

func (permissiveIntegrationAuthPort) BranchLimit(ctx context.Context, resource, action string) ([]string, bool) {
	return authcore.BranchLimit(ctx, resource, authcore.NormalizeAction(action))
}

func (permissiveIntegrationAuthPort) RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return authcore.RoleRecordFilters(ctx, entity, filters)
}

// emptySalesPromotions returns empty promotion lists so POS init data tests
// can run without the full sales.promotions plugin wired.
type emptySalesPromotions struct{}

func (emptySalesPromotions) MatchCartPromotions(context.Context, map[string]any) (map[string]any, error) {
	return map[string]any{}, nil
}
func (emptySalesPromotions) ApplyPromotions(context.Context, plugincaps.ApplyPromotionsRequest) (*plugincaps.ApplyPromotionsResponse, error) {
	return &plugincaps.ApplyPromotionsResponse{}, nil
}
func (emptySalesPromotions) ListPriceLists(context.Context, int) ([]map[string]any, error) {
	return nil, nil
}
func (emptySalesPromotions) ListPromotions(context.Context, int) ([]map[string]any, error) {
	return nil, nil
}
func (emptySalesPromotions) ListCoupons(context.Context, int) ([]map[string]any, error) {
	return nil, nil
}

// newIntegrationRegistry returns a service registry with a permissive
// authorizer, CRUD-backed catalog, customer, inventory, finance, system and HR
// lookups, a CRUD-backed catalog product snapshot and empty promotions: enough
// for the sale, inventory and return flows without the full plugin host.
func newIntegrationRegistry(repo plugincaps.CRUDPort) pluginkit.ServiceRegistry {
	reg := newIntegrationRegistryWithoutFinance(repo)
	reg.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(repo))
	return reg
}

// newIntegrationRegistryWithoutFinance is for a test that registers the
// finance module's own lookup instead of the CRUD stand-in.
func newIntegrationRegistryWithoutFinance(repo plugincaps.CRUDPort) pluginkit.ServiceRegistry {
	return newIntegrationRegistryAs(repo, permissiveIntegrationAuthPort{})
}

// newIntegrationRegistryAs is for a test whose permissions are decided by authz.
func newIntegrationRegistryAs(repo plugincaps.CRUDPort, authz plugincaps.AuthorizationPort) pluginkit.ServiceRegistry {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authz)
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(repo))
	reg.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(repo))
	reg.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
	reg.Register(plugincaps.CapSystemLookup, plugincaps.NewCRUDSystemLookup(repo))
	reg.Register(plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(repo))
	reg.Register(plugincaps.CapCatalogProductSnapshot, catalogmodule.NewCatalogProductSnapshotPort(repo))
	reg.Register(plugincaps.CapSalesPromotions, emptySalesPromotions{})
	return reg
}

// httpTestDepsWith returns deps over repo with the integration registry and
// every field deps leaves unset filled by depstest.Complete.
func httpTestDepsWith(repo plugincaps.CRUDPort, deps pluginkit.ServiceDeps) pluginkit.ServiceDeps {
	deps.CRUD = repo
	deps.Registry = newIntegrationRegistry(repo)
	return depstest.Complete(deps)
}

// httpTestDeps returns httpTestDepsWith(repo) over the test configuration.
func httpTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	return httpTestDepsWith(repo, pluginkit.ServiceDeps{})
}
