package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

func TestIsClientIPAllowed_UsesPOSAllowlist(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	posCfg := types.TenantSecurityConfig{
		TenantID:     testTenantID,
		PairingMode:  "any",
		AllowedCIDRs: []string{"192.168.0.0/16"},
	}
	if err := svc.store.SaveTenantSecurity(ctx, posCfg); err != nil {
		t.Fatalf("save pos security: %v", err)
	}

	allowed, err := svc.isClientIPAllowed(ctx, testTenantID, "192.168.1.1")
	if err != nil || !allowed {
		t.Fatalf("expected IP inside POS CIDR to be allowed, err=%v", err)
	}
	allowed, err = svc.isClientIPAllowed(ctx, testTenantID, "10.0.0.1")
	if err != nil || allowed {
		t.Fatalf("expected IP outside POS CIDR to be denied, allowed=%v err=%v", allowed, err)
	}
}
