package service

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestDefaultService_SubscriberSkipsCacheInvalidationWhenPluginDisabled(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := context.Background()
	cacheKey := "dashboard:data:t1:c1:30d"
	if err := rdb.Set(ctx, cacheKey, "cached", 0).Err(); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	bus := events.NewBus()
	reg := pluginkit.NewServiceRegistry()

	enabled := false
	_ = NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubDashboardRepo{}),
		Registry: reg,
		Redis:    rdb,
		EventBus: bus,
		PluginEnabled: func(_ context.Context, _, _ string) (bool, error) {
			return enabled, nil
		},
	}))

	bus.Publish(ctx, events.Event{
		Type:      events.SaleCreated,
		TenantID:  "t1",
		CompanyID: "c1",
	})

	if !mr.Exists(cacheKey) {
		t.Fatal("expected cache key to remain when dashboard plugin is disabled")
	}

	enabled = true
	bus.Publish(ctx, events.Event{
		Type:      events.SaleCreated,
		TenantID:  "t1",
		CompanyID: "c1",
	})

	if mr.Exists(cacheKey) {
		t.Fatal("expected cache key to be invalidated when dashboard plugin is enabled")
	}
}
