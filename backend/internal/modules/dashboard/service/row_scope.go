package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// rowScope is what the caller's row data scope adds for entity beyond the
// company (created_by for "own records" roles, the customer for portal
// callers), resolved exactly as the entity list and export resolve it. nil
// means the caller sees every company row: company-scope roles, admins, and
// background contexts with no user.
func rowScope(ctx context.Context, auth plugincaps.AuthorizationPort, entity, companyID string) map[string]any {
	var extra map[string]any
	for k, v := range auth.ApplyDataScopeToFilters(ctx, entity, map[string]any{}) {
		if k == "company_id" && v == companyID {
			continue
		}
		if extra == nil {
			extra = map[string]any{}
		}
		extra[k] = v
	}
	return extra
}

// noRowsID matches no row: an "own records" caller who cannot be identified
// sees nothing.
const noRowsID = "00000000-0000-0000-0000-000000000000"

// saleRowScope is the caller's row scope for sales. Sale is deliberately not
// a data-scope entity (that would also hide other cashiers' sales from POS
// history and block returns of them), so rowScope leaves an "own records"
// role company-wide; its dashboard figures are narrowed here to the sales it
// rang up (checkout stamps created_by with the user).
func saleRowScope(ctx context.Context, auth plugincaps.AuthorizationPort, companyID string) map[string]any {
	if scope := rowScope(ctx, auth, "Sale", companyID); scope != nil {
		return scope
	}
	if plugincaps.DataScopeType(ctx, auth) != "own" {
		return nil
	}
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if userID == "" {
		userID = noRowsID
	}
	return map[string]any{"created_by": userID}
}

// withRowScope returns filters narrowed by scope; filters itself when scope is
// empty.
func withRowScope(filters, scope map[string]any) map[string]any {
	if len(scope) == 0 {
		return filters
	}
	out := maps.CloneAny(filters)
	for k, v := range scope {
		out[k] = v
	}
	return out
}

// sqlRowScope converts scope to repository predicates. ok is false when a
// value is not a plain string, so the caller must not use the raw-SQL path.
func sqlRowScope(scope map[string]any) (dashboardrepo.RowScope, bool) {
	if len(scope) == 0 {
		return nil, true
	}
	out := make(dashboardrepo.RowScope, len(scope))
	for k, v := range scope {
		s, isString := v.(string)
		if !isString {
			return nil, false
		}
		out[k] = s
	}
	return out, true
}

// scopeKey fingerprints row scopes for singleflight keys, so a narrowed
// caller never shares a flight with the company-wide figure or another user.
func scopeKey(scopes ...map[string]any) string {
	var parts []string
	for i, scope := range scopes {
		for k, v := range scope {
			parts = append(parts, fmt.Sprintf("%d.%s=%v", i, k, v))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	return ":scope:" + strings.Join(parts, ",")
}

// canView reports whether the caller may read resource. The dashboard's own
// grant (dashboard:view) opens the page; each figure on it still needs the
// grant of what it shows, so a stock clerk's or a help-centre author's
// dashboard does not disclose the shop's takings.
func canView(ctx context.Context, auth plugincaps.AuthorizationPort, resource string) bool {
	return auth == nil || auth.CheckPermission(ctx, resource, plugincaps.ActionView) == nil
}

// requireSalesView refuses sales figures to a caller who may not view sales.
func requireSalesView(ctx context.Context, auth plugincaps.AuthorizationPort) error {
	if canView(ctx, auth, "sale") {
		return nil
	}
	return apperr.Forbidden("sales figures need permission to view sales")
}
