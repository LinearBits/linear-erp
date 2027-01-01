package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	platformcache "github.com/LinearBits/linear-erp/internal/platform/cache"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TenantSubscription is what the subscription gate reads of a tenant.
type TenantSubscription struct {
	Status string
	// System marks the platform's own tenant, which no subscription governs.
	System bool
}

// TenantSubscriptionLookup reads a live tenant's subscription; found is false
// when no live tenant has that id.
type TenantSubscriptionLookup func(ctx context.Context, tenantID string) (sub TenantSubscription, found bool, err error)

// SubscriptionEnded reports a tenants.subscription_status that ends the
// workspace's paid use: suspended, cancelled (either spelling) or expired.
// No grace applies on top: Stripe reports canceled only once the paid period
// is over, and the schema defines no grace window. Every other value — active,
// trialing or trial, past_due (Stripe still retrying), unpaid, paused,
// incomplete, none at all — leaves the workspace as it is.
func SubscriptionEnded(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "suspended", "cancelled", "canceled", "expired", "incomplete_expired":
		return true
	}
	return false
}

const (
	subscriptionCacheTTL        = 30 * time.Second
	subscriptionCacheMaxEntries = 50_000
)

// subscriptionEndedCache holds, per tenant, whether its subscription has
// ended. A renewal takes effect within the TTL; InvalidateTenantCache drops
// the entry at once.
var subscriptionEndedCache = platformcache.NewLocalTTLCache[string, bool](subscriptionCacheTTL, subscriptionCacheMaxEntries)

func forgetTenantSubscription(tenantID string) {
	tenantID = strings.TrimSpace(tenantID)
	subscriptionEndedCache.RemoveWhere(func(k string) bool { return k == tenantID })
}

// ErrSubscriptionEnded refuses a change in a workspace whose subscription has
// ended. Reading, exporting, signing in and out, and billing stay open.
var ErrSubscriptionEnded = apperr.ForbiddenWithCode(apperr.ErrCodeSubscriptionInactive,
	"this workspace's subscription has ended, so it is read-only; renew it under Billing to make changes")

// SubscriptionWriteGate makes a workspace whose subscription has ended
// read-only: its members and API keys can read, export, sign in and out and
// renew under Billing, but every other write is refused. The platform's own
// tenant and platform operators are never held. isReadOnlyFunction names the
// /functions/{fn} calls that only read.
func SubscriptionWriteGate(lookup TenantSubscriptionLookup, isReadOnlyFunction func(fn string) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if lookup == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			tenantID := strings.TrimSpace(scope.TenantID)
			if tenantID == "" || tenant.IsSystemTenant(tenantID) || scope.ImpersonatorID != "" || scope.IsPlatformSuperUser() || scope.IsSuperAdmin() || scope.PlatformOwner ||
				!subscriptionGatedWrite(r, isReadOnlyFunction) {
				next.ServeHTTP(w, r)
				return
			}
			ended, err := tenantSubscriptionEnded(r.Context(), lookup, tenantID)
			if err != nil {
				logging.InfraEvent(r.Context(), slog.LevelError, "http.subscription_gate.lookup_failed",
					logging.ErrorAttr(err), slog.String("tenant_id", tenantID))
				RespondError(w, r, apperr.ServiceUnavailable("could not check the workspace's subscription; try again"))
				return
			}
			if ended {
				logging.DomainEvent(r.Context(), "http.subscription_gate.write_refused",
					slog.String("tenant_id", tenantID),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
				)
				RespondError(w, r, ErrSubscriptionEnded)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func tenantSubscriptionEnded(ctx context.Context, lookup TenantSubscriptionLookup, tenantID string) (bool, error) {
	now := time.Now()
	if ended, ok := subscriptionEndedCache.Get(now, tenantID); ok {
		return ended, nil
	}
	sub, found, err := lookup(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID}), tenantID)
	if err != nil {
		return false, err
	}
	// A tenant that is gone is refused by the per-request account check.
	ended := found && !sub.System && SubscriptionEnded(sub.Status)
	subscriptionEndedCache.Set(now, tenantID, ended)
	return ended, nil
}

// subscriptionGatedWrite reports a request the subscription gate holds: a
// write that is not signing in or out, billing, an export, or a read sent as
// a POST (entity list/filter/search, a function registered WithReadOnly).
func subscriptionGatedWrite(r *http.Request, isReadOnlyFunction func(fn string) bool) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	path := strings.TrimSuffix(strings.ToLower(r.URL.Path), "/")
	path = strings.TrimPrefix(path, "/api/v1")
	for _, open := range []string{"/auth/", "/billing/", "/export/"} {
		if strings.HasPrefix(path+"/", open) {
			return false
		}
	}
	if fn, ok := strings.CutPrefix(r.URL.Path, "/api/v1/functions/"); ok {
		fn = strings.Trim(fn, "/")
		return isReadOnlyFunction == nil || !isReadOnlyFunction(fn)
	}
	if strings.HasPrefix(path, "/entities/") {
		for _, read := range []string{"/list", "/filter", "/search"} {
			if strings.HasSuffix(path, read) {
				return false
			}
		}
	}
	return true
}
