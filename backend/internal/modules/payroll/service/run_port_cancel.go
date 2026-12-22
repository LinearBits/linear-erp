package service

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CancelPayrollRun discards a run that was not approved (processing,
// calculated or failed): the run and its draft payslips are cancelled, which
// frees the period and run number for a new run. Cancelling a cancelled run
// is a no-op.
func (p *payrollRunPort) CancelPayrollRun(ctx context.Context, req payrolltypes.CancelPayrollRunRequest) (payrolltypes.CancelPayrollRunResult, error) {
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return payrolltypes.CancelPayrollRunResult{}, err
	}
	var result payrolltypes.CancelPayrollRunResult
	err := p.inTx(ctx, func(txCtx context.Context) error {
		run, status, err := lockRun(txCtx, p.crud, req.TenantID, req.CompanyID, req.PayrollRunID)
		if err != nil {
			return err
		}
		if status == runCancelled {
			result = payrolltypes.CancelPayrollRunResult{Cancelled: true, AlreadyCancelled: true}
			return nil
		}
		// Nobody will decide a cancelled run: its pending approval request goes with it.
		if err := route.CancelPendingApprovalWorkflow(txCtx, p.crud, approvalchain.RecordPayrollRun, req.PayrollRunID); err != nil {
			return err
		}
		if err := p.cancelLockedRun(txCtx, payrolltypes.PayrollRunRequest{TenantID: req.TenantID, CompanyID: req.CompanyID, PayrollRunID: req.PayrollRunID}, run, status, ""); err != nil {
			return err
		}
		result = payrolltypes.CancelPayrollRunResult{Cancelled: true}
		return nil
	})
	if err != nil {
		return payrolltypes.CancelPayrollRunResult{}, err
	}
	return result, nil
}

// cancelLockedRun cancels a locked run that was not approved (processing,
// calculated or failed) and its payslips, freeing its period, timesheet hours
// and unpaid leave days; note is added to the run's notes.
func (p *payrollRunPort) cancelLockedRun(ctx context.Context, req payrolltypes.PayrollRunRequest, run map[string]any, status, note string) error {
	switch status {
	case runProcessing, runCalculated, runError:
	default:
		return apperr.Validation(fmt.Sprintf("payroll run status %q cannot be cancelled; only runs that are not approved can be cancelled", status))
	}
	crud := p.crud
	if err := checkStoredPayrollChronology(ctx, crud, req.TenantID, req.CompanyID, run, false); err != nil {
		return err
	}
	slips, err := runPayslips(ctx, crud, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return err
	}
	for _, slip := range slips {
		if strings.EqualFold(strings.TrimSpace(conv.FirstString(slip, "status")), "cancelled") {
			continue
		}
		if _, err := crud.Update(ctx, "Payslip", conv.FirstString(slip, "id"), map[string]any{"status": "cancelled"}); err != nil {
			return err
		}
	}
	if err := releaseRunInputs(ctx, p.pool, crud, req.CompanyID, req.PayrollRunID); err != nil {
		return err
	}
	patch := map[string]any{"status": runCancelled}
	if note = strings.TrimSpace(note); note != "" {
		if notes := strings.TrimSpace(conv.FirstString(run, "notes")); notes != "" {
			note = notes + "\n" + note
		}
		patch["notes"] = note
	}
	if _, err := crud.Update(ctx, "PayrollRun", req.PayrollRunID, patch); err != nil {
		return err
	}
	return publishRunMove(ctx, p.outbox, events.PayrollRunCancelled, req.TenantID, req.CompanyID, req.PayrollRunID, mergeRow(run, patch), status, runCancelled, nil)
}

// releaseRunInputs frees what a cancelled or reversed run consumed: the
// timesheet hours, pay items and days off it paid and the unpaid leave it
// deducted or refunded go to the next run. When a pool is available this is one statement
// each; tests that only supply CRUD keep the per-row path.
func releaseRunInputs(ctx context.Context, pool db.Pool, crud plugincaps.CRUDPort, companyID, runID string) error {
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	if pool != nil && tenantID != "" {
		if _, err := pool.Exec(ctx, `
			UPDATE timesheet_entries
			SET paid_in_run_id = NULL, updated_at = NOW()
			WHERE paid_in_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid`,
			runID, companyID, tenantID); err != nil {
			return fmt.Errorf("release timesheet hours: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			UPDATE payroll_pay_items
			SET status = 'approved', paid_in_run_id = NULL, payslip_id = NULL, updated_at = NOW()
			WHERE paid_in_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid`,
			runID, companyID, tenantID); err != nil {
			return fmt.Errorf("release pay items: %w", err)
		}
		return releaseLeaveDaysSQL(ctx, pool, companyID, tenantID, runID)
	}
	for _, release := range []struct {
		entity string
		patch  map[string]any
	}{
		{"TimesheetEntry", map[string]any{"paid_in_run_id": nil}},
		{payrolltypes.EntityPayrollPayItem, map[string]any{"status": payrolltypes.PayItemApproved, "paid_in_run_id": nil, "payslip_id": nil}},
	} {
		for {
			rows, _, err := crud.List(ctx, release.entity, map[string]any{
				"paid_in_run_id": runID, "company_id": companyID, "__skip_total": true,
			}, 200, 0)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if _, err := crud.Update(ctx, release.entity, conv.FirstString(row, "id"), maps.Clone(release.patch)); err != nil {
					return err
				}
			}
			if len(rows) < 200 {
				break
			}
		}
	}
	return releaseLeaveDays(ctx, crud, companyID, runID)
}

func releaseLeaveDaysSQL(ctx context.Context, pool db.Pool, companyID, tenantID, runID string) error {
	for _, step := range []struct{ what, sql string }{
		{"release deducted leave days", `
			DELETE FROM payroll_leave_days
			WHERE payroll_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid`},
		{"restore refunded leave days", `
			UPDATE payroll_leave_days
			SET status = 'deducted', refunded_in_run_id = NULL, updated_at = NOW()
			WHERE refunded_in_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid`},
		{"release paid days off", `
			DELETE FROM payroll_paid_days
			WHERE payroll_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid`},
		{"restore paid days off", `
			UPDATE payroll_paid_days
			SET status = 'paid', recovered_in_run_id = NULL, updated_at = NOW()
			WHERE recovered_in_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid`},
	} {
		if _, err := pool.Exec(ctx, step.sql, runID, companyID, tenantID); err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
	}
	return nil
}

// releaseLeaveDays undoes a cancelled run's leave: the unpaid days it deducted
// and the days off it paid go to the next run, and what it refunded or took
// back is as it was until a run does so again.
func releaseLeaveDays(ctx context.Context, crud plugincaps.CRUDPort, companyID, runID string) error {
	for _, q := range []struct {
		entity, field string
		restore       map[string]any // nil deletes the rows
	}{
		{payrolltypes.EntityPayrollLeaveDay, "payroll_run_id", nil},
		{payrolltypes.EntityPayrollLeaveDay, "refunded_in_run_id", map[string]any{"status": leaveDayDeducted, "refunded_in_run_id": nil}},
		{payrolltypes.EntityPayrollPaidDay, "payroll_run_id", nil},
		{payrolltypes.EntityPayrollPaidDay, "recovered_in_run_id", map[string]any{"status": paidDayPaid, "recovered_in_run_id": nil}},
	} {
		for {
			rows, _, err := crud.List(ctx, q.entity, map[string]any{
				q.field: runID, "company_id": companyID, "__skip_total": true,
			}, 200, 0)
			if err != nil {
				return err
			}
			for _, row := range rows {
				id := conv.FirstString(row, "id")
				if q.restore == nil {
					_, err = crud.Delete(ctx, q.entity, id)
				} else {
					_, err = crud.Update(ctx, q.entity, id, maps.Clone(q.restore))
				}
				if err != nil {
					return err
				}
			}
			if len(rows) < 200 {
				break
			}
		}
	}
	return nil
}
