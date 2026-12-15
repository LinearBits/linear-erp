package service

import (
	"testing"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A shop tile whose owning module (sales for today's sales, finance for open
// invoices) is not available to the tenant is left out instead of failing
// the dashboard or showing zero.
func TestGetShopDashboard_LeavesOutTilesWhoseOwnerIsUnavailable(t *testing.T) {
	svc := &DefaultService{
		repo: crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		auth: permissiveDashAuth{},
		shop: dashboardrepo.NewPortReaderFrom(nil, nil, nil, nil),
	}
	ctx := scopeCtx("manager")
	out, err := svc.GetShopDashboard(ctx, types.ShopDashboardRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if out.SalesToday != nil || out.OpenInvoices != nil || out.Recent == nil || len(out.Recent) != 0 {
		t.Fatalf("without sales and finance = %+v, want no tiles and no activity", out)
	}

	svc.shop = dashboardrepo.NewPortReaderFrom(newMemSalesReporting(), nil, nil, nil)
	out, err = svc.GetShopDashboard(ctx, types.ShopDashboardRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if out.SalesToday == nil || out.OpenInvoices != nil {
		t.Fatalf("with sales only = %+v, want today's sales and no open invoices tile", out)
	}
}
