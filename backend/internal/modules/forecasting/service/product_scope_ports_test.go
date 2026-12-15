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
