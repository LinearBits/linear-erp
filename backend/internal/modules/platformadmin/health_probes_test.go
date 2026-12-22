package platformadmin

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

func TestHealthNamesTheTilesAndCountsStoppedWork(t *testing.T) {
	t.Cleanup(func() { healthProbes.Store(nil) })
	redis, ops := "connected", erpcontract.OperationsSnapshot{OldestEventSeconds: 3}
	SetHealthProbes(HealthProbes{
		Redis:      func(context.Context) string { return redis },
		Operations: func(context.Context) erpcontract.OperationsSnapshot { return ops },
	})
	read := func(db string) map[string]any {
		health := map[string]any{"dbStatus": db}
		addProbes(context.Background(), health)
		return health
	}
	if h := read("healthy"); h["status"] != "healthy" || h["database"] != "healthy" || h["redis"] != "connected" {
		t.Fatalf("healthy = %v", h)
	}
	if h := read("degraded"); h["status"] != "degraded" {
		t.Fatalf("database down = %v", h)
	}
	ops.DeadLetters.Count = 1
	if h := read("healthy"); h["status"] != "degraded" {
		t.Fatalf("dead letter waiting = %v", h)
	}
	ops, redis = erpcontract.OperationsSnapshot{}, "not used"
	if h := read("healthy"); h["status"] != "healthy" {
		t.Fatalf("no Redis configured = %v", h)
	}
}
