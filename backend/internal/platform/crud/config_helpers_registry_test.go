package crud

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func TestEntityConfigForUsesRegistryLifecycleContract(t *testing.T) {
	previous := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	registry.Register(entityregistry.EntityDefinition{
		Name:            "ContractProbe",
		DefaultStatus:   "draft",
		AllowedStatuses: []string{"draft", "active"},
		RequiredFields:  []string{"name"},
	})
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(previous) })

	cfg := EntityConfigFor("ContractProbe", "test")
	if cfg.DefaultStatus != "draft" {
		t.Fatalf("default status = %q, want draft", cfg.DefaultStatus)
	}
	if len(cfg.Validators) != 2 {
		t.Fatalf("validators = %d, want required fields and status", len(cfg.Validators))
	}

	valid := map[string]any{"name": "Probe", "status": " ACTIVE "}
	for _, validator := range cfg.Validators {
		if err := validator.Validate(context.Background(), valid); err != nil {
			t.Fatalf("valid contract: %v", err)
		}
	}
	if valid["status"] != "active" {
		t.Fatalf("normalized status = %v, want active", valid["status"])
	}

	for _, tc := range []map[string]any{
		{"status": "draft"},
		{"name": "Probe", "status": "unknown"},
	} {
		var rejected bool
		for _, validator := range cfg.Validators {
			if validator.Validate(context.Background(), tc) != nil {
				rejected = true
			}
		}
		if !rejected {
			t.Fatalf("contract accepted invalid payload: %#v", tc)
		}
	}
}
