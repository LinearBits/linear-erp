package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxLoanText = 500
	// maxInstallments bounds how long a loan is repaid for: ten years.
	maxInstallments = 120
)

var loanProtectedFields = []string{
	"status", "outstanding", "approved_by", "approved_at",
	"paid_out_on", "payment_account_id", "payment_method", "payment_reference", "journal_id",
}

// LoanConfig wires EmployeeLoan: payroll staff write and edit requests; once
// a loan is decided it moves only through payroll.
func (s *Service) LoanConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NoArchivable = true
		cfg.NoVoidable = true
		cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
			for _, k := range loanProtectedFields {
				delete(data, k)
			}
			data["status"], data["outstanding"] = types.LoanRequested, 0
			return s.checkLoan(ctx, data)
		}
		cfg.BeforeUpdate = func(ctx context.Context, id string, merged map[string]any) error {
			stored, err := s.requireRequestedLoan(ctx, id, "changed")
			if err != nil {
				return err
			}
			preserveFields(merged, stored, loanProtectedFields...)
			return s.checkLoan(ctx, merged)
		}
		cfg.BeforeDelete = func(ctx context.Context, id string) error {
			_, err := s.requireRequestedLoan(ctx, id, "deleted")
			return err
		}
	}
}

func (s *Service) requireRequestedLoan(ctx context.Context, id, verb string) (map[string]any, error) {
	stored, err := s.deps.CRUD.Get(ctx, types.EntityEmployeeLoan, id)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, apperr.NotFound(types.EntityEmployeeLoan, id)
	}
	if status := mapString(stored, "status"); status != types.LoanRequested {
		return nil, apperr.Conflict("only a loan nobody decided on yet can be " + verb)
	}
	return stored, nil
}

// checkLoan validates a loan somebody writes: its employee works for the
// company, and its amounts are in whole minor units of the company currency.
func (s *Service) checkLoan(ctx context.Context, data map[string]any) error {
	companyID := tenant.FromContext(ctx).CompanyID
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if employeeID == "" {
		return apperr.Validation("choose the employee this money is for")
	}
	employee, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if err != nil {
		return err
	}
	if employee == nil || conv.AsString(employee["company_id"]) != companyID {
		return apperr.Validation("employee " + employeeID + " was not found in this company")
	}
	if left, ok := mapDate(employee, "termination_date"); ok && left.Before(companyday.Today(ctx, s.deps.CRUD, companyID, time.Now())) {
		return apperr.Validation(payrollEmployeeName(employee) + " has left the company")
	}
	data["employee_id"] = employeeID
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return err
	}
	return normalizeLoan(data, decimals)
}

// normalizeLoan checks what a loan says, whoever it is for. An advance with
// no instalment comes off the next pay in one piece.
func normalizeLoan(data map[string]any, decimals int) error {
	kind := strings.ToLower(strings.TrimSpace(conv.AsString(data["kind"])))
	if kind == "" {
		kind = types.LoanKindAdvance
	}
	if kind != types.LoanKindAdvance && kind != types.LoanKindLoan {
		return apperr.Validation("kind must be advance or loan")
	}
	data["kind"] = kind
	principal, err := loanAmount(data["principal"], decimals, "the amount")
	if err != nil {
		return err
	}
	rawInst, hasInst := data["installment_amount"]
	instText, isInstText := rawInst.(string)
	if !hasInst || rawInst == nil || (isInstText && strings.TrimSpace(instText) == "") {
		data["installment_amount"] = principal
	} else if v, ok := conv.AsFloat64(rawInst); ok && v == 0 {
		data["installment_amount"] = principal
	}
	instalment, err := loanAmount(data["installment_amount"], decimals, "the amount taken each month")
	if err != nil {
		return err
	}
	if instalment > principal {
		return apperr.Validation("the amount taken each month cannot be more than what is lent")
	}
	if err := checkInstallmentCount(principal, instalment); err != nil {
		return err
	}
	data["principal"], data["installment_amount"] = principal, instalment
	first, ok := mapDate(data, "first_deduction_date")
	if !ok {
		return apperr.Validation("first_deduction_date must be a YYYY-MM-DD date: the first run that reaches it takes the first instalment")
	}
	data["first_deduction_date"] = first.Format(time.DateOnly)
	for _, key := range []string{"reason", "decision_note"} {
		text := strings.TrimSpace(conv.AsString(data[key]))
		if len([]rune(text)) > maxLoanText {
			return apperr.Validation(fmt.Sprintf("%s can be at most %d characters", key, maxLoanText))
		}
		data[key] = optionalText(text)
	}
	return nil
}

func loanAmount(v any, decimals int, what string) (float64, error) {
	amount, ok := conv.AsFloat64(v)
	if !ok || amount <= 0 || amount > 1e9 || money.Round(amount, decimals) != amount {
		return 0, apperr.Validation(fmt.Sprintf("%s must be more than zero, with at most %d decimals", what, decimals))
	}
	return amount, nil
}

func checkInstallmentCount(amount, instalment float64) error {
	if amount/instalment > maxInstallments {
		return apperr.Validation(fmt.Sprintf("that would take more than %d months to repay; take more each month", maxInstallments))
	}
	return nil
}

// monthsAfter is the same day of a later month, or that month's last day.
func monthsAfter(day time.Time, months int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day.Day(), last)-1)
}

// loanInstallment is one planned deduction of a loan.
type loanInstallment struct {
	due    time.Time
	amount float64
}

// planInstallments spreads amount over months from first: a whole instalment
// each, the last one taking what is left.
func planInstallments(amount, instalment float64, first time.Time, decimals int) []loanInstallment {
	left, each := money.ToMinor(amount, decimals), money.ToMinor(instalment, decimals)
	var out []loanInstallment
	for i := 0; left > 0 && each > 0; i++ {
		take := min(each, left)
		left -= take
		out = append(out, loanInstallment{due: monthsAfter(first, i), amount: money.FromMinor(take, decimals)})
	}
	return out
}
