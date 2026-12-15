package workflow

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

func TestRegisterLogicRunner(t *testing.T) {
	svc := newUnitService()
	registerLogicRunner(svc)
	t.Cleanup(func() { runner.Register(nil) })

	if !runner.Available() {
		t.Fatal("expected logic runner registered after workflow wire")
	}
}
