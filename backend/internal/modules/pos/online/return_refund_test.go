package online

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSettleReturnRefundJobCompletesPendingPaymentAndClearsRefundStatus(t *testing.T) {
	t.Parallel()
	mock := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	mock.Seed("Payment", map[string]any{
		"id":             "pay-match",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"reference_type": "sale",
		"reference_id":   "sale-1",
		"payment_method": plugincaps.PrepaidOrderTender,
		"status":         "pending",
		"refund_status":  "pending",
		"void_reason":    "Return RET-1",
		"raw_payload":    map[string]any{"return_id": "ret-1"},
	})
	mock.Seed("Payment", map[string]any{
		"id":             "pay-other-return",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"reference_type": "sale",
		"reference_id":   "sale-1",
		"payment_method": plugincaps.PrepaidOrderTender,
		"status":         "pending",
		"refund_status":  "pending",
		"void_reason":    "Return RET-2",
		"raw_payload":    map[string]any{"return_id": "ret-2"},
	})

	s := &Service{deps: depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(mock),
	})}
	// Use a dedicated test helper path by passing Purpose non-order (or check Payment update directly via s.deps.CRUD).
	settled, err := s.settleReturnRefundPayment(ctx, onlinepay.RefundJob{
		Purpose:     onlinepay.PurposeOrder,
		ReferenceID: "ord-1",
		SaleID:      "sale-1",
		ReturnID:    "ret-1",
		Amount:      decimal.RequireFromString("12.50"),
		Currency:    "USD",
	}, onlinepay.Refunded{ProviderRefundID: "re_123"})
	if err != nil {
		t.Fatalf("settleReturnRefundPayment: %v", err)
	}
	if settled != 1 {
		t.Fatalf("settled = %d, want 1", settled)
	}
	// Replaying after the payment is already completed must be a no-op so
	// online_orders.refunded_amount is never double-counted.
	settledAgain, err := s.settleReturnRefundPayment(ctx, onlinepay.RefundJob{
		Purpose:     onlinepay.PurposeOrder,
		ReferenceID: "ord-1",
		SaleID:      "sale-1",
		ReturnID:    "ret-1",
		Amount:      decimal.RequireFromString("12.50"),
		Currency:    "USD",
	}, onlinepay.Refunded{ProviderRefundID: "re_123"})
	if err != nil || settledAgain != 0 {
		t.Fatalf("replay settled = %d, err = %v; want 0, nil", settledAgain, err)
	}
	got, _ := mock.Get(ctx, "Payment", "pay-match")
	if got["status"] != "completed" {
		t.Fatalf("status = %v, want completed", got["status"])
	}
	if got["refund_status"] != nil {
		t.Fatalf("refund_status = %v, want nil (chk_payments_refund_status)", got["refund_status"])
	}
	if got["reference_number"] != "re_123" || got["gateway_transaction_id"] != "re_123" {
		t.Fatalf("refund refs = %v / %v, want re_123", got["reference_number"], got["gateway_transaction_id"])
	}
	if !strings.Contains(got["void_reason"].(string), "re_123") {
		t.Fatalf("void_reason = %q, want provider refund id", got["void_reason"])
	}
	other, _ := mock.Get(ctx, "Payment", "pay-other-return")
	if other["status"] != "pending" || other["refund_status"] != "pending" {
		t.Fatalf("other return payment should remain pending, got %v / %v", other["status"], other["refund_status"])
	}
}
