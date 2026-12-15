package app

import (
	"context"
	"log/slog"
	"testing"

	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type capturedAudit struct {
	platformaudit.NullWriter
	entries []platformaudit.Entry
}

func (c *capturedAudit) WriteEntry(_ context.Context, e platformaudit.Entry) {
	c.entries = append(c.entries, e)
}

// A break-glass read across tenants names no tenant; its audit row lands in
// the platform's own tenant, with the operator, the entity and the reason.
func TestBreakGlassAuditRecorderWritesUnscopedReads(t *testing.T) {
	w := &capturedAudit{}
	record := breakGlassAuditRecorder(w)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "ops-1", Role: "platform_admin", CompanyID: "stale-company"})
	ctx = breakglass.WithContext(ctx, true, "incident 42")
	record(ctx, "admin.unscoped_read", []slog.Attr{slog.String("entity", "Customer")})

	if len(w.entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(w.entries))
	}
	e := w.entries[0]
	if e.TenantID != tenant.SystemTenantID || e.CompanyID != "" {
		t.Fatalf("scope = %q/%q, want the system tenant and no company", e.TenantID, e.CompanyID)
	}
	if e.Action != "break_glass.admin.unscoped_read" || e.EntityType != "BreakGlass" || e.EntityID != "Customer" || e.UserID != "ops-1" {
		t.Fatalf("entry = %+v", e)
	}
	if e.Metadata["reason"] != "incident 42" {
		t.Fatalf("metadata = %+v, want the reason", e.Metadata)
	}
}

// An override inside a tenant (an approval decided by a platform admin) is
// recorded in that tenant, on the approval.
func TestBreakGlassAuditRecorderKeepsTheTenant(t *testing.T) {
	w := &capturedAudit{}
	record := breakGlassAuditRecorder(w)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "ops-1", TenantID: "t-1", CompanyID: "c-1"})
	ctx = breakglass.WithContext(ctx, true, "stuck purchase order")
	record(ctx, "approval.sod_bypass", []slog.Attr{slog.String("approval_id", "ap-9")})
	if len(w.entries) != 1 || w.entries[0].TenantID != "t-1" || w.entries[0].CompanyID != "c-1" || w.entries[0].EntityID != "ap-9" {
		t.Fatalf("entries = %+v", w.entries)
	}
}
