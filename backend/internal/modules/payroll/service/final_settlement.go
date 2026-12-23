package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A final settlement pays somebody who leaves what the last salary does not:
// unused leave, the end-of-service award and other pay, less equipment not
// returned and other deductions. One person prepares it and another approves
// it. Approval takes the paid days off the leave balance and writes each line
// as an approved pay item due on the last day, so the final pay run (or the
// next run that reaches the day) puts them on the payslip with the salary, the
// loan instalments and tax. Cancelling undoes both, until a run took them.

const maxSettlementLines = 50

func settlementScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" || strings.TrimSpace(scope.UserID) == "" {
		return scope, apperr.Forbidden("final settlements need a signed-in user in a company")
	}
	return scope, nil
}

// PrepareSettlement works out an employee's settlement and saves it as a
// draft. Preparing again replaces the draft.
func (p *payrollRunPort) PrepareSettlement(ctx context.Context, req types.PrepareSettlementRequest) (*types.Settlement, error) {
	scope, err := settlementScope(ctx)
	if err != nil {
		return nil, err
	}
	req.Notes = strings.TrimSpace(req.Notes)
	if utf8.RuneCountInString(req.Notes) > maxPayItemReason {
		return nil, apperr.Validation(fmt.Sprintf("notes can be at most %d characters", maxPayItemReason))
	}
	var id string
	err = p.inTx(ctx, func(txCtx context.Context) error {
		if err := payrollCompanyLock(txCtx, scope.TenantID, scope.CompanyID); err != nil {
			return err
		}
		if err := p.notForSelf(txCtx, scope, map[string]any{"employee_id": strings.TrimSpace(req.EmployeeID)}); err != nil {
			return err
		}
		work, err := p.workOutSettlement(txCtx, scope, req.EmployeeID)
		if err != nil {
			return err
		}
		typed, err := typedSettlementLines(req.Lines, work.decimals)
		if err != nil {
			return err
		}
		id, err = p.saveSettlement(txCtx, scope, work, typed, req.Notes)
		return err
	})
	if err != nil {
		return nil, err
	}
	p.audit.Write(ctx, types.EntityFinalSettlement, id, "prepare", nil)
	return p.readSettlement(ctx, scope, map[string]any{"id": id})
}

func (p *payrollRunPort) saveSettlement(ctx context.Context, scope tenant.Scope, work settlementWork, typed []types.SettlementLine, notes string) (string, error) {
	live, err := p.liveSettlement(ctx, scope, work.employeeID, work.start)
	if err != nil {
		return "", err
	}
	if live != nil && conv.FirstString(live, "status") == types.SettlementApproved {
		return "", apperr.Conflict("this settlement is approved; cancel it to prepare another")
	}
	lines := append(append([]types.SettlementLine{}, work.lines...), typed...)
	pay, deductions := settlementTotals(lines, work.decimals)
	row := map[string]any{
		"service_start": work.start.Format(time.DateOnly), "last_day": work.lastDay.Format(time.DateOnly), "leaving_as": work.leavingAs,
		"service_years": work.years, "month_pay": work.pay.month, "day_pay": work.pay.day, "currency": work.currency,
		"total_pay": pay, "total_deductions": deductions, "notes": nullIfEmpty(notes),
		"prepared_by": scope.UserID, "prepared_at": time.Now().UTC(),
	}
	id := conv.FirstString(live, "id")
	if live == nil {
		id = uuid.NewString()
		row["id"], row["tenant_id"], row["company_id"], row["employee_id"], row["status"] = id, scope.TenantID, scope.CompanyID, work.employeeID, types.SettlementDraft
		_, err = p.crud.Create(ctx, types.EntityFinalSettlement, row)
	} else {
		_, err = p.crud.Update(ctx, types.EntityFinalSettlement, id, row)
	}
	if err != nil {
		return "", err
	}
	if _, err := db.Querier(ctx, p.pool).Exec(ctx, `
		DELETE FROM final_settlement_lines WHERE tenant_id = $1::uuid AND company_id = $2 AND settlement_id = $3`,
		scope.TenantID, scope.CompanyID, id); err != nil {
		return "", fmt.Errorf("replace settlement lines: %w", err)
	}
	for i, l := range lines {
		line := map[string]any{
			"id": uuid.NewString(), "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "settlement_id": id, "sort_order": i + 1,
			"line_type": l.Type, "name": l.Name, "detail": nullIfEmpty(l.Detail), "amount": l.Amount, "is_taxable": l.Taxable,
		}
		if l.Type == types.SettlementLeave {
			line["leave_type_id"], line["leave_year"], line["days"] = l.LeaveTypeID, l.LeaveYear, l.Days
		}
		if _, err := p.crud.Create(ctx, types.EntityFinalSettlementLine, line); err != nil {
			return "", err
		}
	}
	return id, nil
}

// typedSettlementLines checks the lines a person adds.
func typedSettlementLines(inputs []types.SettlementLineInput, decimals int) ([]types.SettlementLine, error) {
	if len(inputs) > maxSettlementLines {
		return nil, apperr.Validation(fmt.Sprintf("a settlement holds at most %d lines of your own", maxSettlementLines))
	}
	out := make([]types.SettlementLine, 0, len(inputs))
	for _, in := range inputs {
		line := types.SettlementLine{Type: strings.TrimSpace(in.Type), Detail: strings.TrimSpace(in.Detail), Deduction: isSettlementDeduction(in.Type)}
		if line.Type != types.SettlementOtherPay && !line.Deduction {
			return nil, apperr.Validation("a line you add is other_pay, equipment or other_deduction")
		}
		item := map[string]any{"name": in.Name, "amount": in.Amount, "kind": payItemKind(line), "reason": line.Detail, "effective_date": time.DateOnly}
		if in.Taxable != nil {
			item["is_taxable"] = *in.Taxable
		}
		if err := normalizePayItem(item, decimals); err != nil {
			return nil, err
		}
		line.Name, line.Amount, line.Taxable = conv.AsString(item["name"]), in.Amount, item["is_taxable"] == true
		out = append(out, line)
	}
	return out, nil
}

func payItemKind(line types.SettlementLine) string {
	if line.Deduction {
		return types.PayItemDeduction
	}
	return types.PayItemEarning
}

// ApproveSettlement agrees to a draft: its lines become approved pay items and
// the paid leave days leave the balance. Not for the person who prepared it, nor
// the one it pays. What it says is worked out again first: a draft made before
// the last leave or raise is refused.
func (p *payrollRunPort) ApproveSettlement(ctx context.Context, req types.SettlementRequest) (types.SettlementResult, error) {
	return p.settlementStep(ctx, req, "approve", nil, func(ctx context.Context, scope tenant.Scope, row map[string]any) (types.SettlementResult, error) {
		id := conv.FirstString(row, "id")
		switch conv.FirstString(row, "status") {
		case types.SettlementDraft:
		case types.SettlementApproved:
			return types.SettlementResult{ID: id, Status: types.SettlementApproved, AlreadyDone: true}, nil
		default:
			return types.SettlementResult{}, apperr.Conflict("this settlement was cancelled; prepare another")
		}
		if err := p.notForSelf(ctx, scope, row); err != nil {
			return types.SettlementResult{}, err
		}
		if scope.UserID == conv.FirstString(row, "prepared_by") {
			if err := p.soleApprover(ctx, "a settlement must be approved by someone other than the person who prepared it"); err != nil {
				return types.SettlementResult{}, err
			}
		}
		lines, err := p.settlementLines(ctx, scope, id)
		if err != nil {
			return types.SettlementResult{}, err
		}
		if len(lines) == 0 {
			return types.SettlementResult{}, apperr.Validation("this settlement has no lines; there is nothing to approve")
		}
		work, err := p.workOutSettlement(ctx, scope, conv.FirstString(row, "employee_id"))
		if err != nil {
			return types.SettlementResult{}, err
		}
		if !work.sameAs(row, lines) {
			return types.SettlementResult{}, apperr.Conflict("the dates, leave, pay or settings changed since this was prepared; prepare it again")
		}
		if err := p.moveSettlementLeave(ctx, conv.FirstString(row, "employee_id"), lines, false, "Paid out in the final settlement"); err != nil {
			return types.SettlementResult{}, err
		}
		now := time.Now().UTC()
		for i, l := range lines {
			item := map[string]any{
				"id": uuid.NewString(), "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": row["employee_id"],
				"name": truncateRunes(l.Name, maxPayItemName), "kind": payItemKind(l), "amount": l.Amount, "is_taxable": l.Taxable,
				"books_to": types.PayItemBooksToExpense, "effective_date": work.lastDay.Format(time.DateOnly), "reason": nullIfEmpty(l.Detail),
				"status": types.PayItemApproved, "approved_by": scope.UserID, "approved_at": now, "created_by_id": row["prepared_by"],
				"source_type": types.PayItemSourceSettlement, "source_id": id, "source_line": i + 1,
			}
			if _, err := p.crud.Create(ctx, types.EntityPayrollPayItem, item); err != nil {
				return types.SettlementResult{}, err
			}
		}
		return p.setSettlementStatus(ctx, row, map[string]any{"status": types.SettlementApproved, "approved_by": scope.UserID, "approved_at": now})
	})
}

// CancelSettlement drops a draft, or undoes an approval no payroll run has
// used: the pay items are withdrawn and the leave days go back.
func (p *payrollRunPort) CancelSettlement(ctx context.Context, req types.SettlementRequest) (types.SettlementResult, error) {
	reason, err := requireReason(req.Reason)
	if err != nil {
		return types.SettlementResult{}, err
	}
	return p.settlementStep(ctx, req, "cancel", map[string]any{"reason": reason}, func(ctx context.Context, scope tenant.Scope, row map[string]any) (types.SettlementResult, error) {
		id := conv.FirstString(row, "id")
		switch conv.FirstString(row, "status") {
		case types.SettlementCancelled:
			return types.SettlementResult{ID: id, Status: types.SettlementCancelled, AlreadyDone: true}, nil
		case types.SettlementApproved:
			if err := p.authz.CheckPermission(ctx, "payrollrun", plugincaps.ActionApprove); err != nil {
				return types.SettlementResult{}, apperr.Forbidden("only someone who approves payroll can cancel an approved settlement")
			}
			if err := p.notForSelf(ctx, scope, row); err != nil {
				return types.SettlementResult{}, err
			}
			if err := p.withdrawSettlementItems(ctx, scope, id, reason); err != nil {
				return types.SettlementResult{}, err
			}
			lines, err := p.settlementLines(ctx, scope, id)
			if err != nil {
				return types.SettlementResult{}, err
			}
			if err := p.moveSettlementLeave(ctx, conv.FirstString(row, "employee_id"), lines, true, "Final settlement cancelled: "+reason); err != nil {
				return types.SettlementResult{}, err
			}
		}
		return p.setSettlementStatus(ctx, row, map[string]any{
			"status": types.SettlementCancelled, "cancelled_by": scope.UserID, "cancelled_at": time.Now().UTC(), "cancel_reason": reason,
		})
	})
}

func (p *payrollRunPort) withdrawSettlementItems(ctx context.Context, scope tenant.Scope, id, reason string) error {
	items, err := allRows(ctx, p.crud.ListForUpdate, types.EntityPayrollPayItem, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "source_type": types.PayItemSourceSettlement, "source_id": id,
	})
	if err != nil {
		return err
	}
	for _, item := range items {
		if conv.FirstString(item, "status") == types.PayItemInRun {
			return apperr.Conflict("a payroll run already pays this settlement; cancel or reverse that run first")
		}
	}
	for _, item := range items {
		if conv.FirstString(item, "status") == types.PayItemCancelled {
			continue
		}
		patch := map[string]any{"status": types.PayItemCancelled, "reason": "Cancelled: " + reason}
		if _, err := p.crud.Update(ctx, types.EntityPayrollPayItem, conv.FirstString(item, "id"), patch); err != nil {
			return err
		}
		if err := crud.PublishStatusChange(ctx, types.EntityPayrollPayItem, conv.FirstString(item, "id"), item, patch); err != nil {
			return err
		}
	}
	return nil
}

func (p *payrollRunPort) moveSettlementLeave(ctx context.Context, employeeID string, lines []types.SettlementLine, back bool, reason string) error {
	for _, l := range lines {
		if l.Type != types.SettlementLeave {
			continue
		}
		leaving, err := p.leaving(ctx)
		if err != nil {
			return err
		}
		payout := plugincaps.LeavePayout{LeaveTypeID: l.LeaveTypeID, Year: l.LeaveYear, Days: l.Days}
		if err := leaving.MoveLeavePayout(ctx, employeeID, payout, back, reason); err != nil {
			return err
		}
	}
	return nil
}

func (p *payrollRunPort) setSettlementStatus(ctx context.Context, row, patch map[string]any) (types.SettlementResult, error) {
	id := conv.FirstString(row, "id")
	if _, err := p.crud.Update(ctx, types.EntityFinalSettlement, id, patch); err != nil {
		return types.SettlementResult{}, err
	}
	if err := crud.PublishStatusChange(ctx, types.EntityFinalSettlement, id, row, patch); err != nil {
		return types.SettlementResult{}, err
	}
	return types.SettlementResult{ID: id, Status: conv.AsString(patch["status"])}, nil
}

// settlementStep runs one step on a locked settlement in a transaction, and
// records it.
func (p *payrollRunPort) settlementStep(ctx context.Context, req types.SettlementRequest, action string, details map[string]any, step func(context.Context, tenant.Scope, map[string]any) (types.SettlementResult, error)) (types.SettlementResult, error) {
	scope, err := settlementScope(ctx)
	if err != nil {
		return types.SettlementResult{}, err
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return types.SettlementResult{}, apperr.Validation("say which settlement")
	}
	var out types.SettlementResult
	err = p.inTx(ctx, func(txCtx context.Context) error {
		if err := payrollCompanyLock(txCtx, scope.TenantID, scope.CompanyID); err != nil {
			return err
		}
		rows, _, err := p.crud.ListForUpdate(txCtx, types.EntityFinalSettlement, map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound(types.EntityFinalSettlement, id)
		}
		out, err = step(txCtx, scope, rows[0])
		return err
	})
	if err != nil {
		return types.SettlementResult{}, err
	}
	if !out.AlreadyDone {
		p.audit.Write(ctx, types.EntityFinalSettlement, id, action, details)
	}
	return out, nil
}

func truncateRunes(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}
