//go:build integration

package app

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An unscoped break-glass read lands in audit_logs, in the platform's own
// tenant, with its reason, written as the server's RLS-bound role.
func TestBreakGlassReadIsWrittenToAuditLogs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	// The plugins declare the entities, AuditLog among them.
	if _, _, err := bootstrapPlugins(ctx, nil); err != nil {
		t.Fatal(err)
	}
	pool := platformaudit.NewWorkerPool(repository.NewPostgresEntityRepository(testutil.OpenIntegrationRLSDBPool(t, ctx)), 1, 8)
	pool.Start()
	writer := platformaudit.NewWriter(nil, pool)

	requestID := "bg-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM audit_logs WHERE request_id = $1`, requestID)
	})
	reqCtx := logging.WithRequestID(tenant.WithScope(ctx, tenant.Scope{UserID: uuid.NewString(), Role: "platform_admin"}), requestID)
	reqCtx = breakglass.WithContext(reqCtx, true, "incident 42: invoices missing")
	breakGlassAuditRecorder(writer)(reqCtx, "admin.unscoped_read", []slog.Attr{slog.String("entity", "Customer")})
	if err := pool.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	var tenantID, action, reason, entityID string
	err := admin.QueryRow(ctx, `
		SELECT tenant_id::text, action, metadata->>'reason', entity_id
		  FROM audit_logs WHERE request_id = $1`, requestID).Scan(&tenantID, &action, &reason, &entityID)
	if err != nil {
		t.Fatalf("no audit row for the break-glass read: %v", err)
	}
	if tenantID != tenant.SystemTenantID || action != "break_glass.admin.unscoped_read" ||
		reason != "incident 42: invoices missing" || entityID != "Customer" {
		t.Fatalf("row = %s %s %q %s", tenantID, action, reason, entityID)
	}
}
