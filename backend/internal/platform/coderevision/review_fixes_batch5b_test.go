package coderevision

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type spyRevisionAuditWriter struct {
	audit.NullWriter
	scopes  []tenant.Scope
	actions []string
}

func (s *spyRevisionAuditWriter) Write(ctx context.Context, _, _, action string, _ map[string]any) {
	s.scopes = append(s.scopes, tenant.FromContext(ctx))
	s.actions = append(s.actions, action)
}

func TestAuditWriterStampsRevisionTenantAndCompanyWhenUnscoped(t *testing.T) {
	spy := &spyRevisionAuditWriter{}
	writer := NewAuditWriter(spy)
	rev := &Revision{
		ID:             "rev-1",
		TenantID:       "tenant-rev",
		CompanyID:      "co-rev",
		ResourceType:   ResourceWorkflow,
		ResourceID:     "wf-1",
		RevisionNumber: 2,
		Status:         StatusPendingApproval,
	}

	unscoped := context.Background()
	writer.LogSubmit(unscoped, rev)
	writer.LogApprove(unscoped, rev)
	writer.LogReject(unscoped, rev)
	writer.LogLiveRestoreRequest(unscoped, rev, "rev-0")

	if len(spy.scopes) != 4 {
		t.Fatalf("expected 4 audit calls, got %d", len(spy.scopes))
	}
	for i, s := range spy.scopes {
		if s.TenantID != "tenant-rev" || s.CompanyID != "co-rev" {
			t.Fatalf("call %d (%s): got scope %+v, want tenant-rev/co-rev", i, spy.actions[i], s)
		}
	}

	scoped := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-caller", CompanyID: "co-caller"})
	writer.LogSubmit(scoped, rev)
	if got := spy.scopes[4]; got.TenantID != "tenant-caller" || got.CompanyID != "co-caller" {
		t.Fatalf("existing tenant scope was overwritten: %+v", got)
	}
}
