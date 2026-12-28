//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	timesheetsservice "github.com/LinearBits/linear-erp/internal/modules/timesheets/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type timesheetStatusAuthorization struct {
	permissiveIntegrationAuthPort
	canView bool
}

func (a timesheetStatusAuthorization) CheckPermission(_ context.Context, resource, action string) error {
	if a.canView && resource == "timesheet" && action == "view" {
		return nil
	}
	return apperr.Forbidden("permission missing")
}

func TestPendingTimesheetApprovalStatusHTTPFlow(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID := testutil.FlowTestTenantUUID
	const companyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d3103"
	const otherCompany = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d3104"
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Timesheet Status")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompany, "Flow Integration Tenant", "Timesheet Status Other")
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		for _, table := range []string{"approval_workflows", "timesheets"} {
			if _, err := db.Exec(cleanup, "DELETE FROM "+table+" WHERE company_id IN ($1, $2)", companyID, otherCompany); err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
	})
	var expected []string
	err := db.QueryRow(ctx, `WITH sheets AS (
  INSERT INTO timesheets (id, tenant_id, company_id, name, period_start, period_end, status)
  SELECT gen_random_uuid(), $1, $2, 'Routed ' || n, DATE '2031-03-03', DATE '2031-03-09', 'submitted'
  FROM generate_series(1,101) AS n RETURNING id
 ), requests AS (
  INSERT INTO approval_workflows (id, tenant_id, company_id, entity_type, entity_id, status)
  SELECT gen_random_uuid(), $1, $2, 'timesheet', id::text, 'pending' FROM sheets RETURNING entity_id
 ) SELECT array_agg(entity_id ORDER BY entity_id) FROM requests`, tenantID, companyID).Scan(&expected)
	if err != nil {
		t.Fatal(err)
	}
	foreignSheet, settledSheet := uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO timesheets (id, tenant_id, company_id, name, period_start, period_end, status)
  VALUES ($3, $1, $2, 'Other company', DATE '2031-03-03', DATE '2031-03-09', 'submitted'),
         ($5, $1, $4, 'Settled request', DATE '2031-03-03', DATE '2031-03-09', 'submitted')`,
		tenantID, otherCompany, foreignSheet, companyID, settledSheet); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO approval_workflows (id, tenant_id, company_id, entity_type, entity_id, status)
  VALUES (gen_random_uuid(), $1, $2, 'timesheet', $3, 'pending'),
         (gen_random_uuid(), $1, $4, 'timesheet', $3, 'pending'),
         (gen_random_uuid(), $1, $4, 'timesheet', $5, 'approved')`,
		tenantID, otherCompany, foreignSheet, companyID, settledSheet); err != nil {
		t.Fatal(err)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	registry := functions.NewRegistry()
	timesheetsservice.RegisterFunctions(registry, timesheetsservice.New(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(entityRepo)}))
	for _, canView := range []bool{true, false} {
		handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo: entityRepo, Registry: registry, Authz: timesheetStatusAuthorization{canView: canView},
		})
		if err != nil {
			t.Fatal(err)
		}
		routes := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-timesheet-viewer", "employee")(handler.Routes())
		response := doFunctionPostIT(t, routes, "/getPendingTimesheetApprovalIds", map[string]any{})
		if !canView {
			if response.Code != http.StatusForbidden {
				t.Fatalf("caller without timesheet:view: got HTTP %d", response.Code)
			}
			continue
		}
		var result struct {
			Data struct {
				IDs []string `json:"ids"`
			} `json:"data"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
			t.Fatalf("timesheet status lookup: HTTP %d %s", response.Code, response.Body.String())
		}
		slices.Sort(result.Data.IDs)
		if !slices.Equal(result.Data.IDs, expected) {
			t.Fatalf("expected exactly the 101 routed company timesheets, received %d", len(result.Data.IDs))
		}
	}
}
