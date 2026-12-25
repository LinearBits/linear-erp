package testutil

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SeedFlowAPIKeyUser inserts a workspace_members row so company_api_keys.created_by FK succeeds.
func SeedFlowAPIKeyUser(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status)
		VALUES ($1, $2, 'flow-apikey@example.com', 'x', 'Flow API Key User', 'active')
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			email = EXCLUDED.email,
			full_name = EXCLUDED.full_name,
			status = 'active',
			deleted_at = NULL`,
		FlowAPIKeyUserID, tenantID)
	require.NoError(tb, err, "insert flow api key user")
}

// SeedMinimalWorkflowFixture inserts an enabled manual workflow with an empty graph.
func SeedMinimalWorkflowFixture(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO workflows
			(id, tenant_id, company_id, name, description, trigger, runtime, enabled, data,
			 created_at, updated_at, kind, created_by)
		VALUES ($1, $2, $3, 'Flow Engine Workflow', '', 'manual', '', true,
			'{"nodes":[],"edges":[]}'::jsonb, NOW(), NOW(), 'automation', $4)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			name = EXCLUDED.name,
			trigger = EXCLUDED.trigger,
			enabled = true,
			data = EXCLUDED.data,
			deleted_at = NULL,
			created_by = EXCLUDED.created_by,
			updated_at = NOW()`,
		FlowWorkflowID, tenantID, companyID, FlowAPIKeyUserID)
	require.NoError(tb, err, "insert minimal workflow")
}

// NewIntegrationScopeMiddleware injects tenant scope for integration HTTP tests.
func NewIntegrationScopeMiddleware(tenantID, companyID, userID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := tenant.WithScope(r.Context(), tenant.Scope{
				TenantID:  tenantID,
				CompanyID: companyID,
				UserID:    userID,
				Role:      role,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
