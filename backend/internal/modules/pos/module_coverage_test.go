package pos

import "testing"

func TestPOSModuleManifest(t *testing.T) {
	mod := &POSModule{}
	m := mod.Manifest()
	if m.ID != "pos" {
		t.Fatalf("manifest id=%q", m.ID)
	}
}
