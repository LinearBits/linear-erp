package pluginkit

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestAllTypedCapabilityNames_CoverAllCapConstants(t *testing.T) {
	refs := make(map[string]struct{})
	for _, name := range AllTypedCapabilityNames() {
		if _, dup := refs[name]; dup {
			t.Errorf("duplicate CapabilityRef for %q", name)
		}
		refs[name] = struct{}{}
	}

	catalogue := make(map[string]struct{})
	for _, cv := range plugincaps.AllCapabilityVersions() {
		catalogue[cv.Name] = struct{}{}
	}

	for name := range catalogue {
		if _, ok := refs[name]; !ok {
			t.Errorf("Cap %q missing typed CapabilityRef in AllTypedCapabilityNames", name)
		}
	}
	for name := range refs {
		if _, ok := catalogue[name]; !ok {
			t.Errorf("CapabilityRef %q has no matching Cap* in AllCapabilityVersions", name)
		}
	}
}
