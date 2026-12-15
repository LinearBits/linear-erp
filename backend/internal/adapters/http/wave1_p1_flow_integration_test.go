//go:build integration

package http_test

import (
	"testing"

	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	ticketsservice "github.com/LinearBits/linear-erp/internal/modules/tickets/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestMembershipsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		membershipsservice.RegisterFunctions(reg, membershipsservice.New(deps))
	}

	t.Run("activateMembership activates inactive member", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "memberships", "Member", map[string]any{
			"customer_id": testutil.SaleFixtureCustomerID, "status": "inactive",
		}, register)
		data := decodeFunctionData(t, doFunctionPostIT(t, handler, "/activateMembership", map[string]any{"id": id}), "activateMembership")
		if data["status"] != "active" {
			t.Fatalf("expected status active, got %#v", data["status"])
		}
	})

	t.Run("activateMembership rejects already active", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "memberships", "Member", map[string]any{
			"customer_id": testutil.SaleFixtureCustomerID, "status": "active",
		}, register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/activateMembership", map[string]any{"id": id}), "activateMembership")
	})
}

func TestTicketingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("redeemTicket rejects a voided ticket", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "ticketing", "IssuedTicket", map[string]any{
			"ticket_code": "FLOW123", "status": "voided",
		}, func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
			ticketingservice.RegisterFunctions(reg, ticketingservice.New(deps))
		})
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/redeemTicket", map[string]any{"id": id}), "redeemTicket")
	})
}

func TestTicketsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		ticketsservice.RegisterFunctions(reg, ticketsservice.New(deps))
	}

	t.Run("escalateTicket escalates open ticket", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "tickets", "Ticket", map[string]any{
			"subject": "Login issue", "status": "open", "priority": "normal",
		}, register)
		data := decodeFunctionData(t, doFunctionPostIT(t, handler, "/escalateTicket", map[string]any{"id": id}), "escalateTicket")
		if data["status"] != "pending" {
			t.Fatalf("expected status pending, got %#v", data["status"])
		}
	})

	t.Run("escalateTicket rejects closed ticket", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "tickets", "Ticket", map[string]any{"subject": "Done", "status": "closed"}, register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/escalateTicket", map[string]any{"id": id}), "escalateTicket")
	})
}
