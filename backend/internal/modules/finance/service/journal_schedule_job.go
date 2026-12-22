package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type scheduledJournalPoster interface {
	PostScheduledCopy(ctx context.Context, j types.ScheduledJournal) (bool, error)
	ReverseScheduledJournal(ctx context.Context, j types.ScheduledJournal) (bool, error)
}

// JournalScheduleJob does each day, across tenants, what journals do by
// themselves: it writes the due copies of repeating journals, posts the ones
// to be posted, and reverses the journals whose day has come on their
// company's calendar. Schedule it with jobs.RunDailyAt so one replica runs it;
// every step acts under the journal's lock and leaves nothing to do twice.
type JournalScheduleJob struct {
	pool          db.Pool
	svc           scheduledJournalPoster
	recurring     *financerepo.RecurringJournalJob
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

// NewJournalScheduleJob builds the job. pool must reach every tenant (the job
// pool); pluginEnabled, when set, skips tenants without finance.
func NewJournalScheduleJob(pool db.Pool, svc scheduledJournalPoster, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *JournalScheduleJob {
	return &JournalScheduleJob{
		pool: pool, svc: svc, pluginEnabled: pluginEnabled, now: time.Now,
		recurring: financerepo.NewRecurringJournalJob(pool, pluginEnabled),
	}
}

// RunDaily runs the job as of now.
func (j *JournalScheduleJob) RunDaily(ctx context.Context) error {
	if j == nil {
		return errors.New("journal schedules require a database and the finance service")
	}
	return j.RunAt(ctx, j.now())
}

// RunAt is RunDaily as of now. A step or a journal that fails does not stop
// the others.
func (j *JournalScheduleJob) RunAt(ctx context.Context, now time.Time) error {
	if j == nil || j.pool == nil || j.svc == nil {
		return errors.New("journal schedules require a database and the finance service")
	}
	written := j.recurring.RunAt(ctx, now)

	posted, postErr := j.each(ctx, "post", j.svc.PostScheduledCopy, func(visit func(types.ScheduledJournal)) error {
		return financerepo.CopiesToPost(ctx, j.pool, visit)
	})
	// Tomorrow (UTC) covers every timezone's today; each journal then waits
	// for its own company's.
	reversed, reverseErr := j.each(ctx, "reverse", j.svc.ReverseScheduledJournal, func(visit func(types.ScheduledJournal)) error {
		return financerepo.ReversalsDue(ctx, j.pool, now.UTC().AddDate(0, 0, 1), func(s types.ScheduledJournal) {
			loc, err := time.LoadLocation(s.Timezone)
			if err != nil {
				loc = time.UTC
			}
			if !s.Day.After(localAccountingDay(now, loc)) {
				visit(s)
			}
		})
	})
	logging.InfraEvent(ctx, slog.LevelInfo, "finance.journal_schedules.run_completed",
		slog.Int("copies_posted", posted), slog.Int("journals_reversed", reversed))
	return errors.Join(written, postErr, reverseErr)
}

// each lists the journals of a step, then takes them one at a time: the list
// is read before anything is written, so a page never shifts under the work.
func (j *JournalScheduleJob) each(ctx context.Context, step string, act func(context.Context, types.ScheduledJournal) (bool, error), list func(func(types.ScheduledJournal)) error) (int, error) {
	var due []types.ScheduledJournal
	if err := list(func(s types.ScheduledJournal) { due = append(due, s) }); err != nil {
		return 0, fmt.Errorf("list journals to %s: %w", step, err)
	}
	enabled := map[string]bool{}
	done, failed := 0, 0
	for _, s := range due {
		on, seen := enabled[s.TenantID]
		if !seen {
			on = j.pluginEnabled == nil || j.pluginEnabled(ctx, s.TenantID, "finance")
			enabled[s.TenantID] = on
		}
		if !on {
			continue
		}
		ok, err := act(ctx, s)
		if ok {
			done++
		}
		if err != nil {
			failed++
			logging.InfraEvent(ctx, slog.LevelError, "finance.journal_schedules.journal_failed",
				logging.ErrorAttr(err), slog.String("step", step),
				slog.String("tenant_id", s.TenantID), slog.String("company_id", s.CompanyID), slog.String("journal_id", s.JournalID))
		}
	}
	if failed > 0 {
		return done, fmt.Errorf("%d journal(s) failed to %s", failed, step)
	}
	return done, nil
}
