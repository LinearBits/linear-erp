package subscriptions_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsSubscriptionsPending(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("CustomerSubscription", map[string]any{"status": "pending"}); err != nil {
		t.Fatalf("creating a pending subscription: %v", err)
	}
	for _, status := range []string{"active", "paused", "overdue", "cancelled"} {
		if err := entitypolicy.PrepareGenericCreate("CustomerSubscription", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	pending := map[string]any{"status": "pending"}
	if err := entitypolicy.PrepareGenericUpdate("CustomerSubscription", pending, map[string]any{"status": "pending"}); err != nil {
		t.Fatalf("echoing pending: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("CustomerSubscription", pending, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected activating by a direct update to fail")
	}
	for _, status := range []string{"active", "paused", "overdue", "cancelled"} {
		if err := entitypolicy.PrepareGenericUpdate("CustomerSubscription", map[string]any{"status": status}, map[string]any{"status": "pending"}); err == nil {
			t.Fatalf("expected returning a %s subscription to pending to fail", status)
		}
		if err := entitypolicy.CheckGenericDelete("CustomerSubscription", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected deleting a %s subscription to fail", status)
		}
	}
	if err := entitypolicy.CheckGenericDelete("CustomerSubscription", pending); err != nil {
		t.Fatalf("deleting a pending subscription: %v", err)
	}
}
