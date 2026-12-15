package pluginkit

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakeWorkflowOwner struct{ owner string }

func (f fakeWorkflowOwner) WorkflowOwner(context.Context, string, string) (string, error) {
	return f.owner, nil
}

func TestResolveOptional(t *testing.T) {
	ctx := context.Background()

	reg := NewServiceRegistry()
	if _, ok, err := ResolveOptional(ctx, reg, WorkflowOwnerCapability); ok || err != nil {
		t.Fatalf("unregistered capability: ok=%v err=%v, want unavailable without error", ok, err)
	}

	reg.Register(plugincaps.CapWorkflowOwner, fakeWorkflowOwner{owner: "u1"})
	port, ok, err := ResolveOptional(ctx, reg, WorkflowOwnerCapability)
	if err != nil || !ok {
		t.Fatalf("registered capability: ok=%v err=%v", ok, err)
	}
	if owner, _ := port.WorkflowOwner(ctx, "t", "w"); owner != "u1" {
		t.Fatalf("owner = %q", owner)
	}

	reg.Register(plugincaps.CapHRAccounts, "not a port")
	if _, ok, err := ResolveOptional(ctx, reg, HRAccountsCapability); ok || err == nil || errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("mistyped provider: ok=%v err=%v, want a failure other than unavailable", ok, err)
	}
	if _, _, err := ResolveOptional(ctx, nil, HRAccountsCapability); err == nil {
		t.Fatal("no registry must fail")
	}
}
