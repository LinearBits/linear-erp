//go:build integration

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/backupstatus"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/openapicontract"
)

type lateJournals struct {
	late plugincaps.LateJournalRequests
}

func (l lateJournals) LateRequests(context.Context, time.Duration, int) (plugincaps.LateJournalRequests, error) {
	return l.late, nil
}

// The snapshot reads every workspace through the runtime role's pool and shows
// up on /workerz, which keeps its token.
func TestOperationsSnapshotCoversEveryWorkspace(t *testing.T) {
	ctx := context.Background()
	owner := testutil.OpenIntegrationRLSBypassPool(t, ctx)
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)

	capabilities := pluginkit.NewServiceRegistry()
	pluginkit.RegisterCapabilityBindings(capabilities, pluginkit.BindCapability(plugincaps.CapJournalRequests,
		lateJournals{plugincaps.LateJournalRequests{
			Count: 1, Newest: []plugincaps.LateJournalRequest{{ID: "j1", TenantID: "t1", SourceType: "sale"}},
		}}))
	reader := &operationsReader{
		db: pool, outbox: outbox.NewPostgresOutbox(pool), audit: &audit.WorkerPool{}, capabilities: capabilities,
		backup: backupstatus.Reader{DB: pool, MaxAge: 36 * time.Hour, Expected: true, Uptime: func() time.Duration { return 24 * time.Hour }},
	}
	before := reader.read(ctx)
	if len(before.Unavailable) != 0 {
		t.Fatalf("unavailable = %v", before.Unavailable)
	}

	eventType := "it.stopped." + uuid.NewString()
	var dead []string
	for range 2 {
		tenantID, companyID := uuid.NewString(), uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, owner, tenantID, companyID, "Stopped work", "Main")
		var id string
		if err := owner.QueryRow(ctx, `INSERT INTO event_outbox_dead (source_id, event_type, tenant_id, company_id, failure_reason)
			VALUES (gen_random_uuid(), $1, $2, $3, 'no handler') RETURNING id::text`, eventType, tenantID, companyID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		dead = append(dead, id)
		if _, err := owner.Exec(ctx, `INSERT INTO event_outbox (event_type, tenant_id, company_id, created_at)
			VALUES ($1, $2, $3, now() - interval '100 days')`, eventType, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := owner.Exec(ctx, `INSERT INTO backup_runs (source, started_at, finished_at, ok) VALUES ('hosted', now(), now() - interval '40 hours', true)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = owner.Exec(ctx, `DELETE FROM backup_runs`) })
	jobKey := "it-stopped-" + uuid.NewString()
	if _, err := owner.Exec(ctx, `INSERT INTO job_runs (job_key, scheduled_for, started_at, finished_at, status, started_by, attempts, error)
		VALUES ($1, now(), now(), now(), 'failed', 'manual', 1, 'no exchange rate')`, jobKey); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, `DELETE FROM event_outbox_dead WHERE event_type = $1`, eventType)
		_, _ = owner.Exec(ctx, `DELETE FROM event_outbox WHERE event_type = $1`, eventType)
		_, _ = owner.Exec(ctx, `DELETE FROM job_runs WHERE job_key = $1`, jobKey)
	})

	router := chi.NewRouter()
	registerHealthChecksWithMode(router, nil, nil, nil, &audit.WorkerPool{}, nil, nil, reader, &atomic.Bool{}, "operator-test-token", true)
	transport := &openapicontract.HandlerTransport{Handler: router}
	if status, _, _ := transport.Execute(http.MethodGet, "/workerz", nil); status != http.StatusNotFound {
		t.Fatalf("/workerz without the token = %d", status)
	}
	transport.SetAuthorization("operator-test-token")
	status, body, err := transport.Execute(http.MethodGet, "/workerz", nil)
	if err != nil || status != http.StatusOK {
		t.Fatalf("/workerz = %d %v", status, err)
	}
	var answer struct {
		Data struct {
			Stats struct {
				Operations erpcontract.OperationsSnapshot `json:"operations"`
			} `json:"stats"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatal(err)
	}
	ops := answer.Data.Stats.Operations
	if got := ops.DeadLetters.Count - before.DeadLetters.Count; got != 2 {
		t.Fatalf("%d more dead letters, want 2", got)
	}
	for _, id := range dead {
		if !slices.ContainsFunc(ops.DeadLetters.Items, func(i erpcontract.OperationsItem) bool { return i.ID == id && i.Label == eventType }) {
			t.Fatalf("dead letter %s is not named: %+v", id, ops.DeadLetters.Items)
		}
	}
	if ops.OldestEventSeconds < 99*24*3600 {
		t.Fatalf("oldest event = %v seconds", ops.OldestEventSeconds)
	}
	if ops.JournalRequests.Count != 1 || ops.JournalRequests.Items[0].Label != "sale in workspace t1" {
		t.Fatalf("journal requests = %+v", ops.JournalRequests)
	}
	if ops.Backup.LastGoodAt == nil || !ops.Backup.Late || ops.Backup.LimitHours != 36 {
		t.Fatalf("backup = %+v", ops.Backup)
	}
	if !slices.ContainsFunc(ops.FailedJobs.Items, func(i erpcontract.OperationsItem) bool { return i.Label == jobKey }) {
		t.Fatalf("failed jobs = %+v", ops.FailedJobs)
	}
}
