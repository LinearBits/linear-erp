package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Sales commission paid with payroll. While the company pays it that way, a run
// first gathers the approved commission of the people it pays into one pay item
// each. The item is like any other from then on: a cancelled or reversed run
// leaves it for the next one. The commission was booked as a cost and as owed
// when it was approved, so the run takes it off what is owed (accrualLines).

// commissionPort is the Commissions module, or nil when the company does not
// use it.
func commissionPort(ctx context.Context, registry pluginkit.ServiceRegistry) (plugincaps.CommissionPayrollPort, error) {
	port, err := pluginkit.NewPort(registry, pluginkit.CommissionPayrollCapability).Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil
	}
	return port, err
}

// claimedCommissionPort is commissionPort for commission that is on a pay item
// already: it follows the payslip also while Commissions is off.
func claimedCommissionPort(ctx context.Context, registry pluginkit.ServiceRegistry) (plugincaps.CommissionPayrollPort, error) {
	port, err := pluginkit.ResolveToUndo[plugincaps.CommissionPayrollPort](ctx, registry, plugincaps.CapCommissionPayroll)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil
	}
	return port, err
}

// claimCommission puts the approved commission a run's employees earned by the
// end of its period on pay items.
func (s *Service) claimCommission(ctx context.Context, tenantID, companyID string, employees []map[string]any, period payrollPeriod, pay hrsettings.CommissionPay) error {
	if !pay.CommissionWithPayroll || len(employees) == 0 {
		return nil
	}
	port, err := commissionPort(ctx, s.deps.Registry)
	if port == nil || err != nil {
		return err
	}
	ids := make([]string, 0, len(employees))
	for _, emp := range employees {
		ids = append(ids, mapString(emp, "id"))
	}
	var written []map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := payrollCompanyLock(txCtx, tenantID, companyID); err != nil {
			return err
		}
		written = nil
		return port.ClaimCommission(txCtx, ids, period.end, func(ctx context.Context, due plugincaps.CommissionDue) (string, error) {
			item := map[string]any{
				"id": uuid.NewString(), "tenant_id": tenantID, "company_id": companyID, "employee_id": due.EmployeeID,
				"name": pay.CommissionPayName, "kind": types.PayItemEarning, "amount": due.Amount, "is_taxable": pay.CommissionTaxable,
				"books_to": types.PayItemBooksToCommission, "source_type": types.PayItemSourceCommission,
				"effective_date": due.EarnedOn.Format(time.DateOnly), "status": types.PayItemApproved,
				"approved_by": nullIfEmpty(due.ApprovedBy), "created_by_id": nullIfEmpty(tenant.FromContext(ctx).UserID),
			}
			if !due.ApprovedAt.IsZero() {
				item["approved_at"] = due.ApprovedAt
			}
			// The commission was judged when it was approved.
			if _, err := createRecord(rulehooks.Settled(ctx), s.deps.CRUD, types.EntityPayrollPayItem, item); err != nil {
				return "", fmt.Errorf("write the commission of %s: %w", due.EmployeeID, err)
			}
			written = append(written, item)
			return mapString(item, "id"), nil
		})
	})
	if err != nil {
		return err
	}
	for _, item := range written {
		s.deps.Audit.Write(ctx, types.EntityPayrollPayItem, mapString(item, "id"), "gather_commission", map[string]any{"employee_id": item["employee_id"]})
	}
	return nil
}

// commissionItems are the pay items that put commission on payslips.
func (p *payrollRunPort) commissionItems(ctx context.Context, companyID string, slips []map[string]any) ([]string, error) {
	var with []any
	for _, slip := range slips {
		if conv.ToFloat64(slip["commission_pay"]) > 0 {
			with = append(with, conv.FirstString(slip, "id"))
		}
	}
	if len(with) == 0 {
		return nil, nil
	}
	rows, err := allRows(ctx, p.crud.List, types.EntityPayrollPayItem, map[string]any{
		"company_id": companyID, "source_type": types.PayItemSourceCommission, "payslip_id": map[string]any{"$in": with},
	})
	if err != nil {
		return nil, fmt.Errorf("list the commission of payslips: %w", err)
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, conv.FirstString(row, "id"))
	}
	return ids, nil
}

// settleCommission marks the commission on payslips paid, before the payment is
// booked: commission entries are always locked ahead of the ledger.
func (p *payrollRunPort) settleCommission(ctx context.Context, tenantID, companyID string, run map[string]any, slips []map[string]any) error {
	ctx = payrollCompanyContext(ctx, tenantID, companyID)
	items, err := p.commissionItems(ctx, companyID, slips)
	if err != nil || len(items) == 0 {
		return err
	}
	port, err := claimedCommissionPort(ctx, p.registry)
	if port == nil || err != nil {
		return err
	}
	return port.SettleCommission(ctx, items, firstNonEmpty(conv.FirstString(run, "run_number"), conv.FirstString(run, "id")))
}

// unsettleCommission marks the commission on payslips owed again: their payment
// came back.
func (p *payrollRunPort) unsettleCommission(ctx context.Context, scope tenant.Scope, slips []map[string]any) error {
	ctx = payrollCompanyContext(ctx, scope.TenantID, scope.CompanyID)
	items, err := p.commissionItems(ctx, scope.CompanyID, slips)
	if err != nil || len(items) == 0 {
		return err
	}
	port, err := claimedCommissionPort(ctx, p.registry)
	if port == nil || err != nil {
		return err
	}
	return port.UnsettleCommission(ctx, items)
}

// releaseCommission takes the commission off a cancelled pay item.
func (p *payrollRunPort) releaseCommission(ctx context.Context, scope tenant.Scope, payItemID string) error {
	ctx = payrollCompanyContext(ctx, scope.TenantID, scope.CompanyID)
	port, err := commissionPort(ctx, p.registry)
	if err != nil {
		return err
	}
	if port == nil {
		return apperr.Conflict("this pay item holds commission. Turn Commissions on again to cancel it")
	}
	return port.ReleaseCommission(ctx, payItemID)
}

// commissionOwed is what an employee's approved commission adds up to, and
// whether payroll is what pays it.
func (p *payrollRunPort) commissionOwed(ctx context.Context, scope tenant.Scope, employeeID string) (owed float64, withPayroll bool, err error) {
	ctx = payrollCompanyContext(ctx, scope.TenantID, scope.CompanyID)
	port, err := commissionPort(ctx, p.registry)
	if port == nil || err != nil {
		return 0, false, err
	}
	settings, err := hrsettings.Load(ctx, p.crud, scope.CompanyID)
	if err != nil {
		return 0, false, err
	}
	owed, err = port.CommissionOwed(ctx, employeeID)
	return owed, settings.CommissionWithPayroll, err
}
