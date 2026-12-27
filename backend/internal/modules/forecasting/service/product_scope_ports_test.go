package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyProducts struct {
	plugincaps.CatalogProductReadsPort
	live map[string]bool
	args []string
}

func (c *companyProducts) ProductInCompany(_ context.Context, tenantID, companyID, productID string) (bool, error) {
	c.args = []string{tenantID, companyID, productID}
	return c.live[productID], nil
}

// A model's product is checked with the catalog, in the caller's company;
// without the catalog it cannot be confirmed and the model is refused.
func TestProductInCompanyAsksTheCatalog(t *testing.T) {
	ctx := context.Background()
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}
	reg := pluginkit.NewServiceRegistry()
	svc := &Service{deps: pluginkit.ServiceDeps{Registry: reg}}
	if ok, err := svc.productInCompany(ctx, scope, "p1"); err != nil || ok {
		t.Fatalf("without catalog = %v, %v; want not confirmed", ok, err)
	}
	catalog := &companyProducts{live: map[string]bool{"p1": true}}
	reg.Register(plugincaps.CapCatalogProductReads, plugincaps.CatalogProductReadsPort(catalog))
	if ok, err := svc.productInCompany(ctx, scope, "p1"); err != nil || !ok {
		t.Fatalf("live product = %v, %v", ok, err)
	}
	if strings.Join(catalog.args, ",") != "t1,c1,p1" {
		t.Fatalf("catalog asked %v", catalog.args)
	}
	if ok, err := svc.productInCompany(ctx, scope, "p2"); err != nil || ok {
		t.Fatalf("another company's product = %v, %v", ok, err)
	}
	if ok, err := (&Service{}).productInCompany(ctx, scope, "p1"); err != nil || ok {
		t.Fatalf("no registry = %v, %v", ok, err)
	}
}

// The forecast rows follow their product: both tables, by product $1 to
// company $2, as returning CTE bodies.
func TestProductMovePortStatements(t *testing.T) {
	stmts := ProductMovePort{}.ProductCompanyMoveSQL()
	if len(stmts) != 2 {
		t.Fatalf("statements = %v", stmts)
	}
	for i, table := range []string{"forecast_models", "forecast_predictions"} {
		s := stmts[i]
		if !strings.HasPrefix(s, "UPDATE "+table+" SET company_id = $2 WHERE product_id = $1") || !strings.HasSuffix(s, "RETURNING 1") {
			t.Fatalf("statement %d = %q", i, s)
		}
	}
}

type reorderAdvice struct {
	plugincaps.InventoryReorderPort
	asked map[string]string
	ruled bool
}

func (r *reorderAdvice) ReorderAdvice(_ context.Context, q plugincaps.ReorderQuery, items []plugincaps.StockedItem) ([]plugincaps.ReorderAdvice, error) {
	if !r.ruled {
		return nil, nil
	}
	out := make([]plugincaps.ReorderAdvice, len(items))
	for i, item := range items {
		r.asked[strings.Join(q.WarehouseIDs, ",")] += item.SKU + " " + item.Threshold + " "
		out[i].Level = float64(len(q.WarehouseIDs)*100 + i)
	}
	return out, nil
}

// Each forecast's product is put to inventory's reorder rule in the warehouse
// the forecast covers; without inventory, or a rule, the plan has no advice.
func TestReorderRulesAskPerWarehouse(t *testing.T) {
	ctx := context.Background()
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}
	models := []planModel{
		{id: "all", productID: "rice"}, {id: "north", productID: "rice", warehouseID: "n"},
		{id: "gone", productID: "gone"}, {id: "tea", productID: "tea", warehouseID: "n"},
	}
	facts := map[string]plugincaps.ProductSupplyFacts{"rice": {SKU: "RICE", ReorderLevel: 2.5}, "tea": {SKU: "TEA"}}
	reg := pluginkit.NewServiceRegistry()
	svc := &Service{deps: pluginkit.ServiceDeps{Registry: reg}}
	if rules, err := svc.reorderRules(ctx, scope, models, facts); err != nil || len(rules) != 0 {
		t.Fatalf("without inventory = %v, %v", rules, err)
	}
	port := &reorderAdvice{asked: map[string]string{}}
	reg.Register(plugincaps.CapInventoryReorder, plugincaps.InventoryReorderPort(port))
	if rules, err := svc.reorderRules(ctx, scope, models, facts); err != nil || len(rules) != 0 {
		t.Fatalf("without a rule = %v, %v", rules, err)
	}
	port.ruled = true
	rules, err := svc.reorderRules(ctx, scope, models, facts)
	if err != nil || len(rules) != 3 || rules["all"].Level != 0 || rules["north"].Level != 100 || rules["tea"].Level != 101 {
		t.Fatalf("rules = %+v, %v", rules, err)
	}
	if port.asked[""] != "RICE 2.5 " || port.asked["n"] != "RICE 2.5 TEA 0 " {
		t.Fatalf("asked = %v", port.asked)
	}
}
