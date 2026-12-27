//go:build integration

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestADeliveryThatArrivesLaterLeavesTheFailedList(t *testing.T) {
	ctx := t.Context()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "wh-dead-"+uuid.NewString()[:8]
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Webhook retry", "Webhook retry")
	entitywire.ManifestEntities([]pluginkit.Manifest{pluginkit.New("webhooks_retry_it").Title("Webhooks retry").
		EntityWithPolicy("webhook", "webhooks", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable).
		EntityWithPolicy("webhooklog", "webhook_logs", pluginkit.FlagStandardIsolation).Build()})
	hookID, logID := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		_, _ = admin.Exec(context.WithoutCancel(ctx), `DELETE FROM webhook_logs WHERE webhook_id = $1`, hookID)
		_, _ = admin.Exec(context.WithoutCancel(ctx), `DELETE FROM webhooks WHERE id = $1`, hookID)
	})
	if _, err := admin.Exec(ctx, `INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events, status)
		VALUES ($1, $2, $3, 'https://8.8.8.8/hook', $4, '["*"]', 'active')`, hookID, tenantID, companyID, testEncryptedSecret); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO webhook_logs
		(id, webhook_id, tenant_id, company_id, event, url, status_code, success, attempt, error_message, duration_ms, dead_letter, payload_snapshot)
		VALUES ($1, $2, $3, $4, 'sale.created', 'https://8.8.8.8/hook', 500, false, 5, 'It was down.', 1, true, '{"entity_id": "s-1"}')`,
		logID, hookID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}

	endpoint := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer endpoint.Close()
	svc := testDeliveryService(&stubWebhookRepo{}, endpoint)
	svc.crudPort = crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(testutil.OpenIntegrationRLSDBPool(t, ctx)))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-webhooks", Role: "tenant_admin"})
	failed := func() int {
		t.Helper()
		list, err := svc.ListDeadLetterLogs(scoped, types.ListDeadLetterLogsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return list.Total
	}
	if n := failed(); n != 1 {
		t.Fatalf("%d failed deliveries before the retry", n)
	}
	if sent, err := svc.RetryDeadLetter(scoped, types.RetryDeadLetterRequest{LogID: logID}); err != nil || !sent.Success {
		t.Fatalf("the retry: %+v %v", sent, err)
	}
	if n := failed(); n != 0 {
		t.Fatalf("%d failed deliveries after the retry arrived", n)
	}
}
