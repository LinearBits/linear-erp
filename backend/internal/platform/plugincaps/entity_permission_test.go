package plugincaps

import (
	"context"
	"errors"
	"testing"
)

type grantOnly struct {
	AuthorizationPort
	resource string
	calls    *[]string
}

func (g grantOnly) CheckPermission(ctx context.Context, resource, _ string) error {
	if g.calls != nil {
		*g.calls = append(*g.calls, resource)
	}
	if resource == g.resource {
		return nil
	}
	return errors.New("denied")
}

func TestCheckEntityPermission(t *testing.T) {
	ctx := context.Background()
	if err := CheckEntityPermission(ctx, grantOnly{resource: "employee"}, "LeaveRequest", ActionExport); err != nil {
		t.Fatalf("a leave request is granted through its employee alias: %v", err)
	}
	if err := CheckEntityPermission(ctx, grantOnly{resource: "LeaveRequest"}, "LeaveRequest", ActionExport); err != nil {
		t.Fatalf("own resource: %v", err)
	}
	if err := CheckEntityPermission(ctx, grantOnly{resource: "employee"}, "Invoice", ActionExport); err == nil {
		t.Fatal("an unrelated grant must not authorize the entity")
	}
}

func TestCheckEntityPermission_AuditsEntityOnceOnDeny(t *testing.T) {
	var calls []string
	err := CheckEntityPermission(context.Background(), grantOnly{resource: "other", calls: &calls}, "UserRole", ActionView)
	if err == nil {
		t.Fatal("expected deny")
	}
	// Silent probes for UserRole + accesscontrol, then one audited UserRole check.
	if len(calls) < 3 || calls[len(calls)-1] != "UserRole" {
		t.Fatalf("calls=%v", calls)
	}
}
