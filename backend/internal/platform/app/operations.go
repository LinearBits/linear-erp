package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/modules/platformadmin"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/backupstatus"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// operationsReadTimeout bounds one snapshot, which a monitor asks for every minute.
	operationsReadTimeout = 10 * time.Second
	// journalRequestLate is how long finance may keep a refused journal, which it
	// retries every five minutes, before a person should look.
	journalRequestLate = time.Hour
)

// operationsReader collects what waits for an operator, for /workerz and for
// the host's alerts.
type operationsReader struct {
	db           dbpkg.Pool
	outbox       *outbox.PostgresOutbox
	audit        *platformaudit.WorkerPool
	capabilities pluginkit.ServiceRegistry
	backup       backupstatus.Reader
}

// read never fails as a whole: a part that cannot be read is named in
// Unavailable, so one bad query does not hide the others.
func (o *operationsReader) read(ctx context.Context) erpcontract.OperationsSnapshot {
	var out erpcontract.OperationsSnapshot
	if o == nil {
		return out
	}
	if o.audit != nil {
		stats := o.audit.Stats()
		out.AuditRowsLost = stats.Dropped + stats.Failed
	}
	if o.db == nil || o.outbox == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(tenant.BypassContext(ctx), operationsReadTimeout)
	defer cancel()
	part := func(name string, read func() error) {
		if err := read(); err != nil {
			out.Unavailable = append(out.Unavailable, name)
			logging.InfraEvent(ctx, slog.LevelWarn, "operations.read_failed", slog.String("part", name), logging.ErrorAttr(err))
		}
	}
	part("dead_letters", func() (err error) {
		out.DeadLetters, err = o.deadLetters(ctx)
		return err
	})
	part("oldest_event", func() (err error) {
		_, out.OldestEventSeconds, err = o.outbox.BacklogStats(ctx)
		return err
	})
	part("journal_requests", func() (err error) {
		out.JournalRequests, err = o.journalRequests(ctx)
		return err
	})
	part("backup", func() (err error) {
		out.Backup, err = o.backup.Read(ctx)
		return err
	})
	part("jobs", func() error {
		runs, err := jobs.LatestRuns(ctx, o.db)
		if err != nil {
			return err
		}
		for _, run := range jobs.FailedRuns(runs) {
			out.FailedJobs.Count++
			out.FailedJobs.Items = append(out.FailedJobs.Items, erpcontract.OperationsItem{
				ID: run.JobKey + "@" + run.ScheduledFor.UTC().Format(time.RFC3339), Label: run.JobKey, Since: run.StartedAt,
			})
		}
		return nil
	})
	return out
}

func (o *operationsReader) deadLetters(ctx context.Context) (erpcontract.OperationsBacklog, error) {
	count, err := o.outbox.DeadLetterStatus(ctx)
	if err != nil || count == 0 {
		return erpcontract.OperationsBacklog{}, err
	}
	rows, err := o.outbox.NewestOpenDeadLetters(ctx, erpcontract.OperationsItemsMax)
	if err != nil {
		return erpcontract.OperationsBacklog{Count: count}, err
	}
	backlog := erpcontract.OperationsBacklog{Count: count}
	for _, row := range rows {
		backlog.Items = append(backlog.Items, erpcontract.OperationsItem{ID: row.ID, Label: row.EventType, Since: row.FailedAt})
	}
	return backlog, nil
}

func (o *operationsReader) journalRequests(ctx context.Context) (erpcontract.OperationsBacklog, error) {
	var backlog erpcontract.OperationsBacklog
	// Finance reports for every tenant at once, so no tenant's switches apply.
	port, err := pluginkit.Resolve[plugincaps.JournalRequestBacklogPort](ctx, o.capabilities, plugincaps.CapJournalRequests)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return backlog, nil
	}
	if err != nil {
		return backlog, err
	}
	late, err := port.LateRequests(ctx, journalRequestLate, erpcontract.OperationsItemsMax)
	if err != nil {
		return backlog, err
	}
	backlog.Count = late.Count
	for _, req := range late.Newest {
		backlog.Items = append(backlog.Items, erpcontract.OperationsItem{
			ID: req.ID, Label: fmt.Sprintf("%s in workspace %s", req.SourceType, req.TenantID), Since: req.CreatedAt,
		})
	}
	return backlog, nil
}

// Operations is the operations snapshot of the running application.
func (a *Application) Operations(ctx context.Context) erpcontract.OperationsSnapshot {
	if a == nil {
		return erpcontract.OperationsSnapshot{}
	}
	return a.operations.read(ctx)
}

// healthProbes answers the platform console's health page.
func healthProbes(operations *operationsReader, rdb *redis.Client) platformadmin.HealthProbes {
	return platformadmin.HealthProbes{
		Operations: operations.read,
		Redis: func(ctx context.Context) string {
			if rdb == nil {
				return "not used"
			}
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if err := rdb.Ping(ctx).Err(); err != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "operations.redis_ping_failed", logging.ErrorAttr(err))
				return "disconnected"
			}
			return "connected"
		},
	}
}
