package schedules

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// stored is a schedule as the table holds it.
type stored struct {
	Schedule
	runsAs    string
	nextRunAt *time.Time
	attempts  int
}

const scheduleColumns = `id, name, report_type, period, frequency, weekday, month_day, send_time, time_zone, recipients,
	is_active, runs_as_id, next_run_at, attempts`

func scanSchedule(row pgx.CollectableRow) (stored, error) {
	var s stored
	err := row.Scan(&s.ID, &s.Name, &s.Report, &s.Period, &s.Frequency, &s.Weekday, &s.MonthDay, &s.Time, &s.TimeZone,
		&s.Recipients, &s.Active, &s.runsAs, &s.nextRunAt, &s.attempts)
	if s.nextRunAt != nil {
		*s.nextRunAt = s.nextRunAt.UTC()
	}
	return s, err
}

func (s *Service) schedules(ctx context.Context, where string, args ...any) ([]stored, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT `+scheduleColumns+` FROM report_schedules
		WHERE tenant_id = $1 AND company_id = $2 `+where, append([]any{scope.TenantID, scope.CompanyID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("schedules: read schedules: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanSchedule)
	if err != nil {
		return nil, fmt.Errorf("schedules: read schedules: %w", err)
	}
	return out, nil
}

// insert stores a new schedule under id, unless one is there already: the same
// form sent twice makes one schedule. It reports whether it stored one.
func (s *Service) insert(ctx context.Context, v Schedule, next *time.Time) (bool, error) {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `INSERT INTO report_schedules (id, tenant_id, company_id, name, report_type, period,
			frequency, weekday, month_day, send_time, time_zone, recipients, is_active, next_run_at, runs_as_id, created_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $15)
		ON CONFLICT (id) DO NOTHING`,
		v.ID, scope.TenantID, scope.CompanyID, v.Name, v.Report, v.Period, v.Frequency, v.Weekday, v.MonthDay, v.Time,
		v.TimeZone, v.Recipients, v.Active, next, scope.UserID)
	if err != nil {
		return false, fmt.Errorf("schedules: add a schedule: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Service) update(ctx context.Context, v Schedule, next *time.Time) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE report_schedules SET name = $4, report_type = $5, period = $6, frequency = $7,
			weekday = $8, month_day = $9, send_time = $10, time_zone = $11, recipients = $12, is_active = $13, next_run_at = $14,
			runs_as_id = $15, attempts = 0, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, v.ID, v.Name, v.Report, v.Period, v.Frequency, v.Weekday, v.MonthDay, v.Time,
		v.TimeZone, v.Recipients, v.Active, next, scope.UserID)
	if err != nil {
		return fmt.Errorf("schedules: change a schedule: %w", err)
	}
	return nil
}

func (s *Service) setNext(ctx context.Context, id string, next *time.Time) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE report_schedules
		SET is_active = $4::timestamptz IS NOT NULL, next_run_at = $4, attempts = 0, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id, next)
	if err != nil {
		return fmt.Errorf("schedules: pause or resume a schedule: %w", err)
	}
	return nil
}

func (s *Service) remove(ctx context.Context, id string) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `DELETE FROM report_schedules
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id); err != nil {
		return fmt.Errorf("schedules: delete a schedule: %w", err)
	}
	return nil
}

// Run is one time a report was made, and what became of its emails.
type Run struct {
	ID         string    `json:"id"`
	ScheduleID string    `json:"schedule_id"`
	DueAt      time.Time `json:"due_at"`
	DateFrom   string    `json:"date_from,omitempty"`
	DateTo     string    `json:"date_to,omitempty"`
	// Failed runs sent nothing; Error says why.
	Failed bool   `json:"failed"`
	Error  string `json:"error,omitempty"`
	// Asked marks a run somebody pressed Send now for.
	Asked      bool                 `json:"asked"`
	CreatedAt  time.Time            `json:"created_at"`
	Deliveries []mailqueue.Delivery `json:"deliveries"`
}

const (
	mailKind   = "scheduled_report"
	mailRecord = "ReportScheduleRun"
	runColumns = `id, schedule_id, due_at, COALESCE(date_from::text, ''), COALESCE(date_to::text, ''), failed, error,
		requested_by_id IS NOT NULL, created_at`
)

func scanRun(row pgx.CollectableRow) (Run, error) {
	r := Run{Deliveries: []mailqueue.Delivery{}}
	err := row.Scan(&r.ID, &r.ScheduleID, &r.DueAt, &r.DateFrom, &r.DateTo, &r.Failed, &r.Error, &r.Asked, &r.CreatedAt)
	r.DueAt, r.CreatedAt = r.DueAt.UTC(), r.CreatedAt.UTC()
	return r, err
}

// runs reads runs of the company with what became of their emails. query
// selects runColumns; $1 and $2 are the tenant and the company.
func (s *Service) runs(ctx context.Context, query string, args ...any) ([]Run, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, query, append([]any{scope.TenantID, scope.CompanyID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("schedules: read runs: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanRun)
	if err != nil {
		return nil, fmt.Errorf("schedules: read runs: %w", err)
	}
	ids := make([]string, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	mails, err := s.deps.Mail.ForRecords(ctx, mailRecord, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if found := mails[out[i].ID]; found != nil {
			out[i].Deliveries = found
		}
	}
	return out, nil
}

func (s *Service) lastRuns(ctx context.Context) (map[string]Run, error) {
	runs, err := s.runs(ctx, `SELECT DISTINCT ON (schedule_id) `+runColumns+` FROM report_schedule_runs
		WHERE tenant_id = $1 AND company_id = $2 ORDER BY schedule_id, created_at DESC`)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Run, len(runs))
	for _, r := range runs {
		out[r.ScheduleID] = r
	}
	return out, nil
}

// runByKey is the run of one occasion, nil when there was none.
func (s *Service) runByKey(ctx context.Context, scheduleID, key string) (*Run, error) {
	runs, err := s.runs(ctx, `SELECT `+runColumns+` FROM report_schedule_runs
		WHERE tenant_id = $1 AND company_id = $2 AND schedule_id = $3 AND run_key = $4`, scheduleID, key)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[0], nil
}

// outcome is how a run went, for record.
type outcome struct {
	key      string
	due      time.Time
	report   *made
	reason   string
	askedFor string
}

// keepRuns is how long runs are kept.
const keepRuns = 400 * 24 * time.Hour

// record stores a run and queues its emails in the caller's transaction. A run
// that is recorded already stays as it is and queues nothing.
func (s *Service) record(ctx context.Context, v stored, o outcome) error {
	scope := tenant.FromContext(ctx)
	var from, to *time.Time
	if o.report != nil {
		if k, _ := reportOf(v.Report); k.dated() {
			from, to = &o.report.from, &o.report.to
		}
	}
	var id string
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `INSERT INTO report_schedule_runs
			(tenant_id, company_id, schedule_id, run_key, due_at, date_from, date_to, failed, error, requested_by_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''), $11)
		ON CONFLICT (tenant_id, schedule_id, run_key) DO NOTHING RETURNING id`,
		scope.TenantID, scope.CompanyID, v.ID, o.key, o.due, from, to, o.report == nil, o.reason, o.askedFor, s.deps.Now(ctx)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("schedules: record a run: %w", err)
	}
	if o.report != nil {
		err = s.queue(ctx, v, id, o)
	} else {
		err = announceFailure(ctx, v, id, o)
	}
	if err != nil {
		return err
	}
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `DELETE FROM report_schedule_runs
		WHERE tenant_id = $1 AND schedule_id = $2 AND created_at < $3`, scope.TenantID, v.ID, s.deps.Now(ctx).Add(-keepRuns)); err != nil {
		return fmt.Errorf("schedules: drop old runs: %w", err)
	}
	return nil
}
