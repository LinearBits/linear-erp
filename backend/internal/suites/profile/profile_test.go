package profile

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
)

func TestProfile_AlwaysIncludesKernelAndValidHost(t *testing.T) {
	if !HasSuite(suites.SuiteKernel) {
		t.Fatal("kernel suite must always be compiled in")
	}
	active := ActiveSuites()
	if len(active) == 0 {
		t.Fatal("ActiveSuites returned empty slice")
	}

	// Ensure compiled manifests form a valid pluginkit.Host and default-enabled set.
	h, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		t.Fatalf("pluginkit.NewHost for active suites %v failed: %v", active, err)
	}
	if err := h.ValidateEnabledSet(func(id string) bool {
		m, ok := h.Get(id)
		return ok && pluginkit.EffectiveEnabledByDefault(m)
	}); err != nil {
		t.Fatalf("default enablement set inconsistent for suites %v: %v", active, err)
	}
}
