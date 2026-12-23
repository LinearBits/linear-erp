package payroll

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// payslipRecipientsPort tells other suites who a payroll run paid
// (payroll.payslips): its live, paid payslips whose employee has a login.
type payslipRecipientsPort struct {
	pool db.Pool
}

// NewPayslipRecipientsPort returns the payroll.payslips adapter over pool.
func NewPayslipRecipientsPort(pool db.Pool) plugincaps.PayrollPayslipsPort {
	return &payslipRecipientsPort{pool: pool}
}

func (p *payslipRecipientsPort) PayslipRecipients(ctx context.Context, companyID, payrollRunID string) ([]plugincaps.PayslipRecipient, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `SELECT p.id, e.user_id, p.period_start, p.period_end
		FROM payslips p JOIN employees e ON e.id = p.employee_id AND e.company_id = p.company_id
		WHERE p.payroll_run_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL AND p.status = 'paid'
		  AND coalesce(e.user_id, '') <> ''`, payrollRunID, companyID)
	if err != nil {
		return nil, fmt.Errorf("list payslip recipients: %w", err)
	}
	defer rows.Close()
	var out []plugincaps.PayslipRecipient
	for rows.Next() {
		var r plugincaps.PayslipRecipient
		if err := rows.Scan(&r.PayslipID, &r.UserID, &r.PeriodStart, &r.PeriodEnd); err != nil {
			return nil, fmt.Errorf("list payslip recipients: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list payslip recipients: %w", err)
	}
	return out, nil
}
