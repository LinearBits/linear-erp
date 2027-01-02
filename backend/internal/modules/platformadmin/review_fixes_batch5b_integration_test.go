//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	postgres "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type spyPlatformAuditWriter struct {
	audit.NullWriter
	scopes  []tenant.Scope
	actions []string
	targets []string
}

func (s *spyPlatformAuditWriter) Write(ctx context.Context, _, entityID, action string, _ map[string]any) {
	s.scopes = append(s.scopes, tenant.FromContext(ctx))
	s.actions = append(s.actions, action)
	s.targets = append(s.targets, entityID)
}

func TestPlatformSetTenantActive_AuditsUnderTargetTenantScope(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Audit Scope Co')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	spy := &spyPlatformAuditWriter{}
	reg := functions.NewRegistry()
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	cfg := config.Config{WorkspaceDeletionGraceDays: 30, WorkspaceExportKeepDays: 7, FileUploadDir: t.TempDir()}
	RegisterFunctions(reg, pool, spy, nil, workspacedata.New(cfg, pool, postgres.NewTxManager(pool)))

	operator := tenant.WithScope(ctx, tenant.Scope{UserID: "op-audit-1", Role: "platform_admin"})
	raw, _ := json.Marshal(map[string]any{"tenant_id": tenantID, "active": false})
	if _, err := reg.Dispatch(operator, "platformSetTenantActive", raw); err != nil {
		t.Fatalf("platformSetTenantActive: %v", err)
	}
	if len(spy.scopes) != 1 || spy.actions[0] != "tenant_suspended" || spy.targets[0] != tenantID {
		t.Fatalf("unexpected audit writes: actions=%v targets=%v", spy.actions, spy.targets)
	}
	if spy.scopes[0].TenantID != tenantID || spy.scopes[0].UserID != "op-audit-1" {
		t.Fatalf("audit scope = %+v, want TenantID=%s UserID=op-audit-1", spy.scopes[0], tenantID)
	}
}
