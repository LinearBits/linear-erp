package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// RejectGenericPayrollRunWrite refuses a generic create or update. Runs are
// created by processPayroll and moved by approvePayrollRun, cancelPayrollRun,
// payPayrollRun and reversePayrollRun, which write through the repository.
func RejectGenericPayrollRunWrite(context.Context, map[string]any) error {
	return apperr.MethodNotAllowed("payroll runs change only through process, approve, cancel, pay or reverse")
}

// LockCalculatedPayrollDocument refuses generic creates, updates, and deletes
// of a document payroll calculates. Payroll writes those rows through the
// repository, not this service.
func LockCalculatedPayrollDocument(message string) entityplugin.EntityConfigMutator {
	reject := func(context.Context, map[string]any) error {
		return apperr.MethodNotAllowed(message)
	}
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = reject
		cfg.NormalizeUpdate = crud.UpdateHookFromHook(reject)
		cfg.BeforeDelete = func(ctx context.Context, _ string) error {
			return reject(ctx, nil)
		}
		cfg.NoArchivable = true
		cfg.NoVoidable = true
	}
}

var salaryComponentRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// NormalizeSalaryComponentCreate validates salary component records.
func NormalizeSalaryComponentCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, salaryComponentRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizeSalaryComponentType(data, true); err != nil {
		return err
	}
	if err := normalizeSalaryCalculationType(data, true); err != nil {
		return err
	}
	if err := normalizeSalaryComponentScope(data, true); err != nil {
		return err
	}
	if _, _, err := normalizeOptionalMoneyField(data, "amount"); err != nil {
		return err
	}
	if err := normalizeComponentRate(data, true); err != nil {
		return err
	}
	if err := normalizeStatutoryCode(data); err != nil {
		return err
	}
	if err := normalizeDeductBeforeTax(data, true); err != nil {
		return err
	}
	if err := normalizeSalaryComponentMaxBase(data); err != nil {
		return err
	}
	if err := normalizeDateRange(data); err != nil {
		return err
	}
	return normalizeSalaryComponentActive(data)
}

// normalizeComponentRate keeps rate a 0–100 percentage. A percentage
// component needs one; a fixed-amount component leaves it blank, and the
// column is NOT NULL, so blank stores 0.
func normalizeComponentRate(data map[string]any, create bool) error {
	rateVal, ok := data["rate"]
	if !ok && !create {
		return nil
	}
	if text, isText := rateVal.(string); rateVal == nil || (isText && strings.TrimSpace(text) == "") {
		calc := strings.TrimSpace(conv.AsString(data["calculation_type"]))
		// An edit that clears the rate without saying the component is no
		// longer a percentage could zero a stored percentage component.
		if strings.EqualFold(calc, "percentage") {
			return apperr.Validation("Enter the percentage rate for this component")
		}
		if !create && calc == "" {
			return apperr.Validation("Enter a rate, or 0 if this component doesn't use one")
		}
		data["rate"] = float64(0)
		return nil
	}
	rate, okFloat := conv.AsFloat64(rateVal)
	if !okFloat || rate < 0 || rate > 100 {
		return apperr.Validation("rate must be a percentage between 0 and 100")
	}
	data["rate"] = rate
	return nil
}

// NormalizeSalaryComponentUpdate validates partial salary component updates.
func NormalizeSalaryComponentUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, salaryComponentRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeSalaryComponentType(data, false); err != nil {
		return err
	}
	if err := normalizeSalaryCalculationType(data, false); err != nil {
		return err
	}
	if err := normalizeSalaryComponentScope(data, false); err != nil {
		return err
	}
	if _, ok := data["amount"]; ok {
		if _, _, err := normalizeOptionalMoneyField(data, "amount"); err != nil {
			return err
		}
	}
	if err := normalizeComponentRate(data, false); err != nil {
		return err
	}
	if err := normalizeStatutoryCode(data); err != nil {
		return err
	}
	if err := normalizeDeductBeforeTax(data, false); err != nil {
		return err
	}
	if err := normalizeSalaryComponentMaxBase(data); err != nil {
		return err
	}
	if err := normalizeDateRange(data); err != nil {
		return err
	}
	return normalizeSalaryComponentActive(data)
}
