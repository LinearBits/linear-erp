package workflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ScheduledTrigger binds a cron expression to a workflow.
type ScheduledTrigger struct {
	WorkflowID         string    `json:"workflowId"`
	ScheduleExpression string    `json:"scheduleExpression"`
	Active             bool      `json:"active"`
	TenantID           string    `json:"-"`
	CompanyID          string    `json:"-"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// ActiveScheduledJob is a schedule the scheduler must run.
type ActiveScheduledJob struct {
	WorkflowID         string
	ScheduleExpression string
	TenantID           string
	CompanyID          string
	// Timezone is the IANA zone of the schedule: the trigger node's own
	// "timezone" input, else the company's ("" = UTC).
	Timezone string
	// LastFiredAt is the last tick a replica claimed (zero: none yet) and
	// ChangedAt when the workflow was last saved or switched on.
	LastFiredAt time.Time
	ChangedAt   time.Time
}

// scheduleTimezoneSQL resolves the zone a workflow's schedule is evaluated in,
// given workflows aliased w and companies aliased c: the "timezone" input of
// its receive-scheduled-trigger node, else the company timezone, else the
// empty string (UTC).
const scheduleTimezoneSQL = `COALESCE(
		NULLIF(btrim(jsonb_path_query_first(w.data,
			'$.nodes[*] ? (@.type == "receive-scheduled-trigger").inputs[*] ? (@.name == "timezone").value') #>> '{}'), ''),
		c.timezone, '')`

func (r *Repository) UpsertScheduledTrigger(ctx context.Context, t *ScheduledTrigger) error {
	// workflow_id is the sole primary key on
	// workflow_scheduled_triggers, so ON CONFLICT (workflow_id) alone let a
	// caller in another company repoint or disable this workflow's cron
	// schedule just by knowing its id. Guard the conflict update to only
	// fire when the existing row already belongs to the caller's
	// tenant/company; otherwise the statement affects zero rows.
	const q = `INSERT INTO workflow_scheduled_triggers
		(workflow_id, tenant_id, company_id, schedule_expression, active, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (workflow_id) DO UPDATE SET
			schedule_expression = EXCLUDED.schedule_expression,
			active = EXCLUDED.active,
			updated_at = EXCLUDED.updated_at
		WHERE workflow_scheduled_triggers.tenant_id = EXCLUDED.tenant_id
		  AND workflow_scheduled_triggers.company_id = EXCLUDED.company_id`
	ct, err := r.querier(ctx).Exec(ctx, q,
		t.WorkflowID, t.TenantID, t.CompanyID, t.ScheduleExpression, t.Active, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert scheduled trigger: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return apperr.NotFoundMsg("this workflow's schedule belongs to another company")
	}
	return nil
}

func (r *Repository) DeleteScheduledTrigger(ctx context.Context, workflowID string) error {
	scope := tenant.FromContext(ctx)
	const q = `DELETE FROM workflow_scheduled_triggers WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3`
	_, err := r.querier(ctx).Exec(ctx, q, workflowID, scope.TenantID, scope.CompanyID)
	return err
}

// ListActiveScheduledTriggers returns every schedule that should be running,
// across tenants (the scheduler calls it from a platform context): the
// enabled workflows of companies that are still in business. A company that
// was deactivated, archived or deleted, or whose workspace was, runs nothing
// on its own any more; the scheduler drops its jobs at the next reconcile.
func (r *Repository) ListActiveScheduledTriggers(ctx context.Context) ([]ActiveScheduledJob, error) {
	const q = `SELECT st.workflow_id, st.schedule_expression, st.tenant_id, st.company_id,
			` + scheduleTimezoneSQL + `,
			st.last_fired_at, w.updated_at
		FROM workflow_scheduled_triggers st
		INNER JOIN workflows w ON w.id = st.workflow_id AND w.deleted_at IS NULL
		INNER JOIN companies c ON c.id = st.company_id AND c.tenant_id = st.tenant_id
			AND c.deleted_at IS NULL AND c.is_active IS TRUE AND c.archived IS NOT TRUE
		INNER JOIN tenants t ON t.id = st.tenant_id AND t.deleted_at IS NULL AND t.is_active IS TRUE
		WHERE st.active = true AND w.enabled = true`
	rows, err := r.querier(ctx).Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list active scheduled triggers: %w", err)
	}
	defer rows.Close()
	var out []ActiveScheduledJob
	for rows.Next() {
		var j ActiveScheduledJob
		var lastFiredAt, changedAt *time.Time
		if err := rows.Scan(&j.WorkflowID, &j.ScheduleExpression, &j.TenantID, &j.CompanyID, &j.Timezone, &lastFiredAt, &changedAt); err != nil {
			return nil, err
		}
		if lastFiredAt != nil {
			j.LastFiredAt = *lastFiredAt
		}
		if changedAt != nil {
			j.ChangedAt = *changedAt
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ScheduledTriggerState is a workflow's schedule row with the timezone it
// resolves to and whether the scheduler is running it.
type ScheduledTriggerState struct {
	ScheduleExpression string
	Timezone           string
	// Active is true when the trigger row is active and the workflow enabled.
	Active      bool
	LastFiredAt *time.Time
}

// GetScheduledTrigger returns the schedule of one workflow in the caller's
// tenant and company, or errNotFound when it has none.
func (r *Repository) GetScheduledTrigger(ctx context.Context, workflowID string) (*ScheduledTriggerState, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT st.schedule_expression, ` + scheduleTimezoneSQL + `,
			st.active AND w.enabled, st.last_fired_at
		FROM workflow_scheduled_triggers st
		INNER JOIN workflows w ON w.id = st.workflow_id AND w.deleted_at IS NULL
		LEFT JOIN companies c ON c.id = st.company_id AND c.tenant_id = st.tenant_id
		WHERE st.workflow_id = $1 AND st.tenant_id = $2 AND st.company_id = $3`
	var st ScheduledTriggerState
	err := r.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID).
		Scan(&st.ScheduleExpression, &st.Timezone, &st.Active, &st.LastFiredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get scheduled trigger: %w", err)
	}
	return &st, nil
}

// ScheduleTimezone returns the IANA zone a workflow's schedule is evaluated
// in: its trigger node's timezone, else the company's ("" when neither is set).
func (r *Repository) ScheduleTimezone(ctx context.Context, workflowID, tenantID, companyID string) (string, error) {
	const q = `SELECT ` + scheduleTimezoneSQL + `
		FROM workflows w
		LEFT JOIN companies c ON c.id = w.company_id AND c.tenant_id = w.tenant_id
		WHERE w.id = $1 AND w.tenant_id = $2 AND w.company_id = $3 AND w.deleted_at IS NULL`
	var tz string
	err := r.querier(ctx).QueryRow(ctx, q, workflowID, tenantID, companyID).Scan(&tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("resolve schedule timezone: %w", err)
	}
	return tz, nil
}

// CompanyTimezone returns the company's IANA timezone name ("" when unset).
func (r *Repository) CompanyTimezone(ctx context.Context, tenantID, companyID string) (string, error) {
	var tz string
	err := r.querier(ctx).QueryRow(ctx,
		`SELECT COALESCE(timezone, '') FROM companies WHERE id = $1 AND tenant_id = $2`,
		companyID, tenantID,
	).Scan(&tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return tz, err
}

// CompanyLocale is the company's IANA timezone and base currency in one read,
// each "" when the company has none on file.
func (r *Repository) CompanyLocale(ctx context.Context, tenantID, companyID string) (timezone, currency string, err error) {
	err = r.querier(ctx).QueryRow(ctx,
		`SELECT COALESCE(timezone, ''), COALESCE(currency, '') FROM companies WHERE id = $1 AND tenant_id = $2`,
		companyID, tenantID,
	).Scan(&timezone, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return timezone, currency, err
}

// ClaimScheduledRun claims one cron tick for a workflow: it advances
// last_fired_at to fireAt only when no replica has claimed this (or a later)
// tick yet. Returns true for the single caller that should run the workflow.
func (r *Repository) ClaimScheduledRun(ctx context.Context, workflowID, tenantID, companyID string, fireAt time.Time) (bool, error) {
	ct, err := r.querier(ctx).Exec(ctx, `UPDATE workflow_scheduled_triggers
		SET last_fired_at = $2
		WHERE workflow_id = $1 AND tenant_id = $3 AND company_id = $4 AND active = true
		  AND (last_fired_at IS NULL OR last_fired_at < $2)`,
		workflowID, fireAt, tenantID, companyID)
	if err != nil {
		return false, fmt.Errorf("claim scheduled run: %w", err)
	}
	return ct.RowsAffected() == 1, nil
}
