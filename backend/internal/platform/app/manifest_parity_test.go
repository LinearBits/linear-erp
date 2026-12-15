package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestValidateManifestParity_AllPresent(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{
			ID: "sales", Version: "1.0.0", Title: "Sales", Core: true,
			Provides:  []pluginkit.Capability{plugincaps.CapSalesPolicy},
			Functions: []string{"processSaleTransaction"},
		},
	})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapSalesPolicy, struct{}{})

	funcReg := functions.NewRegistry()
	funcReg.RegisterFunc("processSaleTransaction", func(ctx context.Context, payload json.RawMessage) (any, error) {
		return nil, nil
	})

	if err := ValidateManifestParity(context.Background(), host, funcReg, reg); err != nil {
		t.Fatalf("ValidateManifestParity: %v", err)
	}
}

func TestValidateManifestParity_CoreMissingFails(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{
			ID: "inventory", Version: "1.0.0", Title: "Inventory", Core: true,
			Provides:  []pluginkit.Capability{plugincaps.CapInventoryStock},
			Functions: []string{"adjustStock"},
		},
	})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	reg := pluginkit.NewServiceRegistry()
	funcReg := functions.NewRegistry()

	err = ValidateManifestParity(context.Background(), host, funcReg, reg)
	if err == nil {
		t.Fatal("expected parity error for missing core provides/functions")
	}
}

func TestValidateManifestParity_RegisteredNotDeclaredFails(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{
			ID: "sales", Version: "1.0.0", Title: "Sales", Core: true,
			Provides: []pluginkit.Capability{plugincaps.CapSalesPolicy},
		},
	})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapSalesPolicy, struct{}{})
	// Runtime binds sales.lookup but Provides omits it — reverse parity must fail.
	reg.RegisterWithOrigin(plugincaps.CapSalesLookup, "sales", struct{}{})

	funcReg := functions.NewRegistry()
	err = ValidateManifestParity(context.Background(), host, funcReg, reg)
	if err == nil {
		t.Fatal("expected parity error for registered-but-undeclared capability")
	}
}

func TestValidateManifestParity_UnattributedRegistrationSkipped(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{
			ID: "sales", Version: "1.0.0", Title: "Sales", Core: true,
			Provides: []pluginkit.Capability{plugincaps.CapSalesPolicy},
		},
	})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapSalesPolicy, struct{}{})
	// Composition-root / fallback registrations have empty origin — not reverse-checked.

	funcReg := functions.NewRegistry()
	if err := ValidateManifestParity(context.Background(), host, funcReg, reg); err != nil {
		t.Fatalf("ValidateManifestParity: %v", err)
	}
}
