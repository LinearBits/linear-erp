package http

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// otherServer returns the bus of a second server; this one shares its
// invalidations with it.
func otherServer(t *testing.T) *cluster.Bus {
	t.Helper()
	mr := miniredis.RunT(t)
	run := func(share func(*cluster.Bus)) *cluster.Bus {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		bus := cluster.New(rdb, nil)
		share(bus)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); bus.Run(ctx) }()
		t.Cleanup(func() { cancel(); <-done; _ = rdb.Close() })
		return bus
	}
	t.Cleanup(func() {
		serverBus.Store(nil)
		platformauth.SetUserSignOutBroadcaster(nil)
		platformauth.SetRBACInvalidationPublisher(nil)
		plugincaps.SetTaxCacheBroadcaster(nil)
	})
	joined := make(chan struct{}, 4)
	other := run(func(bus *cluster.Bus) { bus.OnJoin(func() { joined <- struct{}{} }) })
	run(func(bus *cluster.Bus) { ShareInvalidations(bus) })
	select {
	case <-joined:
	case <-time.After(5 * time.Second):
		t.Fatal("the servers do not see each other")
	}
	return other
}

// A workspace suspended, a role changed or an account closed on one server must
// count on the others too, not only after their caches run out.
func TestInvalidationsReachTheOtherServers(t *testing.T) {
	mr := miniredis.RunT(t)
	heard := make(chan string, 10)
	client := func() *redis.Client {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		return rdb
	}
	other, here := cluster.New(client(), nil), cluster.New(client(), nil)
	for _, channel := range []string{tenantCacheChannel, rbacCacheChannel, userSignOutChannel, taxCacheChannel} {
		other.HandleText(channel, func(text string) { heard <- channel + " " + text })
	}
	joined := make(chan struct{}, 4)
	other.OnJoin(func() { joined <- struct{}{} })
	ShareInvalidations(here)
	t.Cleanup(func() {
		serverBus.Store(nil)
		platformauth.SetUserSignOutBroadcaster(nil)
		platformauth.SetRBACInvalidationPublisher(nil)
		plugincaps.SetTaxCacheBroadcaster(nil)
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go other.Run(ctx)
	go here.Run(ctx)
	<-joined

	InvalidateTenantCache("t-1")
	platformauth.PublishRBACPolicyInvalidation(ctx, "role-1")
	platformauth.PublishRBACPolicyInvalidation(ctx, "")
	platformauth.SignOutUserEverywhere("u-1")
	plugincaps.BroadcastTaxCacheInvalidation("t-1")
	for _, want := range []string{
		tenantCacheChannel + " t-1", rbacCacheChannel + " role-1", rbacCacheChannel + " *", userSignOutChannel + " u-1", taxCacheChannel + " t-1",
	} {
		select {
		case got := <-heard:
			if got != want {
				t.Fatalf("heard %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the other server never heard %q", want)
		}
	}
}

func TestAnotherServersInvalidationsApplyHere(t *testing.T) {
	other := otherServer(t)
	const deleted = "55555555-5555-5555-5555-555555555555"
	now := time.Now()
	tenantLookupResults.store(deleted, true, now)
	t.Cleanup(func() { tenantLookupResults.delete(deleted) })
	hostTenantCache.Set(now, "gone.example.com\x00gone", map[string]any{"id": deleted})
	access := companyAccessKey{userID: "u-1", tenantID: "t-1", companyID: "c-1"}
	companyAccessDecisionCache.Set(now, access, true)

	var taxForgotten, roles []string
	plugincaps.RegisterTaxCacheInvalidator(func(tenantID string) { taxForgotten = append(taxForgotten, tenantID) })
	stop := platformauth.AddRBACInvalidationListener(func(_ context.Context, roleID string) { roles = append(roles, roleID) })
	t.Cleanup(func() { stop(); plugincaps.RegisterTaxCacheInvalidator(nil) })
	disconnected := make(chan string, 1)
	platformauth.SetWSDisconnectUser(func(userID string) { disconnected <- userID })
	t.Cleanup(func() { platformauth.SetWSDisconnectUser(nil) })

	other.Tell(taxCacheChannel, "t-1")
	other.Tell(rbacCacheChannel, everyRole)
	other.Tell(tenantCacheChannel, deleted)
	other.Tell(userSignOutChannel, "u-1") // the last one: everything before it was applied
	select {
	case userID := <-disconnected:
		if userID != "u-1" {
			t.Fatalf("disconnected %q", userID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a sign-out on another server closed nothing here")
	}
	if _, cached := tenantLookupResults.lookup(deleted, now); cached {
		t.Fatal("a workspace deleted on another server is still found here")
	}
	if _, cached := hostTenantCache.Get(now, "gone.example.com\x00gone"); cached {
		t.Fatal("its host is still found here")
	}
	if _, cached := companyAccessDecisionCache.Get(now, access); cached {
		t.Fatal("a removed membership still opens the company here")
	}
	if len(taxForgotten) != 1 || len(roles) != 1 || roles[0] != "" {
		t.Fatalf("tax=%v roles=%v", taxForgotten, roles)
	}
}

// Something another server said may have been about anything kept here.
func TestAGapForgetsEverythingKept(t *testing.T) {
	other := otherServer(t)
	const suspended = "99999999-9999-9999-9999-999999999999"
	now := time.Now()
	subscriptionEndedCache.Set(now, suspended, false)
	tenantLookupResults.store(suspended, true, now)
	taxForgotten := make(chan string, 1)
	plugincaps.RegisterTaxCacheInvalidator(func(tenantID string) { taxForgotten <- tenantID })
	t.Cleanup(func() { plugincaps.RegisterTaxCacheInvalidator(nil) })

	other.Tell("hello", "missed")
	select {
	case tenantID := <-taxForgotten:
		if tenantID != "" {
			t.Fatalf("only the tax rules of %q were read again", tenantID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the till goes on with tax rules that may have changed")
	}
	if _, cached := subscriptionEndedCache.Get(now, suspended); cached {
		t.Fatal("a workspace that may have been suspended can still write")
	}
	if _, cached := tenantLookupResults.lookup(suspended, now); cached {
		t.Fatal("a workspace that may have been deleted is still found")
	}
}

// Role assignments publish without a role: the server that made the change must
// stop letting the person in as well.
func TestARemovedMembershipCountsAtOnceHere(t *testing.T) {
	otherServer(t)
	access := companyAccessKey{userID: "u-2", tenantID: "t-1", companyID: "c-1"}
	companyAccessDecisionCache.Set(time.Now(), access, true)
	platformauth.PublishRBACPolicyInvalidation(context.Background(), "")
	if _, cached := companyAccessDecisionCache.Get(time.Now(), access); cached {
		t.Fatal("the company still opens until the cache runs out")
	}
}

func TestInvalidateTenantCache_WithoutAnotherServer(t *testing.T) {
	serverBus.Store(nil)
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
	serverBus.Store(nil)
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
