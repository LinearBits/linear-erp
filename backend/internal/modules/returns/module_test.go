package returns

import (
	"testing"

	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
)

func TestReturnsModulePluginSpec(t *testing.T) {
	spec := returnstypes.PluginSpec()
	if spec.ID != "returns" {
		t.Fatalf("expected returns module id, got %q", spec.ID)
	}
}
