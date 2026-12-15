package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRegisterFunctions_listWebhooks(t *testing.T) {
	reg := functions.NewRegistry()
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, events.NewBus()))
	RegisterFunctions(reg, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	raw, _ := json.Marshal(map[string]any{"tenant_id": "t1", "company_id": "c1"})
	out, err := reg.Dispatch(ctx, "listWebhooks", raw)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	res, ok := out.(types.WebhookListResponse)
	if !ok {
		t.Fatalf("unexpected type: %T", out)
	}
	if res.Items == nil {
		t.Fatal("expected non-nil items slice")
	}
}

func TestRegisterFunctions_allManifestFunctionsRegistered(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, NewService(webhookTestDeps(&stubWebhookRepo{}, events.NewBus())))
	for _, fn := range []string{
		"registerWebhook", "listWebhooks", "updateWebhook", "deleteWebhook",
		"getWebhookLogs", "listDeadLetterLogs", "retryDeadLetter", "sendTestWebhook",
	} {
		if !reg.Has(fn) {
			t.Fatalf("function %q not registered", fn)
		}
	}
}
