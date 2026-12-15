package service

import (
	"testing"
	"time"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPinToSessionRole(t *testing.T) {
	if pinToSessionRole("supervisor") != postypes.RoleSupervisor {
		t.Fatal("supervisor tier")
	}
	if pinToSessionRole("pos_admin") != postypes.RolePosAdmin {
		t.Fatal("pos_admin tier")
	}
	if pinToSessionRole("unknown") != postypes.RoleCashier {
		t.Fatal("default cashier")
	}
}

// Only the three tier names map; a role type is not a tier.
func TestPinToSessionRole_OnlyCanonicalTiers(t *testing.T) {
	for _, tier := range []string{"admin", "POS_ADMIN", " pos_admin "} {
		if pinToSessionRole(tier) != postypes.RoleCashier {
			t.Fatalf("tier %q must not map to pos_admin", tier)
		}
	}
}

func TestNewService_DeviceTTLFromConfig(t *testing.T) {
	deps := depstest.Complete(pluginkit.ServiceDeps{})
	deps.Config.POSDeviceTTL = 3 * 24 * time.Hour
	svc := NewService(deps).(*service)
	if svc.DeviceTTL() != 3*24*time.Hour {
		t.Fatalf("ttl=%v", svc.DeviceTTL())
	}
}
