package app

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

type stubModule struct{ name string }

func (s stubModule) Name() string { return s.name }

func (stubModule) RegisterFunctions(_ any) {}

func (stubModule) RegisterRoutes(_ any) {}

func (stubModule) RegisterPublicRoutes(_ any) {}

func (stubModule) RegisterSubscribers(_ *events.Bus) {}

func TestModuleRegistry_RegisterAndNames(t *testing.T) {
	r := NewModuleRegistry()
	r.Register(stubModule{name: "a"})
	r.Register(stubModule{name: "b"})
	names := r.Names()
	if len(names) != 2 || names[0] != "a" || names[1] != "b" {
		t.Fatalf("%v", names)
	}
}
