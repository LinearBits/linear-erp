//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	eventsservice "github.com/LinearBits/linear-erp/internal/modules/events/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEventsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("publish then cancel event lifecycle", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedEventFixture(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
		// A stored event transitions through the Event entity service with its row locked.
		crud.RegisterEntity("Event", "events", deps)
		eventsSvc := eventsservice.New(deps)

		registry := functions.NewRegistry()
		eventsservice.RegisterFunctions(registry, eventsSvc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-events-user", "tenant_admin")(fh.Routes())

		publishBody, _ := json.Marshal(map[string]any{"id": testutil.EventFixtureID})
		publishReq := httptest.NewRequest(http.MethodPost, "/publishEvent", bytes.NewReader(publishBody))
		publishReq.Header.Set("Content-Type", "application/json")
		publishRec := httptest.NewRecorder()
		handler.ServeHTTP(publishRec, publishReq)
		if publishRec.Code != http.StatusOK {
			t.Fatalf("publishEvent status=%d body=%s", publishRec.Code, publishRec.Body.String())
		}

		var publishResp map[string]any
		if err := json.Unmarshal(publishRec.Body.Bytes(), &publishResp); err != nil {
			t.Fatalf("decode publish response: %v", err)
		}
		published, ok := publishResp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in publish response, got %#v", publishResp)
		}
		if published["status"] != "published" {
			t.Fatalf("expected status published, got %#v", published["status"])
		}

		cancelBody, _ := json.Marshal(map[string]any{"id": published["id"], "reason": "Venue unavailable"})
		cancelReq := httptest.NewRequest(http.MethodPost, "/cancelEvent", bytes.NewReader(cancelBody))
		cancelReq.Header.Set("Content-Type", "application/json")
		cancelRec := httptest.NewRecorder()
		handler.ServeHTTP(cancelRec, cancelReq)
		if cancelRec.Code != http.StatusOK {
			t.Fatalf("cancelEvent status=%d body=%s", cancelRec.Code, cancelRec.Body.String())
		}

		var cancelResp map[string]any
		if err := json.Unmarshal(cancelRec.Body.Bytes(), &cancelResp); err != nil {
			t.Fatalf("decode cancel response: %v", err)
		}
		cancelled, ok := cancelResp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in cancel response, got %#v", cancelResp)
		}
		if cancelled["status"] != "cancelled" {
			t.Fatalf("expected status cancelled, got %#v", cancelled["status"])
		}
		if cancelled["cancel_reason"] != "Venue unavailable" {
			t.Fatalf("expected cancel reason, got %#v", cancelled["cancel_reason"])
		}

		var status, reason string
		if err := db.QueryRow(ctx, `SELECT status, cancel_reason FROM events WHERE id = $1`, testutil.EventFixtureID).Scan(&status, &reason); err != nil {
			t.Fatalf("fetch persisted event: %v", err)
		}
		if status != "cancelled" || reason != "Venue unavailable" {
			t.Fatalf("persisted event lifecycle = status %q reason %q", status, reason)
		}
	})

	t.Run("cancelEvent rejects completed event", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "events", "Event", map[string]any{
			"name": "Completed Summit", "starts_at": "2026-08-01T10:00:00Z", "status": "completed",
		}, func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
			eventsservice.RegisterFunctions(reg, eventsservice.New(deps))
		})
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/cancelEvent", map[string]any{"id": id, "reason": "Too late"}), "cancelEvent")
	})
}
