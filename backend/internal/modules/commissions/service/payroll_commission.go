package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Commission paid with payroll (commissions.payroll). A run puts the approved
// entries of an employee on one pay item. From then on the payslip pays them,
// so they are neither paid out on their own nor voided until that item is
// cancelled; what a return, a void or a credit note takes back meanwhile is an
// entry of its own for a later run.

const payrollPaymentMethod = "payroll"

type unpaidEntry struct {
	id, employeeID, approvedBy string
	amount                     float64
	earned, created            *time.Time
	approvedAt                 time.Time
}

// earnedOn is the day the entry was earned; one written before entries kept that
// day was earned the day it was made.
func (e unpaidEntry) earnedOn(loc *time.Location) time.Time {
	if e.earned != nil {
		return *e.earned
	}
	if e.created != nil {
		return companyday.Date(*e.created, loc)
	}
	return time.Time{}
}

// ClaimCommission implements plugincaps.CommissionPayrollPort.
func (s *Service) ClaimCommission(ctx context.Context, employeeIDs []string, upTo time.Time, write func(context.Context, plugincaps.CommissionDue) (string, error)) error {
	if len(employeeIDs) == 0 {
		return nil
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, s.deps.DB)
	rows, err := q.Query(ctx, `
		SELECT id, employee_id, commission_amount::float8, COALESCE(approved_by, ''), approved_at, earned_date, created_at
		FROM commission_entries
		WHERE tenant_id = $1::uuid AND company_id = $2 AND employee_id = ANY ($3)
			AND status = 'approved' AND payroll_item_id IS NULL AND deleted_at IS NULL
		ORDER BY employee_id, id
		FOR UPDATE`, scope.TenantID, scope.CompanyID, employeeIDs)
	if err != nil {
		return fmt.Errorf("list commission to pay: %w", err)
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (unpaidEntry, error) {
		var e unpaidEntry
		var approved *time.Time
		err := row.Scan(&e.id, &e.employeeID, &e.amount, &e.approvedBy, &approved, &e.earned, &e.created)
		if approved != nil {
			e.approvedAt = *approved
		}
		return e, err
	})
	if err != nil {
		return fmt.Errorf("list commission to pay: %w", err)
	}
	loc := companyday.Location(ctx, s.deps.CRUD, scope.CompanyID)
	entries = slices.DeleteFunc(entries, func(e unpaidEntry) bool { return e.earnedOn(loc).After(upTo) })
	for start := 0; start < len(entries); {
		end := start
		for end < len(entries) && entries[end].employeeID == entries[start].employeeID {
			end++
		}
		if err := claimEntries(ctx, q, scope, entries[start:end], loc, decimals, write); err != nil {
			return err
		}
		start = end
	}
	return nil
}

// claimEntries puts one employee's entries on a pay item. Entries that add up
// to nothing, or to money to take back, wait for commission that covers them.
func claimEntries(ctx context.Context, q db.DBTX, scope tenant.Scope, entries []unpaidEntry, loc *time.Location, decimals int, write func(context.Context, plugincaps.CommissionDue) (string, error)) error {
	due := plugincaps.CommissionDue{EmployeeID: entries[0].employeeID}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.id
		// Each entry was booked rounded, so the item is the sum of what is owed
		// in the ledger.
		due.Amount += money.Round(e.amount, decimals)
		if day := e.earnedOn(loc); day.After(due.EarnedOn) {
			due.EarnedOn = day
		}
		if e.approvedAt.After(due.ApprovedAt) {
			due.ApprovedAt, due.ApprovedBy = e.approvedAt, e.approvedBy
		}
	}
	due.Amount = money.Round(due.Amount, decimals)
	if due.Amount <= 0 {
		return nil
	}
	itemID, err := write(ctx, due)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		UPDATE commission_entries SET payroll_item_id = $4, updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = ANY ($3)`,
		scope.TenantID, scope.CompanyID, ids, itemID); err != nil {
		return fmt.Errorf("put commission on pay item %s: %w", itemID, err)
	}
	return nil
}

// SettleCommission implements plugincaps.CommissionPayrollPort.
func (s *Service) SettleCommission(ctx context.Context, payItemIDs []string, runNumber string) error {
	return s.movePayrollEntries(ctx, payItemIDs, "approved", "paid", `
		status = 'paid', paid_by = NULLIF($5, ''), paid_at = $6, payment_method = 'payroll', payment_reference = NULLIF($7, '')`,
		tenant.FromContext(ctx).UserID, s.deps.Now(ctx), strings.TrimSpace(runNumber))
}

// UnsettleCommission implements plugincaps.CommissionPayrollPort.
func (s *Service) UnsettleCommission(ctx context.Context, payItemIDs []string) error {
	return s.movePayrollEntries(ctx, payItemIDs, "paid", "approved", `
		status = 'approved', paid_by = NULL, paid_at = NULL, payment_method = NULL, payment_reference = NULL`)
}

// movePayrollEntries moves the entries on pay items from one status to another
// and publishes each move; set may use its args from $5 on.
func (s *Service) movePayrollEntries(ctx context.Context, payItemIDs []string, from, to, set string, args ...any) error {
	if len(payItemIDs) == 0 {
		return nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `
		UPDATE commission_entries SET updated_at = now(),`+set+`
		WHERE tenant_id = $1::uuid AND company_id = $2 AND payroll_item_id = ANY ($3) AND status = $4
		RETURNING id, employee_id, commission_amount::float8`,
		append([]any{scope.TenantID, scope.CompanyID, payItemIDs, from}, args...)...)
	if err != nil {
		return fmt.Errorf("mark commission %s: %w", to, err)
	}
	moved, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (map[string]any, error) {
		var id, employeeID string
		var amount float64
		err := row.Scan(&id, &employeeID, &amount)
		return map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
			"commission_amount": amount, "status": to, "payment_method": payrollPaymentMethod,
		}, err
	})
	if err != nil {
		return fmt.Errorf("mark commission %s: %w", to, err)
	}
	for _, row := range moved {
		if err := crud.PublishStatusChange(ctx, entityCommissionEntry, conv.AsString(row["id"]), map[string]any{"status": from}, row); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseCommission implements plugincaps.CommissionPayrollPort.
func (s *Service) ReleaseCommission(ctx context.Context, payItemID string) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `
		UPDATE commission_entries SET payroll_item_id = NULL, updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND payroll_item_id = $3 AND status = 'approved'`,
		scope.TenantID, scope.CompanyID, payItemID); err != nil {
		return fmt.Errorf("take commission off pay item %s: %w", payItemID, err)
	}
	return nil
}

// CommissionOwed implements plugincaps.CommissionPayrollPort.
func (s *Service) CommissionOwed(ctx context.Context, employeeID string) (float64, error) {
	scope := tenant.FromContext(ctx)
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return 0, err
	}
	var owed float64
	if err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `
		SELECT COALESCE(SUM(ROUND(commission_amount, $4::int)), 0)::float8
		FROM commission_entries
		WHERE tenant_id = $1::uuid AND company_id = $2 AND employee_id = $3 AND status = 'approved' AND deleted_at IS NULL`,
		scope.TenantID, scope.CompanyID, employeeID, decimals).Scan(&owed); err != nil {
		return 0, fmt.Errorf("add up commission owed: %w", err)
	}
	return money.Round(owed, decimals), nil
}

// CommissionPayoutInput is the payload of getCommissionPayout: it has none.
type CommissionPayoutInput struct{}

// CommissionPayoutResult says how the company pays approved commission.
type CommissionPayoutResult struct {
	// WithPayroll: payroll runs pay it; otherwise it is marked paid by hand.
	WithPayroll bool `json:"with_payroll"`
}

// GetCommissionPayout tells the people who follow commission how it is paid,
// which is an HR setting they may not read.
func (s *Service) GetCommissionPayout(ctx context.Context, _ CommissionPayoutInput) (CommissionPayoutResult, error) {
	settings, err := hrsettings.Load(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	return CommissionPayoutResult{WithPayroll: settings.CommissionWithPayroll}, err
}

// paidWithPayroll refuses to pay an approved entry on its own when payroll
// pays it: a pay item holds it already, or the company pays commission with
// payroll.
func (s *Service) paidWithPayroll(ctx context.Context, e entryView) error {
	if e.PayrollItemID != "" {
		return apperr.Conflict("payroll is paying this commission: it is on a pay item. Cancel that pay item first to pay it another way")
	}
	settings, err := hrsettings.Load(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return err
	}
	if settings.CommissionWithPayroll {
		return apperr.Conflict("commission is paid with payroll here: the next payroll run pays it. Change that in HR settings to pay it on its own")
	}
	return nil
}
