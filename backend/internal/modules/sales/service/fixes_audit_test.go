package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestResolveSaleTenders_SplitPaidEntirelyByGiftCardAndLoyalty(t *testing.T) {
	t.Parallel()
	got, err := resolveSaleTenders(saleParams{
		Total:         decf(100),
		PaymentMethod: tenderMethodSplit,
		CustomerID:    "c1",
		PaymentDetails: []byte(`{
			"gift_card_redemptions":[{"card_id":"gc1","amount":60}],
			"loyalty":{"points_redeemed":400},
			"split_payments":[{"method":"gift_card","amount":60},{"method":"loyalty_points","amount":40}]
		}`),
	}, 0.1)
	if err != nil {
		t.Fatalf("resolveSaleTenders: %v", err)
	}
	if !got.CashNet.IsZero() || !got.CardNet.IsZero() {
		t.Fatalf("expected zero cash/card net, got cash=%s card=%s", got.CashNet, got.CardNet)
	}
	byMethod := tendersByMethod(got.Tenders)
	if byMethod["gift_card"] != 60 || byMethod["loyalty_points"] != 40 || len(byMethod) != 2 {
		t.Fatalf("tenders = %+v", byMethod)
	}

	if _, err := resolveSaleTenders(saleParams{
		Total:         decf(100),
		PaymentMethod: tenderMethodSplit,
	}, 0.1); err == nil || !strings.Contains(err.Error(), "split_payments") {
		t.Fatalf("expected split_payments error when due remains, got %v", err)
	}
}

func TestRecurringInvoices_NormalizeUpdateValidatesFieldsWhenEnding(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRecurringInvoice, map[string]any{
		"id":         "rec-1",
		"tenant_id":  "t1",
		"company_id": "c1",
		"status":     types.RecurringInvoiceActive,
		"name":       "Monthly Retainer",
		"problem":    "transient",
	})
	svc := NewRecurringInvoices(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo),
	}))
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "supervisor")

	if err := svc.normalizeUpdate(ctx, "rec-1", map[string]any{
		"status":   types.RecurringInvoiceEnded,
		"discount": -5,
	}); err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("expected validation error when ending with negative discount, got %v", err)
	}

	patch := map[string]any{"status": types.RecurringInvoiceEnded}
	if err := svc.normalizeUpdate(ctx, "rec-1", patch); err != nil {
		t.Fatalf("ending valid schedule failed: %v", err)
	}
	if patch["problem"] != nil {
		t.Fatalf("expected problem cleared, got %v", patch["problem"])
	}
}

func TestSalesOrderApprovalReasons_UsesForeignExchangeRateForNonAdmin(t *testing.T) {
	svc, _, ctx := salesOrderApprovalFixture(t)
	svc.financeLookup = fixedRate{rate: 50}
	order := approvalOrder(5) // 5 USD * 50 = 250 EGP >= 90 EGP min_price
	order["currency"] = "USD"
	reasons, err := svc.salesOrderApprovalReasons(ctx, order)
	if err != nil {
		t.Fatalf("salesOrderApprovalReasons: %v", err)
	}
	for _, r := range reasons {
		if strings.Contains(r, "minimum price") {
			t.Fatalf("unexpected min-price hold on converted USD order: %v", reasons)
		}
	}

	svc.financeLookup = fixedRate{rate: 0}
	if _, err := svc.salesOrderApprovalReasons(ctx, order); err == nil {
		t.Fatal("expected error when foreign-currency order has no exchange rate for non-admin")
	}
}

func TestRefuseB2BOrderBelowMinimum_ConvertsForeignCurrencyOrder(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	svc.financeLookup = fixedRate{rate: 50}
	repo.Seed("B2bTier", map[string]any{
		"id": "tier-1", "tenant_id": "t1", "company_id": "c1", "name": "Gold", "status": "active",
		"min_order_amount": 150.0,
	})
	repo.Seed("B2bContract", map[string]any{
		"id": "k1", "tenant_id": "t1", "company_id": "c1",
		"customer_id": "cust-1", "status": "active", "tier_id": "tier-1",
	})

	high := approvalOrder(10) // 10 USD * 50 = 500 EGP >= 150 EGP
	high["currency"] = "USD"
	if err := svc.refuseB2BOrderBelowMinimum(ctx, high); err != nil {
		t.Fatalf("expected converted high order to pass minimum, got %v", err)
	}

	low := approvalOrder(2) // 2 USD * 50 = 100 EGP < 150 EGP
	low["currency"] = "USD"
	if err := svc.refuseB2BOrderBelowMinimum(ctx, low); err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("expected converted low order to fail minimum, got %v", err)
	}
}

