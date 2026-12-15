package app

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

// TestPluginHostFromRegisteredManifests verifies that the manifests registered
// via active suite init() hooks form a valid graph: dependencies resolve,
// required capabilities are provided, there are no cycles, and intra-suite
// dependencies order cleanly.
func TestPluginHostFromRegisteredManifests(t *testing.T) {
	host, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		t.Fatalf("plugin host failed on registered manifests: %v", err)
	}

	if _, ok := host.Get("auth"); !ok {
		t.Fatal("expected kernel plugin auth to be registered")
	}

	order := host.Order()
	t.Logf("plugin startup order (%d): %v", len(order), order)

	if profile.HasSuite(suites.SuiteCommerce) {
		posIdx := indexOf(order, "pos")
		if posIdx < 0 {
			t.Fatalf("pos not in order: %v", order)
		}
		salesIdx := indexOf(order, "sales")
		if salesIdx < 0 || salesIdx > posIdx {
			t.Fatalf("dependency sales (idx %d) must precede pos (idx %d): %v", salesIdx, posIdx, order)
		}
		if psi := indexOf(order, "pos_session"); psi < 0 || psi < posIdx {
			t.Fatalf("pos_session must order after pos: %v", order)
		}
	}

	if profile.HasSuite(suites.SuiteAutomation) {
		if wfIdx := indexOf(order, "workflow"); wfIdx < 0 {
			t.Fatalf("workflow missing from order: %v", order)
		}
	}

	// Every registered manifest must appear in the host startup order.
	orderSet := make(map[string]struct{}, len(order))
	for _, id := range order {
		orderSet[id] = struct{}{}
	}
	for _, m := range pluginkit.All() {
		if _, ok := orderSet[m.ID]; !ok {
			t.Errorf("expected plugin %q to be in order but it is missing: %v", m.ID, order)
		}
	}
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}
