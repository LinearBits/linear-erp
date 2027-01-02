package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxPayItemName   = 120
	maxPayItemReason = 500
)

var payItemProtectedFields = []string{
	"status", "source_type", "source_id", "source_line", "split_from_id",
	"correction_date", "correction_hours", "approved_by", "approved_at",
	"paid_in_run_id", "payslip_id",
}

func preserveFields(dst, stored map[string]any, keys ...string) {
	for _, k := range keys {
		if v, ok := stored[k]; ok {
			dst[k] = v
		} else {
			delete(dst, k)
		}
	}
}

// PayItemConfig wires PayrollPayItem: people write and edit drafts; once an
// item is approved it moves only through payroll.
func (s *Service) PayItemConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NoArchivable = true
		cfg.NoVoidable = true
		cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
			for _, k := range payItemProtectedFields {
				delete(data, k)
			}
			data["status"] = types.PayItemDraft
			data["source_type"] = types.PayItemSourceManual
			data["source_line"] = 1
			return s.checkPayItem(ctx, data)
		}
		cfg.BeforeUpdate = func(ctx context.Context, id string, merged map[string]any) error {
			stored, err := s.requireDraftPayItem(ctx, id, "changed")
			if err != nil {
				return err
			}
			preserveFields(merged, stored, payItemProtectedFields...)
			return s.checkPayItem(ctx, merged)
		}
		cfg.BeforeDelete = func(ctx context.Context, id string) error {
			_, err := s.requireDraftPayItem(ctx, id, "deleted")
			return err
		}
	}
}

func (s *Service) requireDraftPayItem(ctx context.Context, id, verb string) (map[string]any, error) {
	stored, err := s.deps.CRUD.Get(ctx, types.EntityPayrollPayItem, id)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, apperr.NotFound(types.EntityPayrollPayItem, id)
	}
	if status := mapString(stored, "status"); status != types.PayItemDraft {
		return nil, apperr.Conflict("only a draft pay item can be " + verb + "; cancel this one and add another")
	}
	return stored, nil
}

// checkPayItem validates a pay item typed by a person: its employee is in the
// company, its amount is in whole minor units of the payroll currency.
func (s *Service) checkPayItem(ctx context.Context, data map[string]any) error {
	companyID := tenant.FromContext(ctx).CompanyID
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if employeeID == "" {
		return apperr.Validation("choose the employee this pay item is for")
	}
	employee, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if err != nil {
		return err
	}
	if employee == nil || conv.AsString(employee["company_id"]) != companyID {
		return apperr.Validation("employee " + employeeID + " was not found in this company")
	}
	data["employee_id"] = employeeID
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return err
	}
	return normalizePayItem(data, decimals)
}

// normalizePayItem checks what a pay item says, whoever it is for.
func normalizePayItem(data map[string]any, decimals int) error {
	name := strings.TrimSpace(conv.AsString(data["name"]))
	if name == "" {
		return apperr.Validation("name is required: it is the line the employee reads on the payslip")
	}
	if len([]rune(name)) > maxPayItemName {
		return apperr.Validation(fmt.Sprintf("name can be at most %d characters", maxPayItemName))
	}
	data["name"] = name
	if reason := strings.TrimSpace(conv.AsString(data["reason"])); len([]rune(reason)) > maxPayItemReason {
		return apperr.Validation(fmt.Sprintf("reason can be at most %d characters", maxPayItemReason))
	} else if reason == "" {
		data["reason"] = nil
	} else {
		data["reason"] = reason
	}
	kind := strings.ToLower(strings.TrimSpace(conv.AsString(data["kind"])))
	if kind == "" {
		kind = types.PayItemEarning
	}
	if kind != types.PayItemEarning && kind != types.PayItemDeduction {
		return apperr.Validation("kind must be earning or deduction")
	}
	data["kind"] = kind
	booksTo := strings.ToLower(strings.TrimSpace(conv.AsString(data["books_to"])))
	if booksTo == "" || kind == types.PayItemEarning {
		booksTo = types.PayItemBooksToExpense
	}
	if booksTo != types.PayItemBooksToExpense && booksTo != types.PayItemBooksToWithheld {
		return apperr.Validation("a deduction is either kept by the company (expense) or paid over to someone else (withheld)")
	}
	data["books_to"] = booksTo
	switch v := data["is_taxable"].(type) {
	case nil:
		data["is_taxable"] = kind == types.PayItemEarning
	case bool:
	default:
		return apperr.Validation(fmt.Sprintf("is_taxable must be true or false, not %v", v))
	}
	amount, ok := conv.AsFloat64(data["amount"])
	if !ok || amount <= 0 || amount > 1e9 || money.Round(amount, decimals) != amount {
		return apperr.Validation(fmt.Sprintf("amount must be more than zero, with at most %d decimals", decimals))
	}
	data["amount"] = amount
	day, ok := mapDate(data, "effective_date")
	if !ok {
		return apperr.Validation("effective_date must be a YYYY-MM-DD date: the first run that reaches it pays the item")
	}
	data["effective_date"] = day.Format(time.DateOnly)
	return nil
}

// normalizeDateRange reads starts_on and ends_on of a salary component or an
// assignment: blank is open, and the end is not before the start.
func normalizeDateRange(data map[string]any) error {
	for _, key := range []string{"starts_on", "ends_on"} {
		raw, ok := data[key]
		if !ok {
			continue
		}
		if text, isText := raw.(string); raw == nil || (isText && strings.TrimSpace(text) == "") {
			data[key] = nil
			continue
		}
		day, valid := mapDate(data, key)
		if !valid {
			return apperr.Validation(key + " must be a YYYY-MM-DD date, or blank")
		}
		data[key] = day.Format(time.DateOnly)
	}
	from, hasFrom := mapDate(data, "starts_on")
	to, hasTo := mapDate(data, "ends_on")
	if hasFrom && hasTo && to.Before(from) {
		return apperr.Validation("the last day must not be before the first day")
	}
	return nil
}
