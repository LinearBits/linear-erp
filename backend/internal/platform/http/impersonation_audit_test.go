package http

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type capturingImpersonationRepo struct {
	*testutil.MockEntityRepository
	lastCtx     context.Context
	lastEntity  string
	lastPayload map[string]any
}

func newCapturingImpersonationRepo() *capturingImpersonationRepo {
	return &capturingImpersonationRepo{MockEntityRepository: testutil.NewMockEntityRepository()}
}

func (r *capturingImpersonationRepo) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	r.lastCtx = ctx
	r.lastEntity = entity
	r.lastPayload = payload
	return r.MockEntityRepository.Create(ctx, entity, payload)
}

var _ entitystore.EntityRepository = (*capturingImpersonationRepo)(nil)

func TestImpersonationAuditContext_PreservesCorrelationAndAuditFields(t *testing.T) {
	ev := impersonationAuditEvent{
		adminID:        "admin-1",
		targetTenantID: "tenant-1",
		requestID:      "req-1",
		traceID:        "trace-1",
		traceState:     "state-1",
		requestPhase:   "middleware",
		ipAddress:      "127.0.0.1",
	}

	ctx := impersonationAuditContext(ev)

	if logging.RequestIDFromContext(ctx) != "req-1" || logging.TraceIDFromContext(ctx) != "trace-1" || logging.TraceStateFromContext(ctx) != "state-1" {
		t.Fatalf("correlation metadata not preserved")
	}
	if logging.RequestPhaseFromContext(ctx) != "middleware" {
		t.Fatalf("request phase = %q", logging.RequestPhaseFromContext(ctx))
	}
	if logging.TenantIDFromContext(ctx) != "tenant-1" || logging.UserIDFromContext(ctx) != "admin-1" {
		t.Fatalf("audit metadata not preserved: tenant=%q user=%q", logging.TenantIDFromContext(ctx), logging.UserIDFromContext(ctx))
	}
	if tenant.FromContext(ctx).TenantID != "tenant-1" {
		t.Fatalf("tenant scope not preserved: %q", tenant.FromContext(ctx).TenantID)
	}
	if audit.IPFromContext(ctx) != "127.0.0.1" {
		t.Fatalf("ip not preserved: %q", audit.IPFromContext(ctx))
	}
}

func TestImpersonationAuditWriter_Persist_UsesRebuiltContext(t *testing.T) {
	repo := newCapturingImpersonationRepo()
	w := &ImpersonationAuditWriter{repo: repo}
	ev := impersonationAuditEvent{
		adminID:        "admin-2",
		targetTenantID: "tenant-2",
		requestID:      "req-2",
		traceID:        "trace-2",
		traceState:     "state-2",
		requestPhase:   "handler",
		ipAddress:      "10.0.0.2",
	}

	w.persist(ev)

	if repo.lastCtx == nil {
		t.Fatal("expected persist to call repo.Create")
	}
	if repo.lastEntity != "AuditLog" {
		t.Fatalf("entity = %q, want AuditLog", repo.lastEntity)
	}
	if logging.RequestIDFromContext(repo.lastCtx) != "req-2" || logging.TraceIDFromContext(repo.lastCtx) != "trace-2" || logging.TraceStateFromContext(repo.lastCtx) != "state-2" {
		t.Fatalf("repo context lost correlation metadata")
	}
	if logging.RequestPhaseFromContext(repo.lastCtx) != "handler" {
		t.Fatalf("repo context request phase = %q", logging.RequestPhaseFromContext(repo.lastCtx))
	}
	if logging.TenantIDFromContext(repo.lastCtx) != "tenant-2" || logging.UserIDFromContext(repo.lastCtx) != "admin-2" {
		t.Fatalf("repo context audit metadata = tenant:%q user:%q", logging.TenantIDFromContext(repo.lastCtx), logging.UserIDFromContext(repo.lastCtx))
	}
	if tenant.FromContext(repo.lastCtx).TenantID != "tenant-2" {
		t.Fatalf("repo context tenant scope = %q", tenant.FromContext(repo.lastCtx).TenantID)
	}
	if audit.IPFromContext(repo.lastCtx) != "10.0.0.2" {
		t.Fatalf("repo context ip = %q", audit.IPFromContext(repo.lastCtx))
	}
	if got := repo.lastPayload["tenant_id"]; got != "tenant-2" {
		t.Fatalf("payload tenant_id = %v", got)
	}
}

func TestImpersonationAuditWriter_WriteAfterShutdownPersistsDirectly(t *testing.T) {
	repo := newCapturingImpersonationRepo()
	w := NewImpersonationAuditWriter(repo)
	if err := w.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	w.WriteAsync(context.Background(), "admin-1", "platform_admin", "tenant-1", "/x", "GET")
	if repo.lastEntity != "AuditLog" || repo.lastPayload["actor_id"] != "admin-1" {
		t.Fatalf("late event not written synchronously: entity=%q payload=%v", repo.lastEntity, repo.lastPayload)
	}
}
