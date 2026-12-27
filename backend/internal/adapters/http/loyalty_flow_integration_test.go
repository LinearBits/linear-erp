//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltyservice "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestLoyaltyHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("redeemReward charges points and persists the redemption", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedLoyaltyFixtures(ctx, t, db, tenantID, companyID)
		rewardID := uuid.NewString()
		if _, err := db.Exec(ctx, `
			INSERT INTO loyalty_rewards (id, tenant_id, company_id, name, status, points_cost)
			VALUES ($1, $2, $3, 'Points reward', 'available', 25)`, rewardID, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = db.Exec(context.Background(), `DELETE FROM loyalty_ledgers WHERE reference_type = 'LOYALTY_REWARD' AND reference_id = $1`, rewardID)
			_, _ = db.Exec(context.Background(), `DELETE FROM loyalty_rewards WHERE id = $1`, rewardID)
		})

		entityRepo := repository.NewPostgresEntityRepository(db)
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
			Config: testutil.Config(), TxMgr: postgres.NewTxManager(db),
		})
		loyaltyDomain := loyaltyservice.NewDomain(deps)
		points := loyaltyservice.NewService(deps, loyaltyrepo.NewPostgresRepository(db, nil))

		registry := functions.NewRegistry()
		loyaltyservice.RegisterFunctions(registry, loyaltyDomain, points)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-loyalty-user", "tenant_admin")(fh.Routes())

		// Points move only through the loyalty service (sale earn, redemption);
		// there is no lifecycle function that awards a ledger row.
		awardReq := httptest.NewRequest(http.MethodPost, "/awardPoints", bytes.NewReader([]byte(`{}`)))
		awardReq.Header.Set("Content-Type", "application/json")
		awardRec := httptest.NewRecorder()
		handler.ServeHTTP(awardRec, awardReq)
		if awardRec.Code < http.StatusBadRequest {
			t.Fatalf("awardPoints status=%d, want a refusal (function removed)", awardRec.Code)
		}

		redeemBody, _ := json.Marshal(map[string]any{"id": rewardID, "customer_id": testutil.LoyaltyCustomerID})
		redeem := func() *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, "/redeemReward", bytes.NewReader(redeemBody))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec
		}
		redeemRec := redeem()
		if redeemRec.Code != http.StatusOK {
			t.Fatalf("redeemReward status=%d body=%s", redeemRec.Code, redeemRec.Body.String())
		}

		var redeemResp map[string]any
		if err := json.Unmarshal(redeemRec.Body.Bytes(), &redeemResp); err != nil {
			t.Fatalf("decode redeem response: %v", err)
		}
		redeemed, ok := redeemResp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in redeem response, got %#v", redeemResp)
		}
		if redeemed["status"] != "redeemed" {
			t.Fatalf("expected status redeemed, got %#v", redeemed["status"])
		}
		if redeemed["redeemed_at"] == nil {
			t.Fatal("expected redeemed_at to be set")
		}

		var rewardStatus string
		var rewardRedeemed bool
		if err := db.QueryRow(ctx, `
			SELECT status, redeemed_at IS NOT NULL
			FROM loyalty_rewards WHERE id = $1`, rewardID).
			Scan(&rewardStatus, &rewardRedeemed); err != nil {
			t.Fatalf("fetch persisted loyalty reward: %v", err)
		}
		if rewardStatus != "redeemed" || !rewardRedeemed {
			t.Fatalf("persisted reward = (%s,%t)", rewardStatus, rewardRedeemed)
		}
		if replay := redeem(); replay.Code < http.StatusBadRequest {
			t.Fatalf("redeemed reward accepted a replay: %d %s", replay.Code, replay.Body.String())
		}
		var balance, deducted float64
		if err := db.QueryRow(ctx, `
			SELECT total_points FROM loyalty_accounts WHERE id = $1`, testutil.LoyaltyAccountID).Scan(&balance); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `
			SELECT COALESCE(SUM(points), 0) FROM loyalty_ledgers
			WHERE reference_type = 'LOYALTY_REWARD' AND reference_id = $1 AND customer_id = $2`,
			rewardID, testutil.LoyaltyCustomerID,
		).Scan(&deducted); err != nil {
			t.Fatal(err)
		}
		if balance != 75 || deducted != -25 {
			t.Fatalf("redeemed reward left %v points and a ledger total of %v", balance, deducted)
		}

		var outstanding float64
		if err := db.QueryRow(ctx, `
			SELECT SUM(total_points)::float8 FROM loyalty_accounts
			WHERE tenant_id = $1 AND company_id = $2 AND status = 'active' AND NOT archived`,
			tenantID, companyID).Scan(&outstanding); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/getLoyaltyPointsOutstanding", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var answer struct {
			Data struct{ Points float64 }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || rec.Code != http.StatusOK || answer.Data.Points != outstanding {
			t.Fatalf("points outstanding = %d %s, want %v", rec.Code, rec.Body.String(), outstanding)
		}
	})
}
