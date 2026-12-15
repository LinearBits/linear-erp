package rowpolicy

import (
	"context"
	"testing"
)

func TestGovernedMutationMarkerIsEntitySpecific(t *testing.T) {
	ctx := WithGovernedMutation(context.Background(), "UserRole")
	if !IsGovernedMutation(ctx, "userrole") {
		t.Fatal("expected canonical UserRole marker")
	}
	if IsGovernedMutation(ctx, "Role") {
		t.Fatal("governed mutation marker must not bypass another entity policy")
	}
}
