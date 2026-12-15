package receiving_test

import (
	"testing"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
)

const pluginID = "receiving"
const pluginTitle = "Receiving & Putaway"

// TestReceivingPluginSpec verifies the PluginSpec carries correct identifiers.
func TestReceivingPluginSpec(t *testing.T) {
	spec := receivingtypes.PluginSpec()
	if spec.ID != pluginID {
		t.Errorf("spec.ID: expected %q, got %q", pluginID, spec.ID)
	}
	if spec.Title != pluginTitle {
		t.Errorf("spec.Title: expected %q, got %q", pluginTitle, spec.Title)
	}
}
