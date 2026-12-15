package entitypolicy

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	for _, entity := range []string{
		"fixedasset", "journalentry", "product", "productvariant",
		"posterminalconfig", "receipt", "unitofmeasure",
		"userrole", "account", "systemsetting",
	} {
		RegisterEntitySupport(entity, SupportImplemented)
	}
	os.Exit(m.Run())
}

func TestRegistryConsistency_AllEntityKeysAreLowercase(t *testing.T) {
	for key := range entitySupportRegistry {
		for _, c := range key {
			if c >= 'A' && c <= 'Z' {
				t.Errorf(
					"entity registry key %q contains uppercase character; keys should be normalized lowercase",
					key,
				)
				break
			}
		}
	}
}

func TestRegistryConsistency_NoDuplicateEntityKeys(t *testing.T) {
	seen := map[string]bool{}
	for key := range entitySupportRegistry {
		if seen[key] {
			t.Errorf("duplicate entity key: %q", key)
		}
		seen[key] = true
	}
}

func TestEntitySupportState_NormalizesInput(t *testing.T) {
	cases := []struct {
		input    string
		expected SupportState
	}{
		{"FixedAsset", SupportImplemented},
		{"product", SupportImplemented},
		{"Product", SupportImplemented},
		{"product_variant", SupportImplemented},
		{"unit-of-measure", SupportImplemented},
		{"POSTerminalConfig", SupportImplemented},
		{"UnitOfMeasure", SupportImplemented},
		{"Account", SupportImplemented},
		{"JournalEntry", SupportImplemented},
		{"SystemSetting", SupportImplemented},
		{"  Product  ", SupportImplemented},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := entitySupportState(tc.input)
			if got != tc.expected {
				t.Errorf("entitySupportState(%q) = %s, want %s", tc.input, got, tc.expected)
			}
		})
	}
}

func TestDynamicSupportRegistration(t *testing.T) {
	entity := "dynamic_test_entity"
	state := SupportImplemented

	RegisterEntitySupport(entity, state)
	if got := entitySupportState(entity); got != state {
		t.Errorf("entitySupportState(%q) = %s, want %s", entity, got, state)
	}
}
