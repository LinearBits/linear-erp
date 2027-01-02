//go:build integration

package schedules

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type scheduleFakeMailer struct{}

func (scheduleFakeMailer) Available() bool { return true }
func (scheduleFakeMailer) SendMessage(context.Context, email.Message) (string, error) {
	return "msg-1", nil
}

type schedulePermissiveAuth struct{}

func (schedulePermissiveAuth) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (schedulePermissiveAuth) CheckPermission(context.Context, string, string) error { return nil }
func (schedulePermissiveAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (schedulePermissiveAuth) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (schedulePermissiveAuth) PassesDataScope(context.Context, string, map[string]any) bool {
	return true
}
func (schedulePermissiveAuth) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (schedulePermissiveAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (schedulePermissiveAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}
func (schedulePermissiveAuth) DataScopeType(context.Context, string) string { return "all" }

func setupScheduleService(t *testing.T, ctx context.Context, tenantID, companyID, userID string) (*Service, *testutil.MockEntityRepository) {
	t.Helper()
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	txMgr := postgres.NewTxManager(pool)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("User", map[string]any{"id": userID, "tenant_id": tenantID, "full_name": "Mona Adel"})
	repo.Seed("Company", map[string]any{
		"id": companyID, "tenant_id": tenantID, "name": "Sched Co", "currency": "USD", "fiscal_year_start": 1,
	})
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, schedulePermissiveAuth{})
	deps := depstest.Complete(pluginkit.ServiceDeps{
		DB:       pool,
		ReadPool: pool,
		TxMgr:    txMgr,
		CRUD:     crud.NewCRUDPort(repo),
		Registry: reg,
		Mail:     mailqueue.New(pool, txMgr, scheduleFakeMailer{}, time.Now),
	})
	fnReg := functions.NewRegistry()
	functions.RegisterTyped(
		fnReg,
		"getSalesAnalytics",
		func(context.Context, map[string]any) (map[string]any, error) { return map[string]any{}, nil },
		functions.WithPermission("sale", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	svc := New(deps, func() *functions.Registry { return fnReg })
	svc.reader.Owners = func() map[string]string {
		return map[string]string{"getSalesAnalytics": "dashboard"}
	}
	return svc, repo
}

func TestSchedules_ListedIncludesLastRunAndSendNowConflictsWhileGenerating(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	schedID, runID := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		clean := context.Background()
		_, _ = admin.Exec(clean, `DELETE FROM report_schedule_runs WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(clean, `DELETE FROM report_schedules WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(clean, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = admin.Exec(clean, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Sched Co", "Sched Co")

	svc, _ := setupScheduleService(t, ctx, tenantID, companyID, userID)
	scoped := tenant.WithScope(ctx, tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "tenant_admin",
	})

	saved, err := svc.Save(scoped, SaveRequest{
		Schedule: Schedule{
			ID: schedID, Report: "sales", Period: "yesterday", Frequency: "daily",
			Time: "07:00", TimeZone: "UTC", Recipients: []string{"owner@example.com"}, Active: true,
		},
		New: true,
	})
	if err != nil {
		t.Fatalf("Save schedule: %v", err)
	}
	if saved.LastRun != nil {
		t.Fatalf("unexpected LastRun before any run: %+v", saved.LastRun)
	}

	if _, err := admin.Exec(ctx, `
		INSERT INTO report_schedule_runs (id, tenant_id, company_id, schedule_id, run_key, due_at, failed, error, created_at)
		VALUES ($1, $2, $3, $4, 'daily:1', now() - interval '1 hour', true, 'smtp timeout', now() - interval '1 hour')`,
		runID, tenantID, companyID, schedID,
	); err != nil {
		t.Fatalf("seed run: %v", err)
	}

	updated, err := svc.SetActive(scoped, ActiveRequest{ID: schedID, Active: false})
	if err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	if updated.LastRun == nil || updated.LastRun.ID != runID || updated.LastRun.Error != "smtp timeout" {
		t.Fatalf("listed LastRun = %+v, want run %s with smtp timeout", updated.LastRun, runID)
	}

	reqID := uuid.NewString()
	genRunID := uuid.NewString()
	if _, err := admin.Exec(ctx, `
		INSERT INTO report_schedule_runs (id, tenant_id, company_id, schedule_id, run_key, due_at, failed, error, created_at)
		VALUES ($1, $2, $3, $4, $5, now(), true, 'generating', now())`,
		genRunID, tenantID, companyID, schedID, "asked:"+reqID,
	); err != nil {
		t.Fatalf("seed generating run: %v", err)
	}

	_, err = svc.SendNow(scoped, SendRequest{ID: schedID, RequestID: reqID})
	if !apperr.IsConflict(err) {
		t.Fatalf("SendNow while generating err = %v, want 409 Conflict", err)
	}
}
