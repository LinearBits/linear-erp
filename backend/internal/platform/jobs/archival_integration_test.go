//go:build integration

package jobs

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// startArchival runs the archival job until its first pass is recorded and
// returns the recorded status.
func startArchival(t *testing.T, table string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	health := NewJobHealthStore()
	done := make(chan struct{})
	go func() {
		defer close(done)
		StartArchivalJob(ctx, db, ArchivalConfig{Enabled: true, Interval: time.Hour, RetentionDays: 30, Tables: []string{table}}, health)
	}()
	for health.Statuses()["archival"] == "" {
		if ctx.Err() != nil {
			t.Fatal("archival recorded no status")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	return health.Statuses()["archival"]
}

func TestArchivalMovesEveryOldRowInOneRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	table := "archival_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DROP TABLE IF EXISTS `+table+`, `+table+`_archive`)
	})
	old := 2*archivalBatchSize + 1
	for _, q := range []string{
		`CREATE TABLE ` + table + ` (id text PRIMARY KEY, created_at timestamptz NOT NULL)`,
		`CREATE TABLE ` + table + `_archive (LIKE ` + table + ` INCLUDING ALL)`,
		`INSERT INTO ` + table + ` VALUES ('recent', now())`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO `+table+` SELECT 'old-' || g, now() - interval '60 days' FROM generate_series(1, $1) g`, old); err != nil {
		t.Fatal(err)
	}

	if status := startArchival(t, table); status != "ok" {
		t.Fatalf("status = %q, want ok", status)
	}
	var left, archived int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM `+table+`), (SELECT count(*) FROM `+table+`_archive)`).Scan(&left, &archived); err != nil {
		t.Fatal(err)
	}
	if left != 1 || archived != old {
		t.Fatalf("left %d and archived %d rows, want 1 and %d", left, archived, old)
	}
}

func TestArchivalRecordsAFailedRun(t *testing.T) {
	if status := startArchival(t, "not-a-table"); status != "recent_failure" {
		t.Fatalf("status = %q, want recent_failure", status)
	}
}
