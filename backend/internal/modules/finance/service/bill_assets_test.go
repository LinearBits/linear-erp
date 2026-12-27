package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An asset bought on a bill gets the depreciation the company keeps for its
// type, or five years straight line.
func TestAssetTermsFollowTheCompanysCategory(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	category := func(id, name, code, method string, months any, more map[string]any) {
		row := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "status": "active", "name": name, "category_code": code, "depreciation_method": method, "useful_life_months": months}
		for k, v := range more {
			row[k] = v
		}
		mock.Seed("AssetCategory", row)
	}
	category("1", "Vehicles & Delivery Fleet", "VEH", "declining_balance", 48, nil)
	category("2", "Store & Warehouse Equipment", "EQUIP", "straight_line", 84, nil)
	category("3", "Computers & IT Equipment", "IT", "straight_line", 36, nil)
	category("4", "Land we own", "LND", "none", nil, nil)
	category("5", "Furniture and rugs", "", "declining_balance", 30, nil)
	category("6", "furniture", "", "straight_line", 72, nil)
	category("7", "Software", "", "straight_line", 24, map[string]any{"archived": true})
	category("8", "Machinery", "", "straight_line", 24, map[string]any{"company_id": "c2"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	for assetType, want := range map[string]struct {
		method string
		months int
	}{
		"vehicles": {"declining_balance", 48}, "equipment": {"straight_line", 84}, "computers": {"straight_line", 36}, "land": {"none", 60},
		"furniture": {"straight_line", 72}, "software": {"straight_line", 60}, "machinery": {"straight_line", 60}, "it": {"straight_line", 36},
	} {
		method, months, err := svc.assetTerms(ctx, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, assetType)
		if err != nil || method != want.method || months != want.months {
			t.Errorf("%s: %s over %d months (%v), want %+v", assetType, method, months, err, want)
		}
	}
}
