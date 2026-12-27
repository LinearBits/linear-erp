package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Payroll liabilities and the payable account each is booked to.
var liabilityAccounts = map[string]string{
	payrolltypes.LiabilityIncomeTax:  "payroll_tax_payable",
	payrolltypes.LiabilityDeductions: "payroll_deductions_payable",
	payrolltypes.LiabilityBenefits:   "benefits_payable",

	payrolltypes.LiabilityEmployerContributions: "employer_contributions_payable",
}

// liabilityNames are the liabilities as a journal reads them.
var liabilityNames = map[string]string{
	payrolltypes.LiabilityIncomeTax:  "income tax withheld",
	payrolltypes.LiabilityDeductions: "deductions withheld",
	payrolltypes.LiabilityBenefits:   "benefit contributions",

	payrolltypes.LiabilityEmployerContributions: "employer contributions",
}

// runLiabilities are what an approved run owes others, as its accrual journal
// credits them (see accrualLines).
func runLiabilities(t payrollAmounts) map[string]float64 {
	return map[string]float64{
		payrolltypes.LiabilityIncomeTax:  t.tax,
		payrolltypes.LiabilityDeductions: t.withheld(),
		payrolltypes.LiabilityBenefits:   money.Round(t.benefits+t.employer, t.decimals),

		payrolltypes.LiabilityEmployerContributions: t.contributions,
	}
}

// lockLiability locks the company's outstanding amount of a liability,
// creating it at zero the first time.
func lockLiability(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID, liability string) (map[string]any, error) {
	filter := map[string]any{"tenant_id": tenantID, "company_id": companyID, "liability": liability}
	rows, _, err := crud.ListForUpdate(ctx, payrolltypes.EntityPayrollLiability, filter, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		return rows[0], nil
	}
	// What it will hold follows from the runs.
	return createRecord(rulehooks.Settled(ctx), crud, payrolltypes.EntityPayrollLiability, map[string]any{
		"id": uuid.New().String(), "tenant_id": tenantID, "company_id": companyID,
		"liability": liability, "outstanding": 0.0,
	})
}

func liabilityOutstanding(row map[string]any, decimals int) (float64, error) {
	amount, valid := conv.AsFloat64(row["outstanding"])
	if !valid || amount < 0 {
		return 0, apperr.Validation("payroll liability " + conv.FirstString(row, "liability") + " has invalid outstanding amount")
	}
	return money.Round(amount, decimals), nil
}

// accrueLiabilities adds an approved run's amounts to what payroll owes.
func accrueLiabilities(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID string, totals payrollAmounts) error {
	amounts := runLiabilities(totals)
	for _, liability := range payrolltypes.Liabilities {
		amount := amounts[liability]
		if amount <= 0 {
			continue
		}
		row, err := lockLiability(ctx, crud, tenantID, companyID, liability)
		if err != nil {
			return err
		}
		outstanding, err := liabilityOutstanding(row, totals.decimals)
		if err != nil {
			return err
		}
		if _, err := updateRecord(ctx, crud, payrolltypes.EntityPayrollLiability, row, map[string]any{
			"outstanding": money.Round(outstanding+amount, totals.decimals),
		}); err != nil {
			return err
		}
	}
	return nil
}

// RemitPayrollLiability pays over part or all of what payroll owes for a
// liability (tax to the authority, deductions or benefit contributions to
// their providers): Dr the payable / Cr the bank or cash account paid from,
// on the payment date, recorded with its reference. The remittance id makes
// it idempotent: sending the same one again answers with the recorded
// remittance.
func (p *payrollRunPort) RemitPayrollLiability(ctx context.Context, req payrolltypes.RemitPayrollLiabilityRequest) (payrolltypes.RemitPayrollLiabilityResult, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Forbidden("remitting payroll liabilities requires a company scope")
	}
	req.RemittanceID, req.Liability, req.Reference = strings.TrimSpace(req.RemittanceID), strings.TrimSpace(req.Liability), strings.TrimSpace(req.Reference)
	req.PaymentAccountID = strings.TrimSpace(req.PaymentAccountID)
	account, ok := liabilityAccounts[req.Liability]
	currency, err := plugincaps.CompanyCurrency(ctx, p.crud, scope.CompanyID)
	if err != nil {
		return payrolltypes.RemitPayrollLiabilityResult{}, err
	}
	decimals := money.Decimals(currency)
	amount := money.Round(req.Amount, decimals)
	switch {
	case !ok:
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Validation("liability must be one of income_tax, deductions, benefits or employer_contributions")
	case uuid.Validate(req.RemittanceID) != nil:
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Validation("remittance_id must be a UUID chosen by the caller")
	case amount <= 0 || amount != req.Amount:
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Validation(fmt.Sprintf("amount must be positive, in whole %s minor units", currency))
	case req.Reference == "":
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Validation("reference is required (the authority's or provider's payment reference)")
	case req.PaymentAccountID == "":
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Validation("payment_account_id is required")
	}
	paymentDate, err := time.Parse(time.DateOnly, strings.TrimSpace(req.PaymentDate))
	if err != nil {
		return payrolltypes.RemitPayrollLiabilityResult{}, apperr.Validation("payment_date must be a YYYY-MM-DD date")
	}

	var out payrolltypes.RemitPayrollLiabilityResult
	err = p.inTx(ctx, func(txCtx context.Context) error {
		crud := p.crud
		row, err := lockLiability(txCtx, crud, scope.TenantID, scope.CompanyID, req.Liability)
		if err != nil {
			return err
		}
		outstanding, err := liabilityOutstanding(row, decimals)
		if err != nil {
			return err
		}
		if existing, err := crud.Get(txCtx, payrolltypes.EntityPayrollRemittance, req.RemittanceID); err != nil && !apperr.IsNotFound(err) {
			return err
		} else if existing != nil {
			conflict := "remittance " + req.RemittanceID + " was recorded with different payment details"
			if conv.FirstString(existing, "liability") != req.Liability || money.ToMinor(conv.ToFloat64(existing["amount"]), decimals) != money.ToMinor(amount, decimals) ||
				dateOnly(existing["payment_date"]) != paymentDate.Format(time.DateOnly) || conv.FirstString(existing, "reference") != req.Reference {
				return apperr.Conflict(conflict)
			}
			if stored := conv.FirstString(existing, "payment_account_id"); stored != req.PaymentAccountID {
				paidFrom, err := payrollPaymentAccount(txCtx, crud, scope.CompanyID, req.PaymentAccountID)
				if err != nil {
					return err
				}
				if stored != paidFrom {
					return apperr.Conflict(conflict)
				}
			}
			out = payrolltypes.RemitPayrollLiabilityResult{RemittanceID: req.RemittanceID, JournalID: conv.FirstString(existing, "journal_id"), Outstanding: outstanding, AlreadyRecorded: true}
			return nil
		}
		if amount > outstanding {
			return apperr.Validation(fmt.Sprintf("payroll owes %.*f for %s; a remittance of %.*f would pay more than is owed", decimals, outstanding, req.Liability, decimals, amount))
		}
		paidFrom, err := payrollPaymentAccount(txCtx, crud, scope.CompanyID, req.PaymentAccountID)
		if err != nil {
			return err
		}
		journalID, err := p.postJournal(txCtx, plugincaps.JournalEntryRequest{
			CompanyID:       scope.CompanyID,
			Date:            paymentDate,
			Description:     "Payroll remittance: " + liabilityNames[req.Liability] + ", " + req.Reference,
			DedupeKey:       "payroll-remittance:" + req.RemittanceID,
			ReferenceType:   "payroll_remittance",
			ReferenceID:     req.RemittanceID,
			ReferenceNumber: req.Reference,
			JournalType:     "payroll_remittance",
			Lines: []plugincaps.JournalLine{
				{AccountID: account, Debit: amount, Description: "Payroll " + liabilityNames[req.Liability] + " remitted"},
				{AccountID: paidFrom, Credit: amount, Description: "Payroll remittance " + req.Reference},
			},
		}, "payroll remittance journal")
		if err != nil {
			return err
		}
		if _, err := createRecord(txCtx, crud, payrolltypes.EntityPayrollRemittance, map[string]any{
			"id": req.RemittanceID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
			"liability": req.Liability, "amount": amount, "payment_date": paymentDate.Format(time.DateOnly),
			"payment_account_id": paidFrom, "reference": req.Reference, "journal_id": optionalJournalID(journalID),
			"created_by_id": scope.UserID,
		}); err != nil {
			return err
		}
		left := money.Round(outstanding-amount, decimals)
		if _, err := updateRecord(txCtx, crud, payrolltypes.EntityPayrollLiability, row, map[string]any{"outstanding": left}); err != nil {
			return err
		}
		out = payrolltypes.RemitPayrollLiabilityResult{RemittanceID: req.RemittanceID, JournalID: journalID, Outstanding: left}
		return nil
	})
	if err != nil {
		return payrolltypes.RemitPayrollLiabilityResult{}, err
	}
	return out, nil
}

// optionalJournalID stores no journal for a remittance whose journal finance
// has not posted yet (deferred while finance is off).
func optionalJournalID(id string) any {
	if id == "" {
		return nil
	}
	return id
}
