package tenant

import (
	"context"
	"testing"
)

func TestEffectiveRole(t *testing.T) {
	base := WithScope(context.Background(), Scope{BaseRoleType: " supervisor ", Role: "cashier"})
	if got := EffectiveRole(base, "cashier"); got != "supervisor" {
		t.Fatalf("base role = %q", got)
	}

	assigned := WithScope(context.Background(), Scope{Role: " manager "})
	if got := EffectiveRole(assigned, "cashier"); got != "manager" {
		t.Fatalf("assigned role = %q", got)
	}

	if got := EffectiveRole(context.Background(), "cashier"); got != "cashier" {
		t.Fatalf("fallback = %q", got)
	}
}
