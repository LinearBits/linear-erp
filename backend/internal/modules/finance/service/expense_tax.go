package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An expense's amount is what was paid. The tax its receipt shows (tax_amount)
// is part of it: the ledger books it as input tax, and the rest as the cost.

func expenseTax(expense map[string]any) float64 {
	return conv.ToFloat64(expense["tax_amount"])
}

// expenseSupplier checks who an expense was bought from and the tax it says
// they charged, and returns the supplier's name.
func (s *DefaultService) expenseSupplier(ctx context.Context, resolved tenant.ResolvedScope, supplierID, name string, amount, tax float64, decimals int) (string, error) {
	if _, whole := ledgerMinor(tax, decimals); tax < 0 || !whole {
		return "", apperr.Validation(fmt.Sprintf("tax_amount must be a whole number of the currency's minor units (%d decimals), zero or more", decimals))
	}
	if tax >= amount && tax > 0 {
		return "", apperr.Validation("the tax must be less than the amount paid")
	}
	if supplierID == "" {
		return name, nil
	}
	supplier, err := hookRow(s.Repo().Get(ctx, "Vendor", supplierID))
	if err != nil {
		return "", fmt.Errorf("load expense supplier: %w", err)
	}
	if supplier == nil || !rowInScope(supplier, resolved.TenantID, resolved.CompanyID) {
		return "", apperr.NotFound("Vendor", supplierID)
	}
	name = crud.Stringify(supplier["name"])
	if tax > 0 && !plugincaps.VendorChargesTax(crud.Stringify(supplier["tax_treatment"])) {
		return "", apperr.Validation(name + " charges no tax, so none can be claimed on this expense")
	}
	return name, nil
}

// recordedExpenseSupplier is expenseSupplier for an expense already saved.
func (s *DefaultService) recordedExpenseSupplier(ctx context.Context, resolved tenant.ResolvedScope, expense map[string]any, decimals int) (string, error) {
	return s.expenseSupplier(ctx, resolved, strings.TrimSpace(crud.Stringify(expense["supplier_id"])), strings.TrimSpace(crud.Stringify(expense["supplier_name"])),
		expenseAmount(expense), expenseTax(expense), decimals)
}

// expenseDebitLines are the debit side of an expense journal: its cost, on its
// category's account, and the input tax its receipt shows.
func (s *DefaultService) expenseDebitLines(ctx context.Context, tenantID, companyID string, expense map[string]any, decimals int, note string) []types.TransactionLedger {
	tax := money.Round(expenseTax(expense), decimals)
	cost := s.expenseDebitLine(ctx, tenantID, companyID, expense, money.Round(expenseAmount(expense)-tax, decimals), note)
	cost.SupplierID = strings.TrimSpace(crud.Stringify(expense["supplier_id"]))
	lines := []types.TransactionLedger{cost}
	if tax > 0 {
		lines = append(lines, types.TransactionLedger{AccountType: "input_tax", Debit: tax, SupplierID: cost.SupplierID, Notes: "Input tax: " + note})
	}
	source := expenseCostSource(expense)
	for i := range lines {
		lines[i].CostSource = source
	}
	return lines
}
