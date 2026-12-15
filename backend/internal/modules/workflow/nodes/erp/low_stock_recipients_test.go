package erp

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A low-stock alert whose notify step names nobody goes to the company's
// "who gets low-stock alerts" roles; with none chosen (today) it goes to the
// user the run acts for, and other alerts never read the setting.
func TestLowStockAlertGoesToTheChosenRoles(t *testing.T) {
	assignments := []map[string]any{
		{"auth_user_id": "m1", "role_type": "manager", "company_id": "c1"},
		{"auth_user_id": "k1", "role_type": "inventory_staff", "company_id": "c1"},
		{"auth_user_id": "m1", "base_role_type": "inventory_staff", "company_id": "c1"},
	}
	var saved []map[string]any
	stub := &stubCRUD{listFn: func(_ context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
		switch entityType {
		case "SystemSetting":
			var out []map[string]any
			for _, row := range saved {
				if row["category"] == filters["category"] {
					out = append(out, row)
				}
			}
			return out, len(out), nil
		case "UserRole":
			return userRolePage(assignments, filters, limit, offset)
		}
		return nil, 0, nil
	}}
	run := func(event string) []string {
		var recipients []string
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
		res, err := SendNotificationNode{}.Execute(nodes.NodeContext{
			Ctx: ctx,
			Env: nodes.Env{CRUD: &recordingCRUD{stubCRUD: stub, created: &recipients},
				ERPTrigger: &nodes.ERPTriggerData{EventType: event, TenantID: "t1", CompanyID: "c1"}},
			Inputs: map[string]any{"title": "Low stock", "message": "Tea is low"},
		})
		if err != nil || res.Error != "" {
			t.Fatalf("error=%q err=%v", res.Error, err)
		}
		return recipients
	}
	if got := strings.Join(run(string(events.StockLow)), ","); got != "cashier-1" {
		t.Fatalf("no roles chosen: recipients %q, want the run user", got)
	}
	saved = []map[string]any{{"category": "inventory", "setting_key": "low_stock_alert_roles", "setting_value": `["manager","inventory_staff"]`}}
	if got := strings.Join(run(string(events.StockLow)), ","); got != "m1,k1" {
		t.Fatalf("roles chosen: recipients %q, want m1,k1", got)
	}
	if got := strings.Join(run(string(events.SaleCreated)), ","); got != "cashier-1" {
		t.Fatalf("another event: recipients %q, want the run user", got)
	}
}
