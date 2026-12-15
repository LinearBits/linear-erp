package audit

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type captureSink struct {
	item WorkItem
	ok   bool
}

func (s *captureSink) Submit(item WorkItem) bool {
	s.item = item
	return s.ok
}

func (s *captureSink) Stats() Stats { return Stats{} }

func TestNewWriterWithSink_SubmitsPreparedAuditWork(t *testing.T) {
	sink := &captureSink{ok: true}
	writer := NewWriterWithSink(sink)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
	})
	ctx = logging.WithRequestID(ctx, "req-1")

	writer.Write(ctx, "Product", "prod-1", "create", map[string]any{"name": "Phone"})

	if sink.item.TenantID != "tenant-1" {
		t.Fatalf("tenant_id=%q", sink.item.TenantID)
	}
	if sink.item.CompanyID != "company-1" {
		t.Fatalf("company_id=%q", sink.item.CompanyID)
	}
	if sink.item.UserID != "user-1" {
		t.Fatalf("user_id=%q", sink.item.UserID)
	}
	if sink.item.RequestID != "req-1" {
		t.Fatalf("request_id=%q", sink.item.RequestID)
	}
	if got, _ := sink.item.Payload["entity_type"].(string); got != "Product" {
		t.Fatalf("entity_type=%q", got)
	}
}
