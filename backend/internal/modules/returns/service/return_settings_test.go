package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestValidateReturnFollowsTheCompanyReturnSettings: without a return-policy
// rule, Settings → POS decides the window and the change-of-mind fee.
func TestValidateReturnFollowsTheCompanyReturnSettings(t *testing.T) {
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		saved   map[string]any
		ageDays int
		reason  string
		valid   bool
		feePct  float64
	}{
		{"default window allows 60 days", nil, 60, "damaged", true, 0},
		{"a 10-day window refuses 15 days", map[string]any{possettings.KeyReturnWindowDays: "10"}, 15, "damaged", false, 0},
		{"change of mind after the free days pays the fee", map[string]any{possettings.KeyReturnFeeFreeDays: "3", possettings.KeyReturnChangeOfMindFeePct: "12"}, 5, "change_of_mind", true, 12},
		{"the POS's changed_mind is a change of mind", map[string]any{possettings.KeyReturnFeeFreeDays: "3", possettings.KeyReturnChangeOfMindFeePct: "12"}, 5, "changed_mind", true, 12},
		{"the till's Changed mind is a change of mind", map[string]any{possettings.KeyReturnFeeFreeDays: "3", possettings.KeyReturnChangeOfMindFeePct: "12"}, 5, "Changed mind", true, 12},
		{"change of mind within the free days pays nothing", map[string]any{possettings.KeyReturnFeeFreeDays: "7"}, 5, "change_of_mind", true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Sale", map[string]any{
				"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
				"created_at": now.AddDate(0, 0, -tc.ageDays).Format(time.RFC3339),
				"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 100.0}},
			})
			for key, value := range tc.saved {
				repo.Seed("SystemSetting", map[string]any{
					"id": key, "tenant_id": "t1", "company_id": "c1",
					"category": possettings.Category, "setting_key": key, "setting_value": value,
				})
			}
			engine := testReturnEngine(repo)
			engine.UseCompanies(crud.NewCRUDPort(repo))
			engine.now = func() time.Time { return now }
			out, err := engine.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
				SaleID: "s1", Reason: tc.reason, Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
				SkipRefundAuthority: true,
			})
			if err != nil || out == nil || out.Valid != tc.valid {
				t.Fatalf("return = %+v, %v; want valid %v", out, err, tc.valid)
			}
			if tc.valid && out.RestockingFeePercent != tc.feePct {
				t.Fatalf("fee = %v%%, want %v%%", out.RestockingFeePercent, tc.feePct)
			}
		})
	}
}
