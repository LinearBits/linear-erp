package types

import (
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
)

func TestEventEntityType(t *testing.T) {
	cases := map[string]string{
		"customer.created":       "Customer",
		"Customer.Updated":       "Customer",
		"order.created":          "PurchaseOrder",
		"stock.low":              "Product",
		"stock.adjusted":         "StockAdjustment",
		"pos.session.closed":     "CashierSession",
		"purchase_order.created": "PurchaseOrder",
		"auth.login.failed":      "",
		"manual":                 "",
		"customer":               "",
		"":                       "",
	}
	for event, want := range cases {
		if got := EventEntityType(event); got != want {
			t.Errorf("EventEntityType(%q) = %q, want %q", event, got, want)
		}
	}
}

// matchesSQL evaluates an EntityEventMatch the way the documents query does.
func (m EntityEventMatch) matchesSQL(event string) bool {
	event = strings.ToLower(event)
	if slices.Contains(m.Events, event) {
		return true
	}
	prefix, _, found := strings.Cut(event, ".")
	return found && slices.Contains(m.Prefixes, prefix) && !slices.Contains(m.Excluded, event)
}

func TestEntityEventMatchAgreesWithEventEntityType(t *testing.T) {
	events := []string{"customer.created", "order.created", "stock.low", "stock.updated", "stock.adjusted",
		"stock_adjustment.created", "pos.session.opened", "sale.created", "sales_order.confirmed", "auth.login.failed", "manual"}
	for event := range eventEntityTypes {
		events = append(events, event)
	}
	for prefix := range eventPrefixEntityTypes {
		events = append(events, prefix+".created")
	}
	types := []string{"Product", "PurchaseOrder", "StockAdjustment", "CashierSession", "Customer", "Sale", "SalesOrder", "Nothing"}
	for _, entityType := range types {
		m := EntityEventMatchFor(entityType)
		for _, event := range events {
			if got, want := m.matchesSQL(event), EventEntityType(event) == entityType; got != want {
				t.Errorf("%s / %s: match %v, EventEntityType says %v", entityType, event, got, want)
			}
		}
	}
}

// The web app keeps its own copy of the table; both must say the same.
func TestEventEntityTypesMatchFrontend(t *testing.T) {
	events := frontendtest.TriggerSamples(t)
	entities := make(map[string]string, len(events))
	for event := range events {
		entities[event] = EventEntityType(event)
	}
	frontendtest.Check(t, "triggers", map[string]any{"samples": events, "entities": entities})
}
