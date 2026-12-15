package app

import (
	"context"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestNewInfra_RequiresDatabaseURL(t *testing.T) {
	ctx := context.Background()
	cfg := platformcfg.Config{
		AppEnv:    "test",
		JWTSecret: "unit-test-jwt-secret-not-for-production-use",
	}
	_, err := NewInfra(ctx, cfg)
	if err == nil {
		t.Fatal("expected error with incomplete infra config")
	}
}
