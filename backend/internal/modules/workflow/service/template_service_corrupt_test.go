package service

import (
	"encoding/json"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestPlatformWorkflowToCanvasTemplate_CorruptGraphStillReturnsTemplate(t *testing.T) {
	pt := wftypes.PlatformWorkflowTemplate{
		ID:   "tpl-corrupt",
		Name: "Corrupt",
		Data: json.RawMessage(`not-valid-json`),
	}
	got := platformWorkflowToCanvasTemplate(pt)
	if got.ID != "platform-wf:tpl-corrupt" {
		t.Fatalf("expected template id preserved, got %q", got.ID)
	}
	if len(got.Nodes) != 0 || len(got.Edges) != 0 {
		t.Fatalf("expected zero-value graph on corrupt data, got nodes=%d edges=%d", len(got.Nodes), len(got.Edges))
	}
}

func TestTenantWorkflowToCanvasTemplate_CorruptGraphStillReturnsTemplate(t *testing.T) {
	tt := wftypes.TenantWorkflowTemplate{
		PlatformWorkflowTemplate: wftypes.PlatformWorkflowTemplate{
			ID:        "tenant-tpl-corrupt",
			Name:      "Corrupt Tenant",
			Data:      json.RawMessage(`{broken`),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		TenantID: "t1",
	}
	got := tenantWorkflowToCanvasTemplate(tt)
	if got.ID != "tenant-wf:tenant-tpl-corrupt" {
		t.Fatalf("expected template id preserved, got %q", got.ID)
	}
}
