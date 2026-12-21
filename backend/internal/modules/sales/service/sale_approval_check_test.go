package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The till asks, as payment opens, what checkout would refuse: every answer
// matches the decision checkout takes on the same cart.
func TestCheckSaleApprovalDecisions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		role     string
		cap      float64
		discount float64
		product  string
		subtotal float64
		required bool
	}{
		{"no discount", "cashier", 10, 0, "prod-a", 100, false},
		{"within the cap", "cashier", 10, 5, "prod-a", 100, false},
		{"exactly the cap", "cashier", 10, 10, "prod-a", 100, false},
		{"over the cap", "cashier", 10, 25, "prod-a", 100, true},
		{"a cashier without a discount right", "cashier", 0, 1, "prod-a", 100, true},
		{"within a supervisor's own cap", "supervisor", 30, 25, "prod-a", 100, false},
		{"an admin has no cap", "admin", 0, 90, "prod-a", 100, false},
		{"below the minimum price, within the cap", "cashier", 10, 8, "prod-floor", 100, true},
		{"another refusal is checkout's to say", "cashier", 10, 25, "prod-a", 90, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, _ := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
				m.Seed("Product", map[string]any{"id": "prod-floor", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Floored", "price": 100.0, "min_price": 95.0})
				m.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "tenant-test", "company_id": "company-test", "register_id": "reg-1", "cashier_id": "emp-1", "status": "open"})
			})
			svc.auth = cappedAuthPort{maxDiscount: tc.cap}
			ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: tc.role})
			got, err := svc.CheckSaleApproval(ctx, types.ProcessSaleRequest{
				SessionID: "sess-1", WarehouseID: "wh-1", PaymentMethod: "cash",
				Items:    []types.ProcessSaleItem{{ProductID: tc.product, Quantity: 1, UnitPrice: decimal.NewFromInt(100)}},
				Subtotal: decimal.NewFromFloat(tc.subtotal), Discount: decimal.NewFromFloat(tc.discount),
				Total: decimal.NewFromFloat(tc.subtotal - tc.discount),
				// A token the till already holds is neither spent nor trusted here.
				DiscountApprovalToken: "held",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Required != tc.required {
				t.Fatalf("required = %t, want %t (%+v)", got.Required, tc.required, got)
			}
			if !tc.required {
				if got.Approval != nil || got.Message != "" {
					t.Fatalf("nothing is needed, yet %+v", got)
				}
				return
			}
			if got.Approval["approval_action"] != "apply_discount" || got.Approval["resource_id"] != "sess-1" ||
				got.Approval["amount"] != tc.discount || got.Message == "" {
				t.Fatalf("binding = %+v", got)
			}
		})
	}
}

type stockAnswer struct {
	plugincaps.InventoryPort
	err   error
	asked *plugincaps.StockUpdateRequest
}

func (a stockAnswer) CheckSaleStock(_ context.Context, req plugincaps.StockUpdateRequest) error {
	*a.asked = req
	return a.err
}

// A cart with no stock behind it is stopped before a manager is asked for its
// discount; any other trouble reading the stock is left to checkout.
func TestCheckSaleApprovalStopsACartWithoutStock(t *testing.T) {
	for _, tc := range []struct {
		name              string
		err               error
		blocked, required bool
	}{
		{"in stock", nil, false, true},
		{"not enough", apperr.InsufficientStock("Not enough stock of A"), true, false},
		{"stock unreadable", apperr.Internal("down", nil), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, _ := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
				m.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "tenant-test", "company_id": "company-test", "register_id": "reg-1", "cashier_id": "emp-1", "status": "open"})
			})
			svc.auth = cappedAuthPort{maxDiscount: 10}
			var asked plugincaps.StockUpdateRequest
			svc.inventoryWrite = stockAnswer{InventoryPort: svc.inventoryWrite, err: tc.err, asked: &asked}
			got, err := svc.CheckSaleApproval(ctx, types.ProcessSaleRequest{
				SessionID: "sess-1", WarehouseID: "wh-1", PaymentMethod: "cash",
				Items:    []types.ProcessSaleItem{{ProductID: "prod-a", Quantity: 1, UnitPrice: decimal.NewFromInt(100)}},
				Subtotal: decimal.NewFromInt(100), Discount: decimal.NewFromInt(25), Total: decimal.NewFromInt(75),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Blocked != tc.blocked || got.Required != tc.required || (tc.blocked && got.Message != "Not enough stock of A") {
				t.Fatalf("answer = %+v", got)
			}
			if len(asked.Items) != 1 || asked.Items[0].ProductID != "prod-a" || asked.Items[0].WarehouseID != "wh-1" || asked.Items[0].Delta != -1 {
				t.Fatalf("asked about %+v", asked.Items)
			}
		})
	}
}

func TestApprovalRequiredDetailsReadsOnlyThatRefusal(t *testing.T) {
	refusal := apperr.Forbidden("ask").WithDetails(map[string]any{"reason": "approval_required"})
	if _, msg, ok := approvalRequiredDetails(refusal); !ok || msg != "ask" {
		t.Fatalf("approval_required = %q, %t", msg, ok)
	}
	for _, err := range []error{nil, apperr.Forbidden("no"), apperr.Forbidden("no").WithDetails(map[string]any{"reason": "approval_refused"})} {
		if _, _, ok := approvalRequiredDetails(err); ok {
			t.Fatalf("%v read as an approval request", err)
		}
	}
}
