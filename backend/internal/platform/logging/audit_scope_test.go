package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestWithAuditScope_setsContextKeys(t *testing.T) {
	ctx := WithAuditScope(context.Background(), "t-1", "c-1", "u-1")
	if TenantIDFromContext(ctx) != "t-1" || CompanyIDFromContext(ctx) != "c-1" || UserIDFromContext(ctx) != "u-1" {
		t.Fatalf("audit scope not stored on context")
	}
}

func TestWithAuditScope_emitsStructuredFields(t *testing.T) {
	var buf bytes.Buffer
	h := NewContextAttrsHandler(slog.NewJSONHandler(&buf, nil))
	ctx := WithAuditScope(context.Background(), "t-1", "c-1", "u-1")
	slog.New(h).LogAttrs(ctx, slog.LevelInfo, "background.work")
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["tenant_id"] != "t-1" || m["company_id"] != "c-1" || m["user_id"] != "u-1" {
		t.Fatalf("expected audit fields in log record, got %#v", m)
	}
}

func TestPropagateAuditScope_copiesFromParent(t *testing.T) {
	parent := WithAuditScope(context.Background(), "t-2", "c-2", "u-2")
	child := PropagateAuditScope(WithOperation(context.Background(), "jobs", "outbox-poller"), parent)
	if TenantIDFromContext(child) != "t-2" {
		t.Fatalf("expected tenant propagated, got %q", TenantIDFromContext(child))
	}
}

func TestDetachedOperationContext_preservesCorrelationAndAuditFields(t *testing.T) {
	parent := WithAuditScope(context.Background(), "t-3", "c-3", "u-3")
	parent = WithRequestID(parent, "req-3")
	parent = WithTraceID(parent, "trace-3")
	parent = WithTraceState(parent, "state-3")
	parent = WithRequestPhase(parent, "handler")
	parent = WithImpersonator(parent, "imp-3", "platform_admin")

	detached := DetachedOperationContext(parent, "jobs", "send-email")

	if ModuleFromContext(detached) != "jobs" || OperationFromContext(detached) != "send-email" {
		t.Fatalf("operation metadata not preserved: module=%q operation=%q", ModuleFromContext(detached), OperationFromContext(detached))
	}
	if TenantIDFromContext(detached) != "t-3" || CompanyIDFromContext(detached) != "c-3" || UserIDFromContext(detached) != "u-3" {
		t.Fatalf("audit scope not propagated: tenant=%q company=%q user=%q", TenantIDFromContext(detached), CompanyIDFromContext(detached), UserIDFromContext(detached))
	}
	if RequestIDFromContext(detached) != "req-3" || TraceIDFromContext(detached) != "trace-3" || TraceStateFromContext(detached) != "state-3" {
		t.Fatalf("correlation ids not propagated: request=%q trace=%q state=%q", RequestIDFromContext(detached), TraceIDFromContext(detached), TraceStateFromContext(detached))
	}
	if RequestPhaseFromContext(detached) != "handler" {
		t.Fatalf("request phase not propagated: %q", RequestPhaseFromContext(detached))
	}
	if ImpersonatorIDFromContext(detached) != "imp-3" || ImpersonatorRoleFromContext(detached) != "platform_admin" {
		t.Fatalf("impersonation metadata not propagated: id=%q role=%q", ImpersonatorIDFromContext(detached), ImpersonatorRoleFromContext(detached))
	}
}
