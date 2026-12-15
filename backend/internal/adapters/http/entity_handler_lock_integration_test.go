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

const itLockTimesheetID = "d1000003-0003-4003-8003-00000000a001"

// A generic update reads the row it checks under the row lock lifecycle
// actions take: an approval that commits while the update waits is seen, so
// the stale form (still "draft") cannot reopen the approved timesheet.
func TestEntityHandlerGenericUpdateWaitsForLifecycleLockHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	ensureIntegrationTenantAndCompany(ctx, t, db)
	if _, err := db.Exec(ctx, `DELETE FROM timesheets WHERE id = $1`, itLockTimesheetID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM timesheets WHERE id = $1`, itLockTimesheetID)
	})
	if _, err := db.Exec(ctx, `INSERT INTO timesheets (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Week 39', 'draft')`,
		itLockTimesheetID, itTenantID, itCompanyID); err != nil {
		t.Fatal(err)
	}

	h := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)), typedrepo.NewTxManager(db), nil, outbox.NewPostgresOutbox(db), testPlatformAuthPort{}).Routes()
	scoped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: itTenantID, CompanyID: itCompanyID, UserID: "it-user", Role: "admin"}
		c := platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), scope),
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role})
		h.ServeHTTP(w, r.WithContext(c))
	})

	// An approver holds the row lock while approving.
	approver, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = approver.Rollback(context.Background()) }()
	if _, err := approver.Exec(ctx, `SELECT id FROM timesheets WHERE id = $1 FOR UPDATE`, itLockTimesheetID); err != nil {
		t.Fatal(err)
	}

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		raw, _ := json.Marshal(map[string]any{"status": "draft", "description": "edited from a stale form"})
		req := httptest.NewRequest(http.MethodPut, "/Timesheet/"+itLockTimesheetID, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		scoped.ServeHTTP(rec, req)
		done <- rec
	}()
	select {
	case rec := <-done:
		t.Fatalf("generic update did not wait for the row lock: %d %s", rec.Code, rec.Body.String())
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := approver.Exec(ctx, `UPDATE timesheets SET status = 'approved' WHERE id = $1`, itLockTimesheetID); err != nil {
		t.Fatal(err)
	}
	if err := approver.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	rec := <-done
	if rec.Code != http.StatusForbidden {
		t.Fatalf("stale update after approval: got %d %s, want 403", rec.Code, rec.Body.String())
	}
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM timesheets WHERE id = $1`, itLockTimesheetID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "approved" {
		t.Fatalf("status = %q, the approval must survive", status)
	}
}
