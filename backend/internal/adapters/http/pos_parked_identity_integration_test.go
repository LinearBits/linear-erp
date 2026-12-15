//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPOSParkedIdentityLifecycleHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, registerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Parked Cart Tenant", "Parked Cart Company")
	if _, err := db.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1,$2,$3,'Till')`, registerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"parked_orders", "registers"} {
			_, _ = db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id=$1`, tenantID)
		}
	})
	h := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)), typedrepo.NewTxManager(db), nil, outbox.NewPostgresOutbox(db), testPlatformAuthPort{}).Routes()
	scope := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "parked-cart-user", Role: "admin"}
	request := func(method, path string, body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		c := platformhttp.WithClaimsForTest(tenant.WithScope(ctx, scope), &platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r.WithContext(c))
		return rec
	}
	for _, finalStatus := range []string{"retrieved", "voided"} {
		t.Run(finalStatus, func(t *testing.T) {
			id := "cart-" + uuid.NewString()
			input := map[string]any{"id": id, "register_id": registerID, "status": "parked", "total": 10, "cart": []any{map[string]any{"productId": "product", "quantity": 1}}}
			created := request(http.MethodPost, "/ParkedOrder", input)
			if created.Code != http.StatusCreated && created.Code != http.StatusOK {
				t.Fatalf("create: %d %s", created.Code, created.Body.String())
			}
			var before time.Time
			if err := db.QueryRow(ctx, `SELECT updated_at FROM parked_orders WHERE id=$1`, id).Scan(&before); err != nil {
				t.Fatal(err)
			}
			invalid := request(http.MethodPut, "/ParkedOrder/"+id, map[string]any{"status": "recalled"})
			if invalid.Code < 400 {
				t.Fatalf("obsolete frontend status must be rejected: %d %s", invalid.Code, invalid.Body.String())
			}
			finished := request(http.MethodPut, "/ParkedOrder/"+id, map[string]any{"status": finalStatus, "__if_updated_at": before.Format(time.RFC3339Nano)})
			if finished.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", finalStatus, finished.Code, finished.Body.String())
			}
			stale := request(http.MethodPut, "/ParkedOrder/"+id, map[string]any{"status": finalStatus, "__if_updated_at": before.Format(time.RFC3339Nano)})
			if stale.Code != http.StatusPreconditionFailed {
				t.Fatalf("stale claim: %d %s", stale.Code, stale.Body.String())
			}
			duplicate := request(http.MethodPost, "/ParkedOrder", input)
			if duplicate.Code != http.StatusConflict {
				t.Fatalf("duplicate identity: %d %s", duplicate.Code, duplicate.Body.String())
			}
			var status string
			if err := db.QueryRow(ctx, `SELECT status FROM parked_orders WHERE id=$1`, id).Scan(&status); err != nil || status != finalStatus {
				t.Fatalf("stored status=%q error=%v", status, err)
			}
		})
	}
}
