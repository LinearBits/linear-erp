//go:build integration

package http_test

import (
	"testing"

	subservice "github.com/LinearBits/linear-erp/internal/modules/subscriptions/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSubscriptionsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		subservice.RegisterFunctions(reg, subservice.New(deps))
	}
	pending := func() map[string]any {
		return map[string]any{
			"customer_id": testutil.SaleFixtureCustomerID, "billing_cycle": "monthly",
			"amount": 29.99, "currency": "USD", "status": "pending",
		}
	}

	t.Run("activateSubscription then cancelSubscription", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "subscriptions", "CustomerSubscription", pending(), register)

		sub := decodeFunctionData(t, doFunctionPostIT(t, handler, "/activateSubscription", map[string]any{"id": id}), "activateSubscription")
		if sub["status"] != "active" {
			t.Fatalf("expected status active, got %#v", sub["status"])
		}
		if sub["started_at"] == nil {
			t.Fatal("expected started_at to be set")
		}

		cancelled := decodeFunctionData(t, doFunctionPostIT(t, handler, "/cancelSubscription", map[string]any{
			"id": id, "reason": "Customer request",
		}), "cancelSubscription")
		if cancelled["status"] != "cancelled" {
			t.Fatalf("expected status cancelled, got %#v", cancelled["status"])
		}
		if cancelled["cancel_reason"] != "Customer request" {
			t.Fatalf("expected cancel_reason, got %#v", cancelled["cancel_reason"])
		}
	})

	t.Run("activateSubscription requires the subscription id", func(t *testing.T) {
		handler, _ := lifecycleFlowHandler(t, "subscriptions", "CustomerSubscription", pending(), register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/activateSubscription", map[string]any{}), "activateSubscription without id")
	})
}
