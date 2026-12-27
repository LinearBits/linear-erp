package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxPayItemsAtOnce = 500
	maxImportRows     = 1000
)

func payItemScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" || strings.TrimSpace(scope.UserID) == "" {
		return scope, apperr.Forbidden("pay items need a signed-in user in a company")
	}
	return scope, nil
}

// ApprovePayItems approves draft pay items, so the next run whose period
// reaches their date pays them. The person who wrote an item, or whom it
// pays, does not approve it, unless they are the owner or tenant admin and
// nobody else in the company may approve payroll. Either every item is
// approved or none is.
func (p *payrollRunPort) ApprovePayItems(ctx context.Context, req types.PayItemsRequest) (types.ApprovePayItemsResult, error) {
	scope, err := payItemScope(ctx)
	if err != nil {
		return types.ApprovePayItemsResult{}, err
	}
	ids := make([]any, 0, len(req.IDs)+1)
	seen := map[string]bool{}
	for _, id := range append([]string{req.ID}, req.IDs...) {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > maxPayItemsAtOnce {
		return types.ApprovePayItemsResult{}, apperr.Validation(fmt.Sprintf("choose between 1 and %d pay items to approve", maxPayItemsAtOnce))
	}
	var out types.ApprovePayItemsResult
	var approved, selfApproved []string
	err = p.inTx(ctx, func(txCtx context.Context) error {
		rows, _, err := p.crud.ListForUpdate(txCtx, types.EntityPayrollPayItem, map[string]any{
			"id": map[string]any{"$in": ids}, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, int32(len(ids)), 0)
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return apperr.NotFound(types.EntityPayrollPayItem, "")
		}
		own, err := p.ownEmployeeIDs(txCtx, scope.CompanyID, scope.UserID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, row := range rows {
			id := conv.FirstString(row, "id")
			switch status := conv.FirstString(row, "status"); status {
			case types.PayItemApproved, types.PayItemInRun:
				out.AlreadyApproved++
				continue
			case types.PayItemDraft:
			default:
				return apperr.Conflict(fmt.Sprintf("pay item %q is %s and cannot be approved", conv.FirstString(row, "name"), status))
			}
			mine := own[conv.FirstString(row, "employee_id")]
			wrote := scope.UserID == conv.FirstString(row, "created_by_id") || scope.UserID == conv.FirstString(row, "updated_by_id")
			if mine || wrote {
				refusal := "a pay item must be approved by someone other than the person who wrote it"
				if mine {
					refusal = "this pay item is your own pay; someone else must approve it"
				}
				if err := p.soleApprover(txCtx, refusal); err != nil {
					return err
				}
				selfApproved = append(selfApproved, id)
			}
			patch := map[string]any{"status": types.PayItemApproved, "approved_by": scope.UserID, "approved_at": now}
			if _, err := updateRecord(txCtx, p.crud, types.EntityPayrollPayItem, row, patch); err != nil {
				return err
			}
			approved = append(approved, id)
		}
		out.Approved = len(approved)
		return nil
	})
	if err != nil {
		return types.ApprovePayItemsResult{}, err
	}
	for _, id := range approved {
		p.audit.Write(ctx, types.EntityPayrollPayItem, id, "approve", map[string]any{"approved_by": scope.UserID})
	}
	for _, id := range selfApproved {
		p.audit.Write(ctx, types.EntityPayrollPayItem, id, "self_approve", map[string]any{"approved_by": scope.UserID, "role": scope.Role})
	}
	return out, nil
}

// CancelPayItem withdraws a pay item no run has taken. Withdrawing one that
// was approved is the approver's duty, and nobody withdraws a deduction from
// their own pay.
func (p *payrollRunPort) CancelPayItem(ctx context.Context, req types.CancelPayItemRequest) (types.CancelPayItemResult, error) {
	scope, err := payItemScope(ctx)
	if err != nil {
		return types.CancelPayItemResult{}, err
	}
	req.ID, req.Reason = strings.TrimSpace(req.ID), strings.TrimSpace(req.Reason)
	if req.ID == "" || req.Reason == "" {
		return types.CancelPayItemResult{}, apperr.Validation("say which pay item to cancel, and why")
	}
	var out types.CancelPayItemResult
	err = p.inTx(ctx, func(txCtx context.Context) error {
		rows, _, err := p.crud.ListForUpdate(txCtx, types.EntityPayrollPayItem, map[string]any{
			"id": req.ID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound(types.EntityPayrollPayItem, req.ID)
		}
		row := rows[0]
		if conv.FirstString(row, "source_type") == types.PayItemSourceLoan {
			return apperr.Conflict("this is an instalment of a staff loan; change it on the loan")
		}
		if conv.FirstString(row, "source_type") == types.PayItemSourceSettlement {
			return apperr.Conflict("this is part of a final settlement; cancel the settlement")
		}
		switch conv.FirstString(row, "status") {
		case types.PayItemCancelled:
			out = types.CancelPayItemResult{Cancelled: true, AlreadyCancelled: true}
			return nil
		case types.PayItemInRun:
			return apperr.Conflict("this pay item is on a payslip; cancel or reverse that payroll run first, or add another item to correct it")
		case types.PayItemApproved:
			if err := p.authz.CheckPermission(txCtx, "payrollrun", plugincaps.ActionApprove); err != nil {
				return apperr.Forbidden("only someone who approves payroll can cancel an approved pay item")
			}
			own, err := p.ownEmployeeIDs(txCtx, scope.CompanyID, scope.UserID)
			if err != nil {
				return err
			}
			if own[conv.FirstString(row, "employee_id")] && conv.FirstString(row, "kind") == types.PayItemDeduction {
				if err := p.soleApprover(txCtx, "this deduction is from your own pay; someone else must cancel it"); err != nil {
					return err
				}
			}
		}
		reason := "Cancelled: " + req.Reason
		if stored := conv.FirstString(row, "reason"); stored != "" {
			reason = stored + "\n" + reason
		}
		patch := map[string]any{"status": types.PayItemCancelled, "reason": reason}
		cancelled, err := p.crud.Update(txCtx, types.EntityPayrollPayItem, req.ID, patch)
		if err != nil {
			return err
		}
		if conv.FirstString(row, "source_type") == types.PayItemSourceCommission {
			if err := p.releaseCommission(txCtx, scope, req.ID); err != nil {
				return err
			}
		}
		out = types.CancelPayItemResult{Cancelled: true}
		return crud.PublishStatusChange(txCtx, types.EntityPayrollPayItem, req.ID, row, cancelled)
	})
	if err != nil {
		return types.CancelPayItemResult{}, err
	}
	if !out.AlreadyCancelled {
		p.audit.Write(ctx, types.EntityPayrollPayItem, req.ID, "cancel", map[string]any{"reason": req.Reason})
	}
	return out, nil
}

// ImportPayItems writes a file of pay items as drafts. A file with a bad row
// writes nothing and says what is wrong with each row. The import id makes it
// idempotent: the same one again changes nothing.
func (p *payrollRunPort) ImportPayItems(ctx context.Context, req types.ImportPayItemsRequest) (types.ImportPayItemsResult, error) {
	scope, err := payItemScope(ctx)
	if err != nil {
		return types.ImportPayItemsResult{}, err
	}
	req.ImportID = strings.TrimSpace(req.ImportID)
	if uuid.Validate(req.ImportID) != nil {
		return types.ImportPayItemsResult{}, apperr.Validation("import_id must be a UUID chosen by the caller")
	}
	if len(req.Rows) == 0 || len(req.Rows) > maxImportRows {
		return types.ImportPayItemsResult{}, apperr.Validation(fmt.Sprintf("a file holds between 1 and %d pay items", maxImportRows))
	}
	var out types.ImportPayItemsResult
	err = p.inTx(ctx, func(txCtx context.Context) error {
		out = types.ImportPayItemsResult{}
		if err := lockKey(txCtx, "payroll_pay_items:"+scope.TenantID+":"+scope.CompanyID); err != nil {
			return err
		}
		stored, _, err := p.crud.List(txCtx, types.EntityPayrollPayItem, map[string]any{
			"company_id": scope.CompanyID, "source_type": types.PayItemSourceImport, "source_id": req.ImportID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(stored) > 0 {
			out = types.ImportPayItemsResult{Created: 0, AlreadyImported: true}
			return nil
		}
		decimals, err := plugincaps.CompanyDecimals(txCtx, p.crud, scope.CompanyID)
		if err != nil {
			return err
		}
		employees, err := p.employeesByName(txCtx, scope.TenantID, scope.CompanyID)
		if err != nil {
			return err
		}
		items := make([]map[string]any, 0, len(req.Rows))
		for i, row := range req.Rows {
			item, problem := importedPayItem(row, employees, decimals)
			if problem != "" {
				out.Errors = append(out.Errors, types.PayItemImportError{Row: i + 1, Message: problem})
				continue
			}
			item["id"], item["tenant_id"], item["company_id"] = uuid.NewString(), scope.TenantID, scope.CompanyID
			item["status"] = types.PayItemDraft
			item["source_type"], item["source_id"], item["source_line"] = types.PayItemSourceImport, req.ImportID, i+1
			items = append(items, item)
		}
		if len(out.Errors) > 0 {
			return nil
		}
		if out.Errors, err = p.writeImport(txCtx, items); err != nil || len(out.Errors) > 0 {
			return err
		}
		out.Created = len(items)
		return nil
	})
	if err != nil {
		return types.ImportPayItemsResult{}, err
	}
	if out.Created > 0 {
		p.audit.Write(ctx, types.EntityPayrollPayItem, req.ImportID, "import", map[string]any{"rows": out.Created})
	}
	return out, nil
}

var errRowsRefused = apperr.Validation("the rules of your company refuse some of these pay items")

// writeImport writes the pay items of a file. When the rules of the company
// refuse some, it writes none and returns what they say about each.
func (p *payrollRunPort) writeImport(ctx context.Context, items []map[string]any) ([]types.PayItemImportError, error) {
	var refused []types.PayItemImportError
	err := db.WithSavepoint(ctx, func(ctx context.Context) error {
		ctx = rulehooks.WithVia(ctx, rulehooks.ViaImport)
		for i, item := range items {
			stored, err := p.crud.Create(ctx, types.EntityPayrollPayItem, item)
			if err != nil {
				return err
			}
			err = crud.PublishCreated(ctx, types.EntityPayrollPayItem, conv.FirstString(stored, "id"), stored)
			if apperr.IsClientStatus(err) {
				refused = append(refused, types.PayItemImportError{Row: i + 1, Message: failureReason(err)})
			} else if err != nil {
				return err
			}
		}
		if len(refused) > 0 {
			return errRowsRefused
		}
		return nil
	})
	if errors.Is(err, errRowsRefused) {
		return refused, nil
	}
	return nil, err
}

// importedPayItem is a file's row as a pay item, or what is wrong with it.
func importedPayItem(row types.PayItemImportRow, employees map[string]string, decimals int) (map[string]any, string) {
	key := strings.ToLower(strings.TrimSpace(row.Employee))
	if key == "" {
		return nil, "the employee is missing"
	}
	employeeID, known := employees[key]
	if !known {
		return nil, fmt.Sprintf("no employee has the number, email or name %q", strings.TrimSpace(row.Employee))
	}
	if employeeID == "" {
		return nil, fmt.Sprintf("more than one employee is called %q; use their number or email", strings.TrimSpace(row.Employee))
	}
	item := map[string]any{
		"employee_id": employeeID, "name": row.Name, "kind": row.Kind, "amount": row.Amount,
		"books_to": row.BooksTo, "effective_date": strings.TrimSpace(row.EffectiveDate), "reason": row.Reason,
	}
	if row.Taxable != nil {
		item["is_taxable"] = *row.Taxable
	}
	if err := normalizePayItem(item, decimals); err != nil {
		return nil, failureReason(err)
	}
	return item, ""
}

// employeesByName finds the company's employees by number, email and full
// name, in lower case. A name two employees share finds nobody ("").
func (p *payrollRunPort) employeesByName(ctx context.Context, tenantID, companyID string) (map[string]string, error) {
	out := map[string]string{}
	names := map[string]string{}
	const batch = int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := p.crud.List(ctx, "Employee", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "include_archived": true, "__skip_total": true,
		}, batch, offset)
		if err != nil {
			return nil, err
		}
		for _, emp := range page {
			id := conv.FirstString(emp, "id")
			for _, key := range []string{"employee_number", "email"} {
				if v := strings.ToLower(conv.FirstString(emp, key)); v != "" {
					out[v] = id
				}
			}
			if v := strings.ToLower(conv.FirstString(emp, "full_name")); v != "" {
				if other, taken := names[v]; taken && other != id {
					id = ""
				}
				names[v] = id
			}
		}
		if len(page) < int(batch) {
			break
		}
	}
	for name, id := range names {
		if _, taken := out[name]; !taken {
			out[name] = id
		}
	}
	return out, nil
}

// ownEmployeeIDs are the employee records of the company linked to a user.
func (p *payrollRunPort) ownEmployeeIDs(ctx context.Context, companyID, userID string) (map[string]bool, error) {
	own := map[string]bool{}
	if id := strings.TrimSpace(tenant.FromContext(ctx).EmployeeID); id != "" {
		own[id] = true
	}
	employees, _, err := p.crud.List(ctx, "Employee", map[string]any{"company_id": companyID, "user_id": userID, "__skip_total": true}, 10, 0)
	if err != nil {
		return nil, err
	}
	for _, e := range employees {
		own[conv.FirstString(e, "id")] = true
	}
	return own, nil
}
