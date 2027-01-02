package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Employee salary types (employees.salary_type): salary is a monthly amount,
// a yearly one, or hourly_rate is paid per approved timesheet hour.
const (
	salaryTypeAnnual = "annual"
	salaryTypeHourly = "hourly"
)

// workCalendar is the company's weekend and holidays, from HR.
type workCalendar = plugincaps.WorkCalendar

func (s *Service) ContextWithOp(ctx context.Context, operation string) context.Context {
	return logging.WithOperation(ctx, "payroll", operation)
}

func (s *Service) withTx(ctx context.Context, fn db.TxFunc) error {
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, fn)
}

// companyCalendar is the company's weekend and holidays in [from, to] as HR
// keeps them: unpaid leave is docked on the days leave is charged on.
func (s *Service) companyCalendar(ctx context.Context, tenantID, companyID string, from, to time.Time) (workCalendar, error) {
	port, err := pluginkit.NewPort(s.deps.Registry, pluginkit.HRCalendarCapability).Resolve(ctx)
	if err != nil {
		return workCalendar{}, fmt.Errorf("company work calendar: %w", err)
	}
	return port.CompanyWorkCalendar(ctx, tenantID, companyID, from, to)
}

// refuseOffPeriodRun refuses a run that is not exactly one of the company's
// pay periods (when the company turned that rule on).
func (s *Service) refuseOffPeriodRun(ctx context.Context, tenantID, companyID string, period payrollPeriod) error {
	port, err := pluginkit.NewPort(s.deps.Registry, pluginkit.HRCalendarCapability).Resolve(ctx)
	if err != nil {
		return fmt.Errorf("company pay period: %w", err)
	}
	start, end, err := port.CompanyPayPeriod(ctx, tenantID, companyID, period.start)
	if err != nil {
		return err
	}
	if !start.Equal(period.start) || !end.Equal(period.end) {
		return apperr.Validation(fmt.Sprintf("payroll runs must cover one pay period: the period starting %s is %s to %s",
			period.start.Format(time.DateOnly), start.Format(time.DateOnly), end.Format(time.DateOnly)))
	}
	return nil
}

// ownEmployeeID is the caller's employee record in the current company.
func (s *Service) ownEmployeeID(ctx context.Context) (string, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || scope.CompanyID == "" {
		return "", apperr.Forbidden("this requires a signed-in user in a company")
	}
	rows, _, err := s.deps.CRUD.List(ctx, "Employee", map[string]any{
		"user_id": scope.UserID, "company_id": scope.CompanyID, "tenant_id": scope.TenantID, "__skip_total": true,
	}, 2, 0)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if mapString(row, "user_id") == scope.UserID && mapString(row, "company_id") == scope.CompanyID {
			return mapString(row, "id"), nil
		}
	}
	if scopedID := strings.TrimSpace(scope.EmployeeID); scopedID != "" {
		row, err := s.deps.CRUD.Get(ctx, "Employee", scopedID)
		if err != nil && !apperr.IsNotFound(err) {
			return "", err
		}
		if row != nil {
			archived, _ := row["archived"].(bool)
			linkedUser := strings.TrimSpace(mapString(row, "user_id"))
			if !archived &&
				mapString(row, "company_id") == scope.CompanyID &&
				mapString(row, "tenant_id") == scope.TenantID &&
				(linkedUser == "" || linkedUser == scope.UserID) {
				return mapString(row, "id"), nil
			}
		}
	}
	return "", apperr.Validation("your user is not linked to an employee record in this company")
}

// lockKey serializes a critical section on key: the transaction-scoped
// advisory lock is held until the caller's transaction ends.
func lockKey(ctx context.Context, key string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return apperr.Internal("payroll lock "+key+" requires a database transaction", nil)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return fmt.Errorf("lock %s: %w", key, err)
	}
	return nil
}
