package repository

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Recurring journals. A template journal carries
// is_recurring, recurring_frequency, recurring_next_date and an optional
// inclusive recurring_end_date. Once a day RecurringJournalJob, on one replica,
// copies every due template once per due period:
//   - "today" is the template company's calendar day (its timezone, UTC when
//     it has none); a period is due when it is <= today;
//   - a voided, reversed or cancelled template no longer recurs;
//   - missed periods are caught up, at most maxRecurringPeriodsPerRun per
//     template per run (the rest follow on the next runs);
//   - a copy is a DRAFT dated the period (a user reviews and posts it, which
//     runs the normal balance/period/account checks), numbered from the
//     company's "journal" document series, and records recurring_source_id and
//     recurring_period — unique per (template, period), so a period is never
//     generated twice;
//   - periods advance by 1/3/12 months on the schedule's anchor day, clamped
//     to shorter months: a schedule on the last day of a month stays on month
//     ends (Jan 31 → Feb 28 → Mar 31), one on the 30th returns to the 30th
//     (Jan 30 → Feb 28 → Mar 30). The anchor is kept on the template
//     (raw_payload.recurring_anchor_day) once the job has seen its next date,
//     so a clamped February does not turn the 30th into month ends.
const (
	RecurringFrequencyMonthly   = "monthly"
	RecurringFrequencyQuarterly = "quarterly"
	RecurringFrequencyYearly    = "yearly"

	maxRecurringPeriodsPerRun = 36
	recurringTemplatePageSize = 200
	financePluginID           = "finance"
)

// recurringCopyDroppedPayloadKeys are template raw_payload keys that describe
// the template itself (identity, lifecycle, schedule, source reference) and so
// must not carry over to a generated copy.
var recurringCopyDroppedPayloadKeys = []string{
	"id", "journal_number", "status", "journal_date", "posted_at", "posted_by",
	"reference_type", "reference_id", "reference_number",
	"voided", "voided_at", "voided_by_id", "void_reason",
	"created_at", "updated_at", "created_by", "created_by_id", "version", "deleted_at",
	"is_auto_generated", "is_recurring", "recurring_frequency", "recurring_next_date",
	"recurring_end_date", "recurring_source_id", "recurring_period", recurringAnchorKey,
}

// recurringAnchorKey is the raw_payload key holding the schedule's day of the
// month (31 = month end).
const recurringAnchorKey = "recurring_anchor_day"

func recurringFrequencyMonths(freq string) (int, bool) {
	switch freq {
	case RecurringFrequencyMonthly:
		return 1, true
	case RecurringFrequencyQuarterly:
		return 3, true
	case RecurringFrequencyYearly:
		return 12, true
	}
	return 0, false
}

func utcDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// recurringAnchorDay is the day of the month a schedule runs on, given its
// next date and the anchor stored on the template (0 when none). The stored
// anchor holds while the next date is that day (clamped to its month); a next
// date someone moved starts a new anchor: its own day, or month end (31) when
// it is the last day of its month.
func recurringAnchorDay(next time.Time, stored int) int {
	next = utcDay(next)
	last := daysInMonth(next.Year(), next.Month())
	if stored >= 1 && stored <= 31 && next.Day() == min(stored, last) {
		return stored
	}
	if next.Day() == last {
		return 31
	}
	return next.Day()
}

// advanceRecurringDate returns the period date that follows d for freq, for a
// schedule anchored on d itself (see recurringAnchorDay).
func advanceRecurringDate(d time.Time, freq string) (time.Time, bool) {
	return advanceRecurringDateOn(d, freq, recurringAnchorDay(d, 0))
}

// advanceRecurringDateOn returns the period date that follows d for freq on
// the schedule's anchor day. time.AddDate would overflow Jan 31 + 1 month
// into Mar 3; the target month is taken from its first day instead and the
// anchor clamped to it.
func advanceRecurringDateOn(d time.Time, freq string, anchor int) (time.Time, bool) {
	months, ok := recurringFrequencyMonths(freq)
	if !ok {
		return time.Time{}, false
	}
	d = utcDay(d)
	target := time.Date(d.Year(), d.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	day := min(anchor, daysInMonth(target.Year(), target.Month()))
	return time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, time.UTC), true
}

// dueRecurringPeriods lists the periods from next that are due by today and
// not after end (inclusive; nil = open-ended), at most limit of them, and the
// schedule's new next date (the first period not generated).
func dueRecurringPeriods(next time.Time, end *time.Time, freq string, today time.Time, limit int) ([]time.Time, time.Time, error) {
	return dueRecurringPeriodsOn(next, end, freq, today, limit, recurringAnchorDay(next, 0))
}

// dueRecurringPeriodsOn is dueRecurringPeriods for a schedule with a known
// anchor day.
func dueRecurringPeriodsOn(next time.Time, end *time.Time, freq string, today time.Time, limit, anchor int) ([]time.Time, time.Time, error) {
	if _, ok := recurringFrequencyMonths(freq); !ok {
		return nil, next, fmt.Errorf("unknown recurring frequency %q", freq)
	}
	today = utcDay(today)
	d := utcDay(next)
	var periods []time.Time
	for len(periods) < limit && !d.After(today) && (end == nil || !d.After(utcDay(*end))) {
		periods = append(periods, d)
		d, _ = advanceRecurringDateOn(d, freq, anchor)
	}
	return periods, d, nil
}

func newRecurringCopyID() string { return uuid.NewString() }

type recurringTemplateRef struct {
	ID        string
	TenantID  string
	CompanyID string
	// Timezone is the company's; its calendar day decides what is due.
	Timezone string
}

// companyDay is the calendar day of now in the template's company (UTC when
// the company has no usable timezone), as a UTC-midnight date.
func (r recurringTemplateRef) companyDay(now time.Time) time.Time {
	if loc, err := time.LoadLocation(r.Timezone); err == nil && r.Timezone != "" {
		y, m, d := now.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return utcDay(now)
}

// RecurringJournalJob generates the due periods of recurring journal templates
// across all tenants. Schedule it with jobs.RunDailyAt so one replica runs it.
type RecurringJournalJob struct {
	pool          db.Pool
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
	newID         func() string
}

// NewRecurringJournalJob builds the job. pluginEnabled, when set, skips
// tenants that do not have the finance plugin enabled.
func NewRecurringJournalJob(pool db.Pool, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *RecurringJournalJob {
	return &RecurringJournalJob{pool: pool, pluginEnabled: pluginEnabled, now: time.Now, newID: newRecurringCopyID}
}

// dueRecurringTemplatesSQL lists the templates that may be due: a company east
// of UTC is already on the next day, so the scan reaches one day past the UTC
// day and each template is then checked against its company's own day.
const dueRecurringTemplatesSQL = `
SELECT j.id, j.tenant_id::text, j.company_id, COALESCE(c.timezone, '')
FROM journals j
LEFT JOIN companies c ON c.id = j.company_id AND c.tenant_id = j.tenant_id
WHERE j.is_recurring
  AND j.deleted_at IS NULL
  AND j.tenant_id IS NOT NULL AND j.company_id IS NOT NULL
  AND j.recurring_frequency IS NOT NULL
  AND j.recurring_next_date IS NOT NULL
  AND j.recurring_next_date <= $1::date + 1
  AND (j.recurring_end_date IS NULL OR j.recurring_next_date <= j.recurring_end_date)
  AND COALESCE(lower(j.status), '') NOT IN ('voided', 'void', 'reversed', 'cancelled')
  AND j.id > $2
ORDER BY j.id
LIMIT $3`

// RunDaily generates every period due by today on each company's calendar.
// Each template runs in its own transaction; one template's failure is logged
// and does not stop the others.
func (j *RecurringJournalJob) RunDaily(ctx context.Context) error {
	if j == nil || j.pool == nil {
		return nil
	}
	now := j.now()
	today := utcDay(now)
	// The due-template scan spans tenants by design; every write below runs
	// under the template's own tenant scope.
	scanCtx := tenant.BypassContext(ctx)
	enabled := map[string]bool{}
	var failed, generated int
	after := ""
	for {
		page, err := j.listDueTemplates(scanCtx, today, after)
		if err != nil {
			return fmt.Errorf("list due recurring journals: %w", err)
		}
		for _, tpl := range page {
			if j.pluginEnabled != nil {
				on, seen := enabled[tpl.TenantID]
				if !seen {
					on = j.pluginEnabled(ctx, tpl.TenantID, financePluginID)
					enabled[tpl.TenantID] = on
				}
				if !on {
					continue
				}
			}
			n, err := j.generateTemplate(ctx, tpl, tpl.companyDay(now))
			generated += n
			if err != nil {
				failed++
				logging.InfraEvent(ctx, slog.LevelError, "finance.recurring_journals.template_failed",
					logging.ErrorAttr(err),
					slog.String("tenant_id", tpl.TenantID),
					slog.String("company_id", tpl.CompanyID),
					slog.String("journal_id", tpl.ID),
				)
			}
		}
		if len(page) < recurringTemplatePageSize {
			break
		}
		after = page[len(page)-1].ID
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "finance.recurring_journals.run_completed",
		slog.String("day", today.Format(time.DateOnly)),
		slog.Int("journals_generated", generated),
		slog.Int("templates_failed", failed),
	)
	if failed > 0 {
		return fmt.Errorf("%d recurring journal template(s) failed", failed)
	}
	return nil
}

func (j *RecurringJournalJob) listDueTemplates(ctx context.Context, today time.Time, after string) ([]recurringTemplateRef, error) {
	rows, err := j.pool.Query(ctx, dueRecurringTemplatesSQL, today, after, recurringTemplatePageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []recurringTemplateRef
	for rows.Next() {
		var ref recurringTemplateRef
		if err := rows.Scan(&ref.ID, &ref.TenantID, &ref.CompanyID, &ref.Timezone); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

func (j *RecurringJournalJob) generateTemplate(ctx context.Context, tpl recurringTemplateRef, today time.Time) (int, error) {
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tpl.TenantID, CompanyID: tpl.CompanyID})
	var created int
	err := postgres.WithTx(scoped, j.pool, func(tx pgx.Tx) error {
		n, err := generateRecurringCopies(scoped, tx, tpl, today, j.newID)
		created = n
		return err
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}

const lockRecurringTemplateSQL = `
SELECT recurring_frequency, recurring_next_date, recurring_end_date,
       CASE WHEN raw_payload->>'recurring_anchor_day' ~ '^[0-9]{1,2}$' THEN (raw_payload->>'recurring_anchor_day')::int ELSE 0 END
FROM journals
WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3
  AND deleted_at IS NULL AND is_recurring
  AND recurring_frequency IS NOT NULL AND recurring_next_date IS NOT NULL
  AND COALESCE(lower(status), '') NOT IN ('voided', 'void', 'reversed', 'cancelled')
FOR UPDATE SKIP LOCKED`

// insertRecurringCopySQL copies the template as a draft for one period; the
// draft is numbered when it is posted (postJournal).
const insertRecurringCopySQL = `
INSERT INTO journals (
	id, tenant_id, company_id, status, raw_payload, journal_type, description, notes,
	total_debit, total_credit, entries, journal_date, is_auto_generated,
	is_recurring, recurring_source_id, recurring_period
)
SELECT $4::text, t.tenant_id, t.company_id, 'draft', COALESCE(t.raw_payload, '{}'::jsonb) - $7::text[],
	t.journal_type, t.description, t.notes, t.total_debit, t.total_credit, t.entries,
	$5::date, false, false, t.id, $6::date
FROM journals t
WHERE t.id = $1 AND t.tenant_id = $2::uuid AND t.company_id = $3
ON CONFLICT (tenant_id, company_id, recurring_source_id, recurring_period)
	WHERE recurring_source_id IS NOT NULL AND deleted_at IS NULL
DO NOTHING
RETURNING id`

const advanceRecurringTemplateSQL = `
UPDATE journals
SET recurring_next_date = $4::date, updated_at = NOW(), version = version + 1,
    raw_payload = jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{recurring_anchor_day}', to_jsonb($5::int))
WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3`

// generateRecurringCopies locks the template, creates a draft copy for each due
// period and advances recurring_next_date. A template locked by a concurrent
// edit is skipped until the next run.
func generateRecurringCopies(ctx context.Context, tx pgx.Tx, tpl recurringTemplateRef, today time.Time, newID func() string) (int, error) {
	var (
		freq string
		next pgtype.Date
		end  pgtype.Date
		// stored is the anchor day kept on the template, 0 before its first run.
		stored int
	)
	err := tx.QueryRow(ctx, lockRecurringTemplateSQL, tpl.ID, tpl.TenantID, tpl.CompanyID).Scan(&freq, &next, &end, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("lock recurring template: %w", err)
	}
	var endPtr *time.Time
	if end.Valid {
		endPtr = &end.Time
	}
	anchor := recurringAnchorDay(next.Time, stored)
	periods, newNext, err := dueRecurringPeriodsOn(next.Time, endPtr, freq, today, maxRecurringPeriodsPerRun, anchor)
	if err != nil {
		return 0, err
	}
	if len(periods) == 0 {
		return 0, nil
	}
	created := 0
	for _, period := range periods {
		copyID := newID()
		var insertedID string
		err := tx.QueryRow(ctx, insertRecurringCopySQL,
			tpl.ID, tpl.TenantID, tpl.CompanyID, copyID, period, period, recurringCopyDroppedPayloadKeys,
		).Scan(&insertedID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // this period was already generated
		}
		if err != nil {
			return 0, fmt.Errorf("insert recurring copy for %s: %w", period.Format(time.DateOnly), err)
		}
		created++
	}
	if _, err := tx.Exec(ctx, advanceRecurringTemplateSQL, tpl.ID, tpl.TenantID, tpl.CompanyID, newNext, anchor); err != nil {
		return 0, fmt.Errorf("advance recurring template: %w", err)
	}
	return created, nil
}
