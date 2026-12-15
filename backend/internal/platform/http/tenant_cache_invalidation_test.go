package http

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// A tenant suspended or deleted on one replica must stop resolving on the
// others too, not only after their lookup cache TTL (5 minutes).
func TestInvalidateTenantCache_ReachesOtherReplicas(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	t.Cleanup(func() { tenantCachePublisher.Store(nil) })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	StartTenantCacheInvalidationSubscriber(ctx, rdb)

	otherReplica := rdb.Subscribe(ctx, tenantCacheInvalidationChannel)
	t.Cleanup(func() { _ = otherReplica.Close() })
	if _, err := otherReplica.Receive(ctx); err != nil {
		t.Fatal(err)
	}

	const suspended = "44444444-4444-4444-4444-444444444444"
	InvalidateTenantCache(suspended)

	select {
	case msg := <-otherReplica.Channel():
		if msg.Payload != suspended {
			t.Fatalf("published %q, want %q", msg.Payload, suspended)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("InvalidateTenantCache published nothing for the other replicas")
	}
}

func TestTenantCacheSubscriber_EvictsTenantInvalidatedElsewhere(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	t.Cleanup(func() { tenantCachePublisher.Store(nil) })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	StartTenantCacheInvalidationSubscriber(ctx, rdb)

	const deleted = "55555555-5555-5555-5555-555555555555"
	tenantLookupResults.store(deleted, true, time.Now())
	t.Cleanup(func() { tenantLookupResults.delete(deleted) })
	hostTenantCache.Set(time.Now(), "gone.example.com\x00gone", map[string]any{"id": deleted})

	deadline := time.Now().Add(10 * time.Second)
	for {
		_, cached := tenantLookupResults.lookup(deleted, time.Now())
		_, hostCached := hostTenantCache.Get(time.Now(), "gone.example.com\x00gone")
		if !cached && !hostCached {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("a tenant invalidated on another replica stayed cached here")
		}
		rdb.Publish(context.Background(), tenantCacheInvalidationChannel, deleted)
		time.Sleep(50 * time.Millisecond)
	}
}

func TestInvalidateTenantCache_WithoutRedisStaysLocal(t *testing.T) {
	tenantCachePublisher.Store(nil)
	const id = "66666666-6666-6666-6666-666666666666"
	tenantLookupResults.store(id, true, time.Now())
	InvalidateTenantCache(id)
	if _, cached := tenantLookupResults.lookup(id, time.Now()); cached {
		t.Fatal("InvalidateTenantCache left the local lookup cached")
	}
}

// A suspended, deleted or re-hosted tenant must not keep resolving from its
// old host for the cache TTL; other tenants' hosts stay cached.
func TestInvalidateTenantCache_ForgetsTheTenantsHosts(t *testing.T) {
	tenantCachePublisher.Store(nil)
	const suspended, other = "77777777-7777-7777-7777-777777777777", "88888888-8888-8888-8888-888888888888"
	now := time.Now()
	hostTenantCache.Set(now, "shop.example.com\x00shop", map[string]any{"id": suspended, "host": "shop"})
	hostTenantCache.Set(now, "shop.custom.test", map[string]any{"id": suspended, "host": "shop.custom.test"})
	hostTenantCache.Set(now, "cafe.example.com\x00cafe", map[string]any{"id": other, "host": "cafe"})
	t.Cleanup(func() { forgetTenantHosts(other) })

	InvalidateTenantCache(suspended)

	for _, key := range []string{"shop.example.com\x00shop", "shop.custom.test"} {
		if _, ok := hostTenantCache.Get(time.Now(), key); ok {
			t.Fatalf("host %q still resolves to the invalidated tenant", key)
		}
	}
	if _, ok := hostTenantCache.Get(time.Now(), "cafe.example.com\x00cafe"); !ok {
		t.Fatal("another tenant's host was dropped")
	}
}
