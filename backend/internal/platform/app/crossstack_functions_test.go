package app

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

func TestRegisterCrossStackFunctions_registersLifecycleHelpers(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterCrossStackFunctions(reg)

	for _, name := range []string{"module_background_start", "module_shutdown"} {
		if !reg.Has(name) {
			t.Fatalf("expected %q to be registered", name)
		}
	}
}
