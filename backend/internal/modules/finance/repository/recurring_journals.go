package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Recurring journals. A template journal carries
// is_recurring, recurring_frequency, recurring_next_date and an optional
// inclusive recurring_end_date. Once a day RecurringJournalJob, on one replica,
// copies every due template once per due period:
//   - "today" is the template company's calendar day (its timezone, UTC when
//     it has none); a period is due when it is <= today;
//   - a voided, reversed or cancelled template no longer recurs, unless it was
//     its own auto_reverse_on that reversed it (a month-end accrual);
//   - missed periods are caught up, at most maxRecurringPeriodsPerRun per
//     template per run (the rest follow on the next runs);
//   - a copy is a DRAFT dated the period (a user reviews and posts it, which
//     runs the normal balance/period/account checks), numbered from the
//     company's "journal" document series, and records recurring_source_id and
//     recurring_period — unique per (template, period), so a period is never
//     generated twice;
//   - a rule of the company may refuse a copy: then none of that template's
//     are written in this run, the template says why, and the next run tries
//     again (RecurringCopies);
//   - recurring_auto_post on a template that is itself posted marks its copies
//     to be posted by the schedule job in the same run (JournalScheduleJob);
//   - a copy reverses itself as its template does, counted from its own date,
//     and the last one posts recurring_last_amount when the template has one;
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
	"recurring_auto_post", "recurring_last_amount", "auto_reverse_on", "schedule_problem",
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

// recurringReversalDay is the day the copy dated period reverses, for a
// template dated journalDate that reverses on reverseOn: as many months later,
// on the same day of the month (a month end stays one), and never on or before
// the copy's own date.
func recurringReversalDay(journalDate, reverseOn, period time.Time) time.Time {
	journalDate, reverseOn, period = utcDay(journalDate), utcDay(reverseOn), utcDay(period)
	months := (reverseOn.Year()-journalDate.Year())*12 + int(reverseOn.Month()) - int(journalDate.Month())
	target := time.Date(period.Year(), period.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	day := min(recurringAnchorDay(reverseOn, 0), daysInMonth(target.Year(), target.Month()))
	out := time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, time.UTC)
	if !out.After(period) {
		return period.AddDate(0, 0, 1)
	}
	return out
}

// OneDebitOneCredit reports whether a journal's lines are one debit and one
// credit, so one amount says what both of them are.
func OneDebitOneCredit(lines []map[string]any) bool {
	debits, credits := 0, 0
	for _, line := range lines {
		if v, _ := conv.AsFloat64(line["debit"]); v > 0 {
			debits++
		}
		if v, _ := conv.AsFloat64(line["credit"]); v > 0 {
			credits++
		}
	}
	return len(lines) == 2 && debits == 1 && credits == 1
}

// entriesWithAmount is a two-line journal's entries (one debit, one credit)
// with amount on both; ok is false for any other journal.
func entriesWithAmount(raw []byte, amount float64) (out []byte, ok bool, err error) {
	var lines []map[string]any
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, false, fmt.Errorf("read journal entries: %w", err)
	}
	if !OneDebitOneCredit(lines) {
		return nil, false, nil
	}
	for _, line := range lines {
		for _, side := range []string{"debit", "credit"} {
			if v, _ := conv.AsFloat64(line[side]); v > 0 {
				line[side] = amount
			}
		}
	}
	out, err = json.Marshal(lines)
	return out, err == nil, err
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

// RecurringCopies is what the finance service does about the copies.
type RecurringCopies interface {
	// AnnounceScheduledCopy tells of a copy in the transaction that wrote it.
	AnnounceScheduledCopy(ctx context.Context, journalID string) error
	// ScheduledCopiesFailed keeps on the template why it was not copied. It
	// returns what is left for the job to report.
	ScheduledCopiesFailed(ctx context.Context, template types.ScheduledJournal, err error) error
}

// RecurringJournalJob generates the due periods of recurring journal templates
// across all tenants. Schedule it with jobs.RunDailyAt so one replica runs it.
type RecurringJournalJob struct {
	pool          db.Pool
	copies        RecurringCopies
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
	newID         func() string
}

// NewRecurringJournalJob builds the job. pluginEnabled, when set, skips
// tenants that do not have the finance plugin enabled.
func NewRecurringJournalJob(pool db.Pool, copies RecurringCopies, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *RecurringJournalJob {
	return &RecurringJournalJob{pool: pool, copies: copies, pluginEnabled: pluginEnabled, now: time.Now, newID: newRecurringCopyID}
}

// recurringTemplateLive is a journal (j) that may still repeat: not undone,
// other than by its own scheduled reversal, which leaves auto_reverse_on set.
const recurringTemplateLive = `(COALESCE(lower(j.status), '') NOT IN ('voided', 'void', 'reversed', 'cancelled')
       OR (lower(j.status) = 'reversed' AND j.auto_reverse_on IS NOT NULL))`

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
  AND ` + recurringTemplateLive + `
  AND j.id > $2
ORDER BY j.id
LIMIT $3`

// RunDaily generates every period due by today on each company's calendar.
// Each template runs in its own transaction; one template's failure is logged
// and does not stop the others.
func (j *RecurringJournalJob) RunDaily(ctx context.Context) error {
	if j == nil {
		return nil
	}
	return j.RunAt(ctx, j.now())
}

// RunAt is RunDaily as of now.
func (j *RecurringJournalJob) RunAt(ctx context.Context, now time.Time) error {
	if j == nil || j.pool == nil {
		return nil
	}
	today := utcDay(now)
	// The due-template scan spans tenants by design; every write below runs
	// under the template's own tenant scope.
	scanCtx := tenant.BypassContext(ctx)
	var failed, generated int
	after := ""
	for {
		page, err := j.listDueTemplates(scanCtx, today, after)
		if err != nil {
			return fmt.Errorf("list due recurring journals: %w", err)
		}
		for _, tpl := range page {
			if !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, tpl.TenantID, tpl.CompanyID, financePluginID) {
				continue
			}
			n, err := j.generateTemplate(ctx, tpl, tpl.companyDay(now))
			generated += n
			if err != nil {
				err = j.copies.ScheduledCopiesFailed(ctx, types.ScheduledJournal{JournalID: tpl.ID, TenantID: tpl.TenantID, CompanyID: tpl.CompanyID}, err)
			}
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
		n, err := j.generateRecurringCopies(scoped, tx, tpl, today)
		created = n
		return err
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}

const lockRecurringTemplateSQL = `
SELECT j.recurring_frequency, j.recurring_next_date, j.recurring_end_date, ` + recurringAnchorColumn + `,
       j.journal_date, j.auto_reverse_on, COALESCE(j.recurring_last_amount, 0)::float8, j.entries
FROM journals j
WHERE j.id = $1 AND j.tenant_id = $2::uuid AND j.company_id = $3
  AND j.deleted_at IS NULL AND j.is_recurring
  AND j.recurring_frequency IS NOT NULL AND j.recurring_next_date IS NOT NULL
  AND ` + recurringTemplateLive + `
FOR UPDATE SKIP LOCKED`

// recurringAnchorColumn reads the anchor day kept on a template (j), 0 when none.
const recurringAnchorColumn = `CASE WHEN j.raw_payload->>'recurring_anchor_day' ~ '^[0-9]{1,2}$' THEN (j.raw_payload->>'recurring_anchor_day')::int ELSE 0 END`

// insertRecurringCopySQL copies the template as a draft for one period; the
// draft is numbered when it is posted (postJournal). It keeps the template's
// author, who may not approve it either.
const insertRecurringCopySQL = `
INSERT INTO journals (
	id, tenant_id, company_id, status, raw_payload, journal_type, description, notes,
	total_debit, total_credit, entries, journal_date, is_auto_generated,
	is_recurring, recurring_source_id, recurring_period, created_by_id, auto_reverse_on, recurring_auto_post
)
SELECT $4::text, t.tenant_id, t.company_id, 'draft', COALESCE(t.raw_payload, '{}'::jsonb) - $7::text[],
	t.journal_type, t.description, t.notes,
	CASE WHEN $8::jsonb IS NULL THEN t.total_debit ELSE t.recurring_last_amount END,
	CASE WHEN $8::jsonb IS NULL THEN t.total_credit ELSE t.recurring_last_amount END,
	COALESCE($8::jsonb, t.entries),
	$5::date, false, false, t.id, $6::date, t.created_by_id, $9::date,
	t.recurring_auto_post AND lower(t.status) IN ('posted', 'reversed')
FROM journals t
WHERE t.id = $1 AND t.tenant_id = $2::uuid AND t.company_id = $3
ON CONFLICT (tenant_id, company_id, recurring_source_id, recurring_period)
	WHERE recurring_source_id IS NOT NULL AND deleted_at IS NULL
DO NOTHING
RETURNING id`

const advanceRecurringTemplateSQL = `
UPDATE journals
SET recurring_next_date = $4::date, schedule_problem = NULL, updated_at = NOW(), version = version + 1,
    raw_payload = jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{recurring_anchor_day}', to_jsonb($5::int))
WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3`

// keepRecurringCopySQL leaves a copy as the job wrote it: a field that a rule of
// the company filled in is no edit of a person's (CopiesToPost).
const keepRecurringCopySQL = `UPDATE journals SET updated_at = created_at WHERE id = $1 AND updated_at <> created_at`

// generateRecurringCopies locks the template, creates a draft copy for each due
// period and advances recurring_next_date. A template locked by a concurrent
// edit is skipped until the next run.
func (j *RecurringJournalJob) generateRecurringCopies(ctx context.Context, tx pgx.Tx, tpl recurringTemplateRef, today time.Time) (int, error) {
	var (
		freq string
		next pgtype.Date
		end  pgtype.Date
		// stored is the anchor day kept on the template, 0 before its first run.
		stored                 int
		journalDate, reverseOn pgtype.Date
		lastAmount             float64
		entries                []byte
	)
	err := tx.QueryRow(ctx, lockRecurringTemplateSQL, tpl.ID, tpl.TenantID, tpl.CompanyID).
		Scan(&freq, &next, &end, &stored, &journalDate, &reverseOn, &lastAmount, &entries)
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
		var copyEntries []byte
		if following, _ := advanceRecurringDateOn(period, freq, anchor); lastAmount > 0 && endPtr != nil && following.After(utcDay(*endPtr)) {
			changed, ok, err := entriesWithAmount(entries, lastAmount)
			if err != nil {
				return 0, err
			}
			if ok {
				copyEntries = changed
			}
		}
		reversal := pgtype.Date{}
		if reverseOn.Valid && journalDate.Valid {
			reversal = pgtype.Date{Time: recurringReversalDay(journalDate.Time, reverseOn.Time, period), Valid: true}
		}
		var insertedID string
		err := tx.QueryRow(ctx, insertRecurringCopySQL,
			tpl.ID, tpl.TenantID, tpl.CompanyID, j.newID(), period, period, recurringCopyDroppedPayloadKeys, copyEntries, reversal,
		).Scan(&insertedID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // this period was already generated
		}
		if err != nil {
			return 0, fmt.Errorf("insert recurring copy for %s: %w", period.Format(time.DateOnly), err)
		}
		if err := j.copies.AnnounceScheduledCopy(db.ContextWithTx(ctx, tx), insertedID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, keepRecurringCopySQL, insertedID); err != nil {
			return 0, fmt.Errorf("keep recurring copy for %s: %w", period.Format(time.DateOnly), err)
		}
		created++
	}
	if _, err := tx.Exec(ctx, advanceRecurringTemplateSQL, tpl.ID, tpl.TenantID, tpl.CompanyID, newNext, anchor); err != nil {
		return 0, fmt.Errorf("advance recurring template: %w", err)
	}
	return created, nil
}
