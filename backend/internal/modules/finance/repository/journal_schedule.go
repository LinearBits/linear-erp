package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ValidRecurringFrequency reports whether the recurring journal job knows freq.
func ValidRecurringFrequency(freq string) bool {
	_, ok := recurringFrequencyMonths(freq)
	return ok
}

// RecurringScheduleAnchor is the day of the month a schedule keeps to when its
// next date is set to next. The date it had keeps the anchor it had; a new
// date takes the journal's own day when it is that day in a shorter month (a
// journal of the 30th repeated on 28 February stays on the 30th), and its own
// day otherwise.
func RecurringScheduleAnchor(next, journalDate time.Time, previous *time.Time, stored int) int {
	if previous != nil && utcDay(*previous).Equal(utcDay(next)) {
		return recurringAnchorDay(next, stored)
	}
	return recurringAnchorDay(next, recurringAnchorDay(journalDate, 0))
}

// RecurringDates are the first limit dates of a schedule from next to end.
func RecurringDates(next time.Time, end *time.Time, freq string, anchor, limit int) []time.Time {
	out, _, err := dueRecurringPeriodsOn(next, end, freq, time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), limit, anchor)
	if err != nil {
		return nil
	}
	return out
}

func datePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	return &d.Time
}

func dateArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.DateOnly)
}

const journalScheduleColumns = `
	j.id, COALESCE(j.journal_number, ''), COALESCE(j.description, ''), COALESCE(lower(j.status), ''),
	j.journal_date, COALESCE(j.total_debit, 0)::float8, j.entries,
	(COALESCE(j.dedupe_key, '') <> '' OR j.is_auto_generated), COALESCE(j.recurring_source_id, ''),
	j.is_recurring, COALESCE(j.recurring_frequency, ''), j.recurring_next_date, j.recurring_end_date,
	j.recurring_auto_post, COALESCE(j.recurring_last_amount, 0)::float8, j.auto_reverse_on,
	COALESCE(j.schedule_problem, ''),
	(SELECT MAX(c.recurring_period) FROM journals c
	 WHERE c.tenant_id = j.tenant_id AND c.company_id = j.company_id AND c.recurring_source_id = j.id
	   AND c.deleted_at IS NULL),
	` + recurringAnchorColumn

func scanJournalSchedule(row pgx.Row) (*financetypes.JournalSchedule, error) {
	var s financetypes.JournalSchedule
	var date, next, end, reverse, last pgtype.Date
	if err := row.Scan(
		&s.JournalID, &s.JournalNumber, &s.Description, &s.Status, &date, &s.Amount, &s.Entries,
		&s.SystemPosting, &s.SourceID, &s.Recurring, &s.Frequency, &next, &end,
		&s.AutoPost, &s.LastAmount, &reverse, &s.Problem, &last, &s.Anchor,
	); err != nil {
		return nil, err
	}
	s.JournalDate, s.NextDate, s.EndDate = date.Time, datePtr(next), datePtr(end)
	s.AutoReverseOn, s.LastWritten = datePtr(reverse), datePtr(last)
	return &s, nil
}

// LockJournalSchedule reads a journal's schedule under a row lock (nil when
// the company has no such journal).
func (r *PostgresRepository) LockJournalSchedule(ctx context.Context, tenantID, companyID, journalID string) (*financetypes.JournalSchedule, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	s, err := scanJournalSchedule(r.Querier(ctx).QueryRow(ctx, `SELECT `+journalScheduleColumns+`
		FROM journals j
		WHERE j.id = $1 AND j.tenant_id = $2::uuid AND j.company_id = $3 AND j.deleted_at IS NULL
		FOR UPDATE OF j`, journalID, tenantID, companyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// updateJournalSchedule runs an update of one journal ($1) of the company ($2, $3).
func (r *PostgresRepository) updateJournalSchedule(ctx context.Context, tenantID, companyID, journalID, sql string, args ...any) (int64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	tag, err := r.Querier(ctx).Exec(ctx, sql, append([]any{journalID, tenantID, companyID}, args...)...)
	return tag.RowsAffected(), err
}

// SaveJournalRecurrence writes the repeat of a locked journal and its anchor day.
func (r *PostgresRepository) SaveJournalRecurrence(ctx context.Context, tenantID, companyID string, s *financetypes.JournalSchedule) error {
	n, err := r.updateJournalSchedule(ctx, tenantID, companyID, s.JournalID, `
		UPDATE journals SET is_recurring = true, recurring_frequency = $4, recurring_next_date = $5::date,
			recurring_end_date = $6::date, recurring_auto_post = $7, recurring_last_amount = NULLIF($8::float8, 0)::numeric(14,4),
			raw_payload = jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{recurring_anchor_day}', to_jsonb($9::int)),
			updated_at = NOW(), version = version + 1
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL`,
		s.Frequency, dateArg(s.NextDate), dateArg(s.EndDate), s.AutoPost, s.LastAmount, s.Anchor)
	if err == nil && n != 1 {
		return fmt.Errorf("journal %s is gone", s.JournalID)
	}
	return err
}

// ClearJournalRecurrence stops a journal's repeat, and leaves the copies still
// waiting to be posted by the job as ordinary drafts.
func (r *PostgresRepository) ClearJournalRecurrence(ctx context.Context, tenantID, companyID, journalID string) error {
	if _, err := r.updateJournalSchedule(ctx, tenantID, companyID, journalID, `
		UPDATE journals SET is_recurring = false, recurring_frequency = NULL, recurring_next_date = NULL,
			recurring_end_date = NULL, recurring_auto_post = false, recurring_last_amount = NULL,
			raw_payload = COALESCE(raw_payload, '{}'::jsonb) - 'recurring_anchor_day',
			updated_at = NOW(), version = version + 1
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL`); err != nil {
		return err
	}
	_, err := r.updateJournalSchedule(ctx, tenantID, companyID, journalID, `
		UPDATE journals SET recurring_auto_post = false, updated_at = NOW(), version = version + 1
		WHERE recurring_source_id = $1 AND tenant_id = $2::uuid AND company_id = $3
		  AND recurring_auto_post AND status = 'draft' AND deleted_at IS NULL`)
	return err
}

// SaveJournalReversalDay sets, or with nil clears, the day a journal reverses itself.
func (r *PostgresRepository) SaveJournalReversalDay(ctx context.Context, tenantID, companyID, journalID string, day *time.Time) error {
	_, err := r.updateJournalSchedule(ctx, tenantID, companyID, journalID, `
		UPDATE journals SET auto_reverse_on = $4::date, schedule_problem = NULL, updated_at = NOW(), version = version + 1
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL`, dateArg(day))
	return err
}

// ClaimScheduledPost takes a copy the job is about to post, in the posting
// transaction. It is false when a person has edited, posted or cancelled the
// copy since the job wrote it: what they changed is theirs to post.
func (r *PostgresRepository) ClaimScheduledPost(ctx context.Context, tenantID, companyID, journalID string) (bool, error) {
	n, err := r.updateJournalSchedule(ctx, tenantID, companyID, journalID, `
		UPDATE journals SET recurring_auto_post = false, schedule_problem = NULL
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL
		  AND status = 'draft' AND recurring_auto_post AND recurring_source_id IS NOT NULL
		  AND updated_at = created_at`)
	return n == 1, err
}

// SaveScheduleProblem records why the job could not post or reverse a journal.
// A copy it could not post is left to a person; a reversal is tried again.
func (r *PostgresRepository) SaveScheduleProblem(ctx context.Context, tenantID, companyID, journalID, problem string) error {
	_, err := r.updateJournalSchedule(ctx, tenantID, companyID, journalID, `
		UPDATE journals SET schedule_problem = $4,
			recurring_auto_post = recurring_auto_post AND recurring_source_id IS NULL, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL
		  AND schedule_problem IS DISTINCT FROM $4`, problem)
	return err
}

// Which journals each list of the schedules holds, and in what order.
const (
	repeatingJournalsWhere = `j.is_recurring AND j.recurring_frequency IS NOT NULL AND j.recurring_next_date IS NOT NULL
		AND ` + recurringTemplateLive + ` ORDER BY j.recurring_next_date, j.id`
	unpostedCopiesWhere   = `j.recurring_source_id IS NOT NULL AND lower(j.status) IN ('draft', 'pending') ORDER BY j.journal_date, j.id`
	waitingReversalsWhere = `j.auto_reverse_on IS NOT NULL AND j.status = 'posted' ORDER BY j.auto_reverse_on, j.id`
)

// JournalSchedules lists a company's repeating journals, the copies not posted
// yet, and the posted journals waiting to reverse themselves, each at most limit.
func (r *PostgresRepository) JournalSchedules(ctx context.Context, tenantID, companyID string, limit int) (repeating, unposted, reversals []*financetypes.JournalSchedule, err error) {
	if err = r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, nil, nil, err
	}
	for _, list := range []struct {
		where string
		into  *[]*financetypes.JournalSchedule
	}{
		{repeatingJournalsWhere, &repeating}, {unpostedCopiesWhere, &unposted}, {waitingReversalsWhere, &reversals},
	} {
		if *list.into, err = r.journalSchedulesWhere(ctx, tenantID, companyID, list.where, limit); err != nil {
			return nil, nil, nil, err
		}
	}
	return repeating, unposted, reversals, nil
}

func (r *PostgresRepository) journalSchedulesWhere(ctx context.Context, tenantID, companyID, where string, limit int) ([]*financetypes.JournalSchedule, error) {
	rows, err := r.Querier(ctx).Query(ctx, `SELECT `+journalScheduleColumns+`
		FROM journals j
		WHERE j.tenant_id = $1::uuid AND j.company_id = $2 AND j.deleted_at IS NULL AND `+where+`
		LIMIT $3`, tenantID, companyID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*financetypes.JournalSchedule
	for rows.Next() {
		s, err := scanJournalSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// scheduledJournalPage is how many journals the schedule job reads at a time.
const scheduledJournalPage = 200

const activeCompanyJoin = `
	JOIN tenants t ON t.id = j.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
	JOIN companies co ON co.id = j.company_id AND co.tenant_id = j.tenant_id
	  AND co.deleted_at IS NULL AND COALESCE(co.is_active, true) AND NOT COALESCE(co.archived, false)`

// CopiesToPost lists, across tenants and oldest first, the copies the
// recurring job marked to be posted.
func CopiesToPost(ctx context.Context, pool db.Pool, visit func(financetypes.ScheduledJournal)) error {
	return scheduledJournals(ctx, pool, `
		SELECT j.id, j.tenant_id::text, j.company_id, COALESCE(co.timezone, ''), j.journal_date
		FROM journals j`+activeCompanyJoin+`
		WHERE j.recurring_auto_post AND j.recurring_source_id IS NOT NULL AND j.status = 'draft' AND j.deleted_at IS NULL
		  AND j.updated_at = j.created_at AND (j.journal_date, j.id) > ($1::date, $2)
		ORDER BY j.journal_date, j.id LIMIT $3`, visit)
}

// ReversalsDue lists, across tenants and oldest first, the posted journals
// whose own reversal day is on or before day.
func ReversalsDue(ctx context.Context, pool db.Pool, day time.Time, visit func(financetypes.ScheduledJournal)) error {
	return scheduledJournals(ctx, pool, `
		SELECT j.id, j.tenant_id::text, j.company_id, COALESCE(co.timezone, ''), j.auto_reverse_on
		FROM journals j`+activeCompanyJoin+`
		WHERE j.auto_reverse_on IS NOT NULL AND j.status = 'posted' AND j.deleted_at IS NULL
		  AND j.auto_reverse_on <= $4::date AND (j.auto_reverse_on, j.id) > ($1::date, $2)
		ORDER BY j.auto_reverse_on, j.id LIMIT $3`, visit, day.Format(time.DateOnly))
}

func scheduledJournals(ctx context.Context, pool db.Pool, sql string, visit func(financetypes.ScheduledJournal), args ...any) error {
	afterDay, afterID := "0001-01-01", ""
	for {
		page, err := scheduledJournalsPage(ctx, pool, sql, append([]any{afterDay, afterID, scheduledJournalPage}, args...))
		if err != nil {
			return err
		}
		for _, s := range page {
			visit(s)
		}
		if len(page) < scheduledJournalPage {
			return nil
		}
		last := page[len(page)-1]
		afterDay, afterID = last.Day.Format(time.DateOnly), last.JournalID
	}
}

func scheduledJournalsPage(ctx context.Context, pool db.Pool, sql string, args []any) ([]financetypes.ScheduledJournal, error) {
	rows, err := pool.Query(tenant.BypassContext(ctx), sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.ScheduledJournal
	for rows.Next() {
		var s financetypes.ScheduledJournal
		var day pgtype.Date
		if err := rows.Scan(&s.JournalID, &s.TenantID, &s.CompanyID, &s.Timezone, &day); err != nil {
			return nil, err
		}
		s.Day = day.Time
		out = append(out, s)
	}
	return out, rows.Err()
}
