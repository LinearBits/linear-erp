// Package backupstatus reads how old the newest good backup of the database is.
// The backups run outside the app and write one backup_runs row each: the
// shop's nightly backup, self-host.sh backup and the hosted backup job.
package backupstatus

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// firstBackupGrace is how long a shop's server may run before the first backup
// has to be there; the nightly backup makes one soon after an install.
const firstBackupGrace = 2 * time.Hour

var processStarted = time.Now()

// Reader reads the status with this server's own limit.
type Reader struct {
	DB db.Pool
	// MaxAge is how old the newest good backup may be.
	MaxAge time.Duration
	// Expected is set on a shop's own install, which backs itself up: no backup
	// at all is then a fault. A hosted server may be backed up by a job that
	// does not report, so there it is only unknown.
	Expected bool
	// Now and Uptime are for tests; nil means the clock and this process.
	Now    func() time.Time
	Uptime func() time.Duration
}

// Read returns the newest good backup and what the last try ended with.
func (r Reader) Read(ctx context.Context) (erpcontract.OperationsBackup, error) {
	out := erpcontract.OperationsBackup{LimitHours: int(r.MaxAge / time.Hour)}
	var goodAt time.Time
	err := r.DB.QueryRow(ctx, `SELECT finished_at, read_back, size_bytes, COALESCE(location, '')
		FROM backup_runs WHERE ok ORDER BY finished_at DESC LIMIT 1`).
		Scan(&goodAt, &out.ReadBack, &out.SizeBytes, &out.Location)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		out.Late = r.Expected && r.uptime() > firstBackupGrace
	case err != nil:
		return out, fmt.Errorf("read the newest good backup: %w", err)
	default:
		out.LastGoodAt = &goodAt
		out.Late = r.now().Sub(goodAt) > r.MaxAge
	}
	err = r.DB.QueryRow(ctx, `SELECT COALESCE(error, 'the backup failed') FROM (
			SELECT ok, error FROM backup_runs ORDER BY finished_at DESC LIMIT 1
		) last WHERE NOT ok`).Scan(&out.LastError)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("read the last backup: %w", err)
	}
	return out, nil
}

func (r Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r Reader) uptime() time.Duration {
	if r.Uptime != nil {
		return r.Uptime()
	}
	return time.Since(processStarted)
}
