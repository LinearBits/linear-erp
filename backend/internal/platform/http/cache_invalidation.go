package http

import (
	"context"
	"strings"
	"sync/atomic"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

const (
	tenantCacheChannel = "tenant.forget"
	rbacCacheChannel   = "rbac.forget"
	userSignOutChannel = "user.signout"
	taxCacheChannel    = "tax.forget"
	securityChannel    = "tenant.security.forget"

	everyRole = "*"
)

// serverBus carries what this process forgets to the other server processes;
// nil keeps it here.
var serverBus atomic.Pointer[cluster.Bus]

// ShareInvalidations makes a change to a workspace, a role, an account or a
// tax rule count on every server process, not only on the one that made it.
// Call it before bus.Run.
func ShareInvalidations(bus *cluster.Bus) {
	serverBus.Store(bus)
	bus.HandleText(tenantCacheChannel, forgetTenantLocally)
	bus.HandleText(userSignOutChannel, platformauth.SignOutUserLocally)
	bus.HandleText(taxCacheChannel, plugincaps.InvalidateGlobalTaxCache)
	bus.HandleText(rbacCacheChannel, func(roleID string) {
		if roleID == everyRole {
			roleID = ""
		}
		forgetCompanyAccess(roleID)
		platformauth.ApplyRBACInvalidation(context.Background(), roleID)
	})
	bus.OnGap(func() {
		forgetCompanyAccess("")
		platformauth.ApplyRBACInvalidation(context.Background(), "")
		platformauth.ForgetEveryUserStatus()
		plugincaps.ForgetEveryTaxCache()
		subscriptionEndedCache.RemoveWhere(func(string) bool { return true })
		tenantLookupResults.clear()
		hostTenantCache.RemoveWhereValue(func(map[string]any) bool { return true })
	})

	platformauth.SetUserSignOutBroadcaster(func(userID string) { bus.Tell(userSignOutChannel, userID) })
	plugincaps.SetTaxCacheBroadcaster(func(tenantID string) { bus.Tell(taxCacheChannel, tenantID) })
	platformauth.SetRBACInvalidationPublisher(func(_ context.Context, roleID string) {
		forgetCompanyAccess(roleID)
		if roleID == "" {
			roleID = everyRole
		}
		bus.Tell(rbacCacheChannel, roleID)
	})
}

// ShareTenantSecurity makes a change to a workspace's allowlist or sign-in rules
// count on every server process at once.
func ShareTenantSecurity(bus *cluster.Bus, store *erpsecurity.Store) {
	if store == nil {
		return
	}
	bus.HandleText(securityChannel, store.InvalidateCache)
	bus.OnGap(store.InvalidateAll)
	store.OnChange(func(tenantID string) { bus.Tell(securityChannel, tenantID) })
}

// forgetCompanyAccess follows a change to role assignments, which names no
// role: a removed membership must stop granting company access right away, not
// after the cache TTL.
func forgetCompanyAccess(roleID string) {
	if roleID == "" {
		clearCompanyAccessCache()
	}
}

// InvalidateTenantCache drops a tenant's cached lookup, the hosts resolved to
// it and its user-status decisions on every server process so the next request
// re-queries the database. Call when a tenant is deleted, suspended,
// reactivated or renamed, or its host changes.
func InvalidateTenantCache(tenantID string) {
	forgetTenantLocally(tenantID)
	if tenantID != "" {
		serverBus.Load().Tell(tenantCacheChannel, tenantID)
	}
}

func forgetTenantLocally(tenantID string) {
	tenantLookupResults.delete(tenantID)
	forgetTenantSubscription(tenantID)
	forgetTenantHosts(tenantID)
	platformauth.ForgetTenantUserStatus(tenantID)
	platformauth.DisconnectTenantWS(tenantID)
}

func forgetTenantHosts(tenantID string) {
	tenantID = tenant.SanitizeID(tenantID)
	if tenantID == "" {
		return
	}
	hostTenantCache.RemoveWhereValue(func(t map[string]any) bool {
		id, _ := t["id"].(string)
		return strings.EqualFold(tenant.SanitizeID(id), tenantID)
	})
}
