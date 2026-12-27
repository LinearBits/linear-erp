package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// entityEmployeeChange is a row of employee_changes, as the workflows of the
// company hear of it. The entity API does not serve it, so a rule stands before
// the actions instead: action.changeEmployeePay and action.changeEmployeeJob.
const entityEmployeeChange = "EmployeeChange"

const employeeChangeColumns = `c.id, c.employee_id, c.kind, c.source, c.effective_from, c.changes, c.previous,
	COALESCE(c.reason, ''), c.status, COALESCE(c.problem, ''), c.applied_at, c.created_at,
	COALESCE((SELECT u.full_name FROM workspace_members u WHERE u.id::text = c.created_by_id AND u.tenant_id = c.tenant_id), '')`

func scanEmployeeChange(row pgx.Row) (types.EmployeeChange, error) {
	var c types.EmployeeChange
	var day time.Time
	var changes, previous []byte
	if err := row.Scan(&c.ID, &c.EmployeeID, &c.Kind, &c.Source, &day, &changes, &previous,
		&c.Reason, &c.Status, &c.Problem, &c.AppliedAt, &c.CreatedAt, &c.CreatedByName); err != nil {
		return c, err
	}
	c.EffectiveFrom = day.Format(time.DateOnly)
	if err := json.Unmarshal(changes, &c.Changes); err != nil {
		return c, fmt.Errorf("employee change %s: %w", c.ID, err)
	}
	if len(previous) > 0 {
		if err := json.Unmarshal(previous, &c.Previous); err != nil {
			return c, fmt.Errorf("employee change %s: %w", c.ID, err)
		}
	}
	return c, nil
}

func (s *DefaultService) changesDB(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, s.deps.DB)
}

// lockEmployeeChanges serializes the changes of an employee. As in
// lockAttendance, writing the employee row makes the later of two concurrent
// transactions start again and see what the first one made.
func (s *DefaultService) lockEmployeeChanges(ctx context.Context, employeeID string) error {
	if err := lockKey(ctx, employeeChangesLockKey(employeeID)); err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	if _, err := s.changesDB(ctx).Exec(ctx, `UPDATE employees SET updated_at = updated_at
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3`, employeeID, scope.TenantID, scope.CompanyID); err != nil {
		return fmt.Errorf("lock employee changes: %w", err)
	}
	return nil
}

// employeeChanges lists an employee's changes, the latest day first.
func (s *DefaultService) employeeChanges(ctx context.Context, employeeID string) ([]types.EmployeeChange, error) {
	scope := tenant.FromContext(ctx)
	rows, err := s.changesDB(ctx).Query(ctx, `SELECT `+employeeChangeColumns+` FROM employee_changes c
		WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.employee_id = $3
		ORDER BY c.effective_from DESC, c.created_at DESC, c.id`, scope.TenantID, scope.CompanyID, employeeID)
	if err != nil {
		return nil, fmt.Errorf("list employee changes: %w", err)
	}
	defer rows.Close()
	var out []types.EmployeeChange
	for rows.Next() {
		c, err := scanEmployeeChange(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// changeByID reads one change of the company, locked when forUpdate is set.
func (s *DefaultService) changeByID(ctx context.Context, id string, forUpdate bool) (*types.EmployeeChange, error) {
	scope := tenant.FromContext(ctx)
	query := `SELECT ` + employeeChangeColumns + ` FROM employee_changes c
		WHERE c.id = $1 AND c.tenant_id = $2::uuid AND c.company_id = $3`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	c, err := scanEmployeeChange(s.changesDB(ctx).QueryRow(ctx, query, id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("EmployeeChange", id)
	}
	if err != nil {
		return nil, fmt.Errorf("read employee change: %w", err)
	}
	return &c, nil
}

func (s *DefaultService) insertChange(ctx context.Context, scope tenant.Scope, c types.EmployeeChange) error {
	changes, err := json.Marshal(c.Changes)
	if err != nil {
		return err
	}
	var previous []byte
	var appliedAt any
	if c.Status == types.EmployeeChangeApplied {
		if previous, err = json.Marshal(c.Previous); err != nil {
			return err
		}
		appliedAt = s.deps.Now(ctx).UTC()
	}
	var row map[string]any
	if err := s.changesDB(ctx).QueryRow(ctx, `INSERT INTO employee_changes
			(id, tenant_id, company_id, employee_id, kind, source, effective_from, changes, previous, reason, status, applied_at, created_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7::date, $8::jsonb, $9::jsonb, NULLIF($10, ''), $11, $12, NULLIF($13, ''))
		RETURNING to_jsonb(employee_changes)`,
		c.ID, scope.TenantID, scope.CompanyID, c.EmployeeID, c.Kind, c.Source, c.EffectiveFrom, changes, previous, c.Reason,
		c.Status, appliedAt, strings.TrimSpace(scope.UserID)).Scan(&row); err != nil {
		return fmt.Errorf("record employee change: %w", err)
	}
	return crud.PublishCreated(tenant.WithRowScope(ctx, row), entityEmployeeChange, c.ID, row)
}

// announceChangeMove tells what became of a planned change.
func announceChangeMove(ctx context.Context, row map[string]any) error {
	return crud.PublishStatusChange(tenant.WithRowScope(ctx, row), entityEmployeeChange, conv.AsString(row["id"]),
		map[string]any{"status": types.EmployeeChangeScheduled}, row)
}

func (s *DefaultService) markChangeApplied(ctx context.Context, id string, previous map[string]any) error {
	raw, err := json.Marshal(previous)
	if err != nil {
		return err
	}
	var row map[string]any
	err = s.changesDB(ctx).QueryRow(ctx, `UPDATE employee_changes
		SET status = 'applied', applied_at = $3, previous = $4::jsonb, problem = NULL, updated_at = now()
		WHERE id = $1 AND tenant_id = $2::uuid AND status = 'scheduled'
		RETURNING to_jsonb(employee_changes)`,
		id, tenant.FromContext(ctx).TenantID, s.deps.Now(ctx).UTC(), raw).Scan(&row)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict("this change was applied or cancelled meanwhile")
	}
	if err != nil {
		return fmt.Errorf("mark employee change applied: %w", err)
	}
	return announceChangeMove(ctx, row)
}

func (s *DefaultService) noteChangeProblem(ctx context.Context, id, problem string) error {
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var row map[string]any
		err := s.changesDB(txCtx).QueryRow(txCtx, `UPDATE employee_changes SET problem = $3, updated_at = now()
			WHERE id = $1 AND tenant_id = $2::uuid AND status = 'scheduled' AND problem IS DISTINCT FROM $3
			RETURNING to_jsonb(employee_changes)`,
			id, tenant.FromContext(txCtx).TenantID, problem).Scan(&row)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("note why an employee change waits: %w", err)
		}
		return crud.PublishUpdated(tenant.WithRowScope(txCtx, row), entityEmployeeChange, id, nil, row)
	})
}

// cancelChanges withdraws an employee's planned changes: one by id, or every one
// that starts after a day (YYYY-MM-DD).
func (s *DefaultService) cancelChanges(ctx context.Context, employeeID, id, after, why string) error {
	scope := tenant.FromContext(ctx)
	rows, err := s.changesDB(ctx).Query(ctx, `UPDATE employee_changes
		SET status = 'cancelled', problem = NULLIF($6, ''), updated_by_id = NULLIF($7, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND employee_id = $3 AND status = 'scheduled'
			AND ($4 = '' OR id = $4) AND ($5 = '' OR effective_from > NULLIF($5, '')::date)
		RETURNING to_jsonb(employee_changes)`,
		scope.TenantID, scope.CompanyID, employeeID, id, after, why, strings.TrimSpace(scope.UserID))
	if err != nil {
		return fmt.Errorf("cancel employee changes: %w", err)
	}
	cancelled, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil {
		return fmt.Errorf("cancel employee changes: %w", err)
	}
	for _, row := range cancelled {
		if err := announceChangeMove(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// changeNames are the names of the departments and managers the changes mention.
func (s *DefaultService) changeNames(ctx context.Context, changes []types.EmployeeChange) (map[string]string, error) {
	out := map[string]string{}
	var ids []string
	for _, c := range changes {
		for _, values := range []map[string]any{c.Changes, c.Previous} {
			for _, field := range []string{"department_id", "manager_id"} {
				if id := conv.AsString(values[field]); id != "" {
					ids = append(ids, id)
				}
			}
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := s.changesDB(ctx).Query(ctx, `
		SELECT id, COALESCE(name, '') FROM departments WHERE tenant_id = $1::uuid AND company_id = $2 AND id = ANY($3::text[])
		UNION ALL
		SELECT id, COALESCE(full_name, '') FROM employees WHERE tenant_id = $1::uuid AND company_id = $2 AND id = ANY($3::text[])`,
		scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, fmt.Errorf("read department and manager names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}
