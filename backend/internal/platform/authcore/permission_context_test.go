package authcore

import (
	"context"
	"strings"
	"testing"

	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCheckPermission_AdminAllowed(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	if err := CheckPermission(ctx, "Product", ActionCreate); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPermission_CashierDeniedAdminAction(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	err := CheckPermission(ctx, "JournalEntry", ActionAdmin)
	if err == nil || !strings.Contains(err.Error(), "insufficient") {
		t.Fatalf("%v", err)
	}
}

func TestCheckPermission_NoRole(t *testing.T) {
	err := CheckPermission(context.Background(), "Product", ActionView)
	if err == nil || !strings.Contains(err.Error(), "unauthenticated") {
		t.Fatalf("%v", err)
	}
}

func TestCheckPermission_SilentProbeSkipsAudit(t *testing.T) {
	w := &countingAuditWriter{}
	SetPermissionAuditWriter(w)
	t.Cleanup(func() { SetPermissionAuditWriter(nil) })

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	if err := CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "pos", ActionAdmin); err == nil {
		t.Fatal("cashier must not hold pos:admin")
	}
	if w.writes != 0 {
		t.Fatalf("silent probe audited %d times", w.writes)
	}
	if err := CheckPermission(ctx, "pos", ActionAdmin); err == nil {
		t.Fatal("cashier must not hold pos:admin")
	}
	if w.writes != 1 {
		t.Fatalf("audited refusal want 1 got %d", w.writes)
	}
}

type countingAuditWriter struct {
	writes int
}

func (w *countingAuditWriter) WriteEntry(context.Context, platformaudit.Entry) {}
func (w *countingAuditWriter) Write(_ context.Context, _, _, _ string, _ map[string]any) {
	w.writes++
}
func (w *countingAuditWriter) WriteCreate(context.Context, string, string, map[string]any) {}
func (w *countingAuditWriter) WriteUpdate(context.Context, string, string, map[string]any, map[string]any) {
}
func (w *countingAuditWriter) WriteDelete(context.Context, string, string, map[string]any) {}
