package subscriptions_test

import (
	"slices"
	"testing"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
)

// TestPluginSpec verifies that the subscriptions PluginSpec is well-formed.
func TestPluginSpec(t *testing.T) {
	spec := subscriptionstypes.PluginSpec()

	if spec.ID == "" {
		t.Error("PluginSpec.ID must not be empty")
	}
	if spec.Title == "" {
		t.Error("PluginSpec.Title must not be empty")
	}
	if len(spec.Entities) == 0 {
		t.Error("PluginSpec.Entities must not be empty")
	}
	for _, e := range spec.Entities {
		if e.Name == "" {
			t.Errorf("entity spec has empty Name: %+v", e)
		}
		if e.Table == "" {
			t.Errorf("entity %q has empty Table", e.Name)
		}
	}
}

func TestSubscriptionHistoryFilterIsAllowed(t *testing.T) {
	for _, entity := range subscriptionstypes.PluginSpec().Entities {
		if entity.Name == subscriptionstypes.EntityCustomerSubscription {
			if !slices.Contains(entity.AllowedFilterFields, "cancelled_at") {
				t.Fatal("the subscription dashboard cannot query cancellations by date")
			}
			if !slices.Contains(entity.RestrictedFields, "billing_anchor") {
				t.Fatal("the renewal anchor is writable from generic forms")
			}
			return
		}
	}
	t.Fatal("customer subscription entity is missing")
}

// TestSpecEnabledByDefault verifies the plugin is enabled by default.
func TestSpecEnabledByDefault(t *testing.T) {
	spec := subscriptionstypes.PluginSpec()
	if !spec.EnabledByDefault {
		t.Error("subscriptions plugin should be enabled by default")
	}
}

// TestEntityConstants verifies that the exported entity-name constants are non-empty.
func TestEntityConstants(t *testing.T) {
	if subscriptionstypes.EntitySubscriptionPlan == "" {
		t.Error("EntitySubscriptionPlan constant must not be empty")
	}
	if subscriptionstypes.EntityCustomerSubscription == "" {
		t.Error("EntityCustomerSubscription constant must not be empty")
	}
}

// A generic save cannot change the lifecycle status: the entity restricts it.
func TestLifecycleStatusIsRestricted(t *testing.T) {
	for _, e := range subscriptionstypes.PluginSpec().Entities {
		if e.Name != subscriptionstypes.EntityCustomerSubscription {
			continue
		}
		for _, f := range e.RestrictedFields {
			if f == "status" {
				return
			}
		}
		t.Fatalf("%s RestrictedFields = %v, want status", e.Name, e.RestrictedFields)
	}
	t.Fatal("entity missing from the spec")
}
