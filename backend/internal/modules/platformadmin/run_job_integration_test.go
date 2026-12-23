//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type recordedAudit struct {
	audit.NullWriter
	id, action, tenantID string
}

func (r *recordedAudit) Write(ctx context.Context, _, entityID, action string, _ map[string]any) {
	r.id, r.action, r.tenantID = entityID, action, tenant.FromContext(ctx).TenantID
}

// An operator sees a failed job with its error, starts it and sees it succeed.
func TestOperatorRunsAFailedJobAgain(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	key := "it-" + uuid.NewString()
	bypass := testutil.OpenIntegrationRLSBypassPool(t, ctx)
	var fail atomic.Bool
	fail.Store(true)
	loop, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		jobs.RunDailyAt(loop, bypass, key, time.Now().UnixNano(), time.Hour, func(context.Context) error {
			if fail.Load() {
				return errors.New("no exchange rate")
			}
			return nil
		})
	}()
	defer func() { stop(); <-done }()
	SetBackgroundJobsLister(func() []BackgroundJobSnapshot { return []BackgroundJobSnapshot{{Name: key, Status: "running"}} })
	t.Cleanup(func() { SetBackgroundJobsLister(func() []BackgroundJobSnapshot { return nil }) })

	audited := &recordedAudit{}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, testutil.OpenIntegrationRLSDBPool(t, ctx), audited, nil, nil)
	call := func(role, name string, payload any) (any, error) {
		raw, _ := json.Marshal(payload)
		scope := tenant.Scope{UserID: "op-1", Role: role}
		if role != "platform_admin" {
			scope.TenantID = uuid.NewString()
		}
		return reg.Dispatch(tenant.WithScope(ctx, scope), name, raw)
	}
	runUntil := func(result string) BackgroundJobSnapshot {
		t.Helper()
		if _, err := call("platform_admin", "platformRunJob", map[string]string{"job": key}); err != nil {
			t.Fatal(err)
		}
		for ctx.Err() == nil {
			out, err := call("platform_admin", "getSystemHealth", struct{}{})
			if err != nil {
				t.Fatal(err)
			}
			if job := out.(map[string]any)["jobs"].([]BackgroundJobSnapshot)[0]; job.LastResult == result {
				return job
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("the job never became %s", result)
		return BackgroundJobSnapshot{}
	}
	for !jobs.CanRunNow(key) {
		time.Sleep(time.Millisecond)
	}
	if _, err := call("tenant_admin", "platformRunJob", map[string]string{"job": key}); !apperr.IsForbidden(err) {
		t.Fatalf("a tenant admin ran a server job: %v", err)
	}
	if _, err := call("platform_admin", "platformRunJob", map[string]string{"job": "no-such-job"}); !apperr.IsNotFound(err) {
		t.Fatalf("an unknown job: %v", err)
	}
	failed := runUntil("failed")
	if failed.LastError != "no exchange rate" || failed.Health != "recent_failure" || !failed.CanRun || failed.NextRun == "" || failed.LastSuccess != "" {
		t.Fatalf("failed job shows as %+v", failed)
	}
	if audited.action != "job_run_requested" || audited.id != key || audited.tenantID != tenant.SystemTenantID {
		t.Fatalf("audited %+v", *audited)
	}
	fail.Store(false)
	if fixed := runUntil("ok"); fixed.LastError != "" || fixed.Health != "ok" || fixed.LastSuccess == "" {
		t.Fatalf("fixed job shows as %+v", fixed)
	}
}
