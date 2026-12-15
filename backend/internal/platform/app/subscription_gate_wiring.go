package app

import (
	"context"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// subscriptionWriteGate makes a workspace whose subscription has ended
// read-only on the authenticated API (platformhttp.SubscriptionWriteGate).
func subscriptionWriteGate(queries *dbgen.Queries, functions *adaptershttp.FunctionHandler) platformhttp.Middleware {
	directory := repository.NewTenantDirectory(queries)
	if directory == nil {
		return nil
	}
	lookup := func(ctx context.Context, tenantID string) (platformhttp.TenantSubscription, bool, error) {
		status, system, found, err := directory.TenantSubscription(ctx, tenantID)
		return platformhttp.TenantSubscription{Status: status, System: system}, found, err
	}
	readOnly := func(fn string) bool { return functions != nil && functions.IsReadOnly(fn) }
	return platformhttp.SubscriptionWriteGate(lookup, readOnly)
}
