package allimports_test

import (
	"testing"

	_ "github.com/LinearBits/linear-erp/internal/modules/allimports"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestAllImportsRegistersPlugins(t *testing.T) {
	manifests := pluginkit.All()
	if len(manifests) < 50 {
		t.Fatalf("expected many registered plugins, got %d", len(manifests))
	}
}
