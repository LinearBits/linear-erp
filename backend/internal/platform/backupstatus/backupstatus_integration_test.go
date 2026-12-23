//go:build integration

package backupstatus

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReadTellsHowOldTheNewestGoodBackupIs(t *testing.T) {
	ctx := context.Background()
	owner := testutil.OpenIntegrationRLSBypassPool(t, ctx)
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	if _, err := owner.Exec(ctx, `DELETE FROM backup_runs`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = owner.Exec(ctx, `DELETE FROM backup_runs`) })

	now := time.Now()
	uptime := time.Hour
	shop := Reader{
		DB: pool, MaxAge: 36 * time.Hour, Expected: true,
		Now: func() time.Time { return now }, Uptime: func() time.Duration { return uptime },
	}
	hosted := shop
	hosted.Expected = false
	read := func(r Reader, late bool, lastError string) {
		t.Helper()
		got, err := r.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got.Late != late || got.LastError != lastError || got.LimitHours != 36 {
			t.Fatalf("status = %+v, want late=%v error=%q", got, late, lastError)
		}
	}
	add := func(age time.Duration, ok bool, problem string) {
		t.Helper()
		if _, err := owner.Exec(ctx, `INSERT INTO backup_runs (source, started_at, finished_at, ok, read_back, size_bytes, location, error)
			VALUES ('nightly', $1, $1, $2, $2, 4096, '/backups/nightly', NULLIF($3, ''))`, now.Add(-age), ok, problem); err != nil {
			t.Fatal(err)
		}
	}

	// A shop that was only just installed has a little time; a hosted server that
	// no backup ever reported to is unknown, not late.
	read(shop, false, "")
	uptime = 3 * time.Hour
	read(shop, true, "")
	read(hosted, false, "")

	// A failed try is not a good backup.
	add(72*time.Hour, true, "")
	add(time.Hour, false, "less than 512 MB is free")
	read(shop, true, "less than 512 MB is free")
	read(hosted, true, "less than 512 MB is free")

	add(time.Minute, true, "")
	read(shop, false, "")
	got, err := shop.Read(ctx)
	if err != nil || got.LastGoodAt == nil || !got.ReadBack || got.SizeBytes != 4096 || got.Location != "/backups/nightly" {
		t.Fatalf("newest good backup = %+v %v", got, err)
	}
}
