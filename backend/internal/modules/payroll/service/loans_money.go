package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// loanReceivable is the ledger's symbol for what employees owe the company.
const loanReceivable = "employee_advances_receivable"

// loanMoney is how money for a loan moved, checked.
type loanMoney struct {
	date              time.Time
	account           string
	method, reference string
}

// checkLoanMoney reads the account, method, date and reference of a payment
// to or from an employee. A blank date is today for the company.
func (p *payrollRunPort) checkLoanMoney(ctx context.Context, companyID, account, method, date, reference string) (loanMoney, error) {
	m := loanMoney{method: strings.ToLower(strings.TrimSpace(method)), reference: strings.TrimSpace(reference)}
	switch m.method {
	case "":
		m.method = types.PaymentMethodBank
	case types.PaymentMethodBank, types.PaymentMethodCash, types.PaymentMethodOther:
	default:
		return m, apperr.Validation("payment_method must be bank, cash or other")
	}
	if utf8.RuneCountInString(m.reference) > maxPaymentReference {
		return m, apperr.Validation(fmt.Sprintf("reference must be at most %d characters", maxPaymentReference))
	}
	today := companyday.Today(ctx, p.crud, companyID, time.Now())
	m.date = today
	if raw := strings.TrimSpace(date); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return m, apperr.Validation("payment_date must be a YYYY-MM-DD date")
		}
		m.date = d
	}
	id, err := payrollPaymentAccount(ctx, p.crud, companyID, account)
	m.account = id
	return m, err
}

// refuseOtherPayment refuses a payment sent again with an account, method, date
// or reference other than the recorded one's. What it leaves out is not compared.
func (p *payrollRunPort) refuseOtherPayment(ctx context.Context, companyID string, recorded loanMoney, account, method, date, reference string) error {
	other := func(sent, stored string) bool {
		sent = strings.TrimSpace(sent)
		return sent != "" && !strings.EqualFold(sent, stored)
	}
	conflict := apperr.Conflict("this payment was recorded before with other details; reload and check it")
	if other(method, recorded.method) || other(date, recorded.date.Format(time.DateOnly)) || other(reference, recorded.reference) {
		return conflict
	}
	if account = strings.TrimSpace(account); account == "" || account == recorded.account {
		return nil
	}
	named, err := findPayrollPaymentAccount(ctx, p.crud, companyID, account)
	if err != nil {
		return err
	}
	if named == nil || conv.FirstString(named, "id") != recorded.account {
		return conflict
	}
	return nil
}

// postLoan posts a loan's movement: debit one account, credit the other.
func (p *payrollRunPort) postLoan(ctx context.Context, loan map[string]any, what, key, debit, credit string, amount float64, date time.Time) (string, error) {
	return p.postJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID: conv.FirstString(loan, "company_id"), Date: date, Description: what, DedupeKey: key,
		Lines: []plugincaps.JournalLine{
			{AccountID: debit, Debit: amount, Description: what},
			{AccountID: credit, Credit: amount, Description: what},
		},
		ReferenceType: "employee_loan", ReferenceID: conv.FirstString(loan, "id"), JournalType: "employee_loan",
	}, "staff loan journal")
}

// PayOutLoan hands an approved loan over: Dr employee advances / Cr the bank
// or cash account it came from, and one approved pay item per instalment for
// payroll to take. A loan is paid out once; repeating it changes nothing, and
// paying it out another way is refused.
func (p *payrollRunPort) PayOutLoan(ctx context.Context, req types.PayOutLoanRequest) (types.LoanResult, error) {
	return p.loanStep(ctx, req.ID, "pay_out", nil, func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error) {
		switch status := conv.FirstString(loan, "status"); status {
		case types.LoanApproved:
		case types.LoanActive, types.LoanSettled, types.LoanWrittenOff:
			paidOn, _ := mapDate(loan, "paid_out_on")
			if err := p.refuseOtherPayment(ctx, scope.CompanyID, loanMoney{
				date: paidOn, account: conv.FirstString(loan, "payment_account_id"),
				method: conv.FirstString(loan, "payment_method"), reference: conv.FirstString(loan, "payment_reference"),
			}, req.PaymentAccountID, req.PaymentMethod, req.PaymentDate, req.Reference); err != nil {
				return types.LoanResult{}, err
			}
			out := alreadyDone(loan)
			out.JournalEntryID = conv.FirstString(loan, "journal_id")
			return out, nil
		case types.LoanRequested:
			return types.LoanResult{}, apperr.Validation("this loan is not approved yet")
		default:
			return types.LoanResult{}, apperr.Conflict("this loan was " + status)
		}
		m, err := p.checkLoanMoney(ctx, scope.CompanyID, req.PaymentAccountID, req.PaymentMethod, req.PaymentDate, req.Reference)
		if err != nil {
			return types.LoanResult{}, err
		}
		amount := money.Round(conv.ToFloat64(loan["principal"]), decimals)
		id := conv.FirstString(loan, "id")
		journalID, err := p.postLoan(ctx, loan, "Staff "+loanWord(loan)+" paid out", "employee-loan:"+id, loanReceivable, m.account, amount, m.date)
		if err != nil {
			return types.LoanResult{}, err
		}
		first, ok := mapDate(loan, "first_deduction_date")
		if !ok || first.Before(m.date) {
			// Nothing is taken for the time before the employee had the money.
			first = m.date
		}
		if err := p.addInstallments(ctx, loan, amount, conv.ToFloat64(loan["installment_amount"]), first, decimals); err != nil {
			return types.LoanResult{}, err
		}
		left, status, err := p.moveLoan(ctx, loan, loanEntry{
			kind: types.LoanEntryPaidOut, amount: amount, date: m.date, account: m.account, method: m.method,
			reference: optionalText(m.reference), journalID: optionalJournalID(journalID),
		}, types.LoanSettled, map[string]any{
			"paid_out_on": m.date.Format(time.DateOnly), "payment_account_id": m.account, "payment_method": m.method,
			"payment_reference": optionalText(m.reference), "journal_id": optionalJournalID(journalID),
			"first_deduction_date": first.Format(time.DateOnly),
		}, decimals)
		return types.LoanResult{ID: id, Status: status, Outstanding: left, JournalEntryID: journalID}, err
	})
}

func loanWord(loan map[string]any) string {
	if conv.FirstString(loan, "kind") == types.LoanKindLoan {
		return "loan"
	}
	return "advance"
}

// loanEntries lists a loan's movements.
func (p *payrollRunPort) loanEntries(ctx context.Context, loan map[string]any) ([]map[string]any, error) {
	return allRows(ctx, p.crud.List, types.EntityEmployeeLoanEntry, map[string]any{
		"company_id": conv.FirstString(loan, "company_id"), "loan_id": conv.FirstString(loan, "id"),
	})
}

// RepayLoan records money an employee handed back: Dr the account it went to
// / Cr employee advances. It comes off the last instalments, so the next pay
// is still charged as agreed. The borrower does not record it themselves:
// nothing but their word would say the money came.
func (p *payrollRunPort) RepayLoan(ctx context.Context, req types.LoanRepaymentRequest) (types.LoanResult, error) {
	req.RepaymentID = strings.TrimSpace(req.RepaymentID)
	if uuid.Validate(req.RepaymentID) != nil {
		return types.LoanResult{}, apperr.Validation("repayment_id must be a UUID chosen by the caller")
	}
	details := map[string]any{"amount": req.Amount, "repayment_id": req.RepaymentID}
	return p.loanStep(ctx, req.ID, "repay", details, func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error) {
		amount, err := loanAmount(req.Amount, decimals, "the amount paid back")
		if err != nil {
			return types.LoanResult{}, err
		}
		entries, err := p.loanEntries(ctx, loan)
		if err != nil {
			return types.LoanResult{}, err
		}
		if recorded := findRow(entries, req.RepaymentID); recorded != nil {
			if conv.FirstString(recorded, "entry_type") != types.LoanEntryRepayment || money.ToMinor(-conv.ToFloat64(recorded["amount"]), decimals) != money.ToMinor(amount, decimals) {
				return types.LoanResult{}, apperr.Conflict("repayment " + req.RepaymentID + " was recorded with another amount")
			}
			paidOn, _ := mapDate(recorded, "entry_date")
			if err := p.refuseOtherPayment(ctx, scope.CompanyID, loanMoney{
				date: paidOn, account: conv.FirstString(recorded, "payment_account_id"),
				method: conv.FirstString(recorded, "payment_method"), reference: conv.FirstString(recorded, "reference"),
			}, req.PaymentAccountID, req.PaymentMethod, req.PaymentDate, req.Reference); err != nil {
				return types.LoanResult{}, err
			}
			out := alreadyDone(loan)
			out.JournalEntryID = conv.FirstString(recorded, "journal_id")
			return out, nil
		}
		if conv.FirstString(loan, "status") != types.LoanActive {
			return types.LoanResult{}, apperr.Conflict("nothing is owed on this loan")
		}
		if err := p.notOwnPay(ctx, scope, conv.FirstString(loan, "employee_id"), "this loan is yours; someone else must record what you paid back"); err != nil {
			return types.LoanResult{}, err
		}
		if owed := conv.ToFloat64(loan["outstanding"]); money.ToMinor(amount, decimals) > money.ToMinor(owed, decimals) {
			return types.LoanResult{}, apperr.Validation(fmt.Sprintf("only %.*f is owed on this loan", decimals, owed))
		}
		m, err := p.checkLoanMoney(ctx, scope.CompanyID, req.PaymentAccountID, req.PaymentMethod, req.PaymentDate, req.Reference)
		if err != nil {
			return types.LoanResult{}, err
		}
		if paid, ok := mapDate(loan, "paid_out_on"); ok && m.date.Before(paid) {
			return types.LoanResult{}, apperr.Validation("it cannot be paid back before it was paid out (" + paid.Format(time.DateOnly) + ")")
		}
		if err := p.dropInstallments(ctx, loan, amount, "Paid back outside payroll", decimals); err != nil {
			return types.LoanResult{}, err
		}
		journalID, err := p.postLoan(ctx, loan, "Staff "+loanWord(loan)+" paid back", "employee-loan-repayment:"+req.RepaymentID, m.account, loanReceivable, amount, m.date)
		if err != nil {
			return types.LoanResult{}, err
		}
		left, status, err := p.moveLoan(ctx, loan, loanEntry{
			id: req.RepaymentID, kind: types.LoanEntryRepayment, amount: -amount, date: m.date, account: m.account, method: m.method,
			reference: optionalText(m.reference), journalID: optionalJournalID(journalID),
		}, types.LoanSettled, nil, decimals)
		return types.LoanResult{ID: conv.FirstString(loan, "id"), Status: status, Outstanding: left, JournalEntryID: journalID}, err
	})
}

// WriteOffLoan gives up on what is still owed: Dr general expenses / Cr
// employee advances. It adds nothing to the employee's taxable pay.
func (p *payrollRunPort) WriteOffLoan(ctx context.Context, req types.LoanRequest) (types.LoanResult, error) {
	reason, err := requireReason(req.Reason)
	if err != nil {
		return types.LoanResult{}, err
	}
	return p.loanStep(ctx, req.ID, "write_off", map[string]any{"reason": reason}, func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error) {
		switch conv.FirstString(loan, "status") {
		case types.LoanActive:
		case types.LoanWrittenOff:
			return alreadyDone(loan), nil
		default:
			return types.LoanResult{}, apperr.Conflict("nothing is owed on this loan")
		}
		if err := p.notForSelf(ctx, scope, loan); err != nil {
			return types.LoanResult{}, err
		}
		owed := money.Round(conv.ToFloat64(loan["outstanding"]), decimals)
		if err := p.dropInstallments(ctx, loan, owed, "Written off: "+reason, decimals); err != nil {
			return types.LoanResult{}, err
		}
		entryID, date := uuid.NewString(), companyday.Today(ctx, p.crud, scope.CompanyID, time.Now())
		journalID, err := p.postLoan(ctx, loan, "Staff "+loanWord(loan)+" written off", "employee-loan-write-off:"+entryID, "general_expense", loanReceivable, owed, date)
		if err != nil {
			return types.LoanResult{}, err
		}
		left, status, err := p.moveLoan(ctx, loan, loanEntry{
			id: entryID, kind: types.LoanEntryWriteOff, amount: -owed, date: date, reason: reason, journalID: optionalJournalID(journalID),
		}, types.LoanWrittenOff, map[string]any{"decision_note": reason}, decimals)
		return types.LoanResult{ID: conv.FirstString(loan, "id"), Status: status, Outstanding: left, JournalEntryID: journalID}, err
	})
}

// ReverseLoanEntry undoes a repayment recorded by mistake, or a write-off:
// the amount is owed again and joins the end of the instalments.
func (p *payrollRunPort) ReverseLoanEntry(ctx context.Context, req types.ReverseLoanEntryRequest) (types.LoanResult, error) {
	reason, err := requireReason(req.Reason)
	if err != nil {
		return types.LoanResult{}, err
	}
	entryID := strings.TrimSpace(req.EntryID)
	entry, err := p.crud.Get(ctx, types.EntityEmployeeLoanEntry, entryID)
	if err != nil {
		return types.LoanResult{}, err
	}
	if entry == nil || conv.FirstString(entry, "company_id") != tenant.FromContext(ctx).CompanyID {
		return types.LoanResult{}, apperr.NotFound(types.EntityEmployeeLoanEntry, entryID)
	}
	if kind := conv.FirstString(entry, "entry_type"); kind != types.LoanEntryRepayment && kind != types.LoanEntryWriteOff {
		return types.LoanResult{}, apperr.Validation("only a repayment or a write-off can be undone here; a deduction is undone with its payroll run")
	}
	details := map[string]any{"entry_id": entryID, "reason": reason}
	return p.loanStep(ctx, conv.FirstString(entry, "loan_id"), "reverse_entry", details, func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error) {
		entries, err := p.loanEntries(ctx, loan)
		if err != nil {
			return types.LoanResult{}, err
		}
		for _, row := range entries {
			if conv.FirstString(row, "reverses_entry_id") == entryID {
				return alreadyDone(loan), nil
			}
		}
		if err := p.notForSelf(ctx, scope, loan); err != nil {
			return types.LoanResult{}, err
		}
		items, err := p.loanItems(ctx, loan)
		if err != nil {
			return types.LoanResult{}, err
		}
		next := companyday.Today(ctx, p.crud, scope.CompanyID, time.Now())
		if len(items) > 0 {
			if last, ok := mapDate(items[0], "effective_date"); ok && !last.Before(next) {
				next = monthsAfter(last, 1)
			}
		}
		back := money.Round(-conv.ToFloat64(entry["amount"]), decimals)
		if err := p.addInstallments(ctx, loan, back, conv.ToFloat64(loan["installment_amount"]), next, decimals); err != nil {
			return types.LoanResult{}, err
		}
		return p.undoLoanEntry(ctx, scope, loan, entry, reason, types.LoanSettled, nil, decimals)
	})
}

// undoLoanEntry posts a movement's journal the other way and records its
// reversal, dated today or, when that is later, with the movement itself.
func (p *payrollRunPort) undoLoanEntry(ctx context.Context, scope tenant.Scope, loan, entry map[string]any, reason, emptied string, extra map[string]any, decimals int) (types.LoanResult, error) {
	entryID, signed := conv.FirstString(entry, "id"), money.Round(conv.ToFloat64(entry["amount"]), decimals)
	other := conv.FirstString(entry, "payment_account_id")
	if conv.FirstString(entry, "entry_type") == types.LoanEntryWriteOff {
		other = "general_expense"
	}
	debit, credit, amount := loanReceivable, other, -signed
	if signed > 0 {
		debit, credit, amount = other, loanReceivable, signed
	}
	date := companyday.Today(ctx, p.crud, scope.CompanyID, time.Now())
	if booked, ok := mapDate(entry, "entry_date"); ok && booked.After(date) {
		date = booked
	}
	journalID, err := p.postLoan(ctx, loan, "Staff "+loanWord(loan)+": correction", "employee-loan-reversal:"+entryID, debit, credit, amount, date)
	if err != nil {
		return types.LoanResult{}, err
	}
	left, status, err := p.moveLoan(ctx, loan, loanEntry{
		kind: types.LoanEntryReversal, amount: -signed, date: date, account: optionalText(conv.FirstString(entry, "payment_account_id")),
		method: optionalText(conv.FirstString(entry, "payment_method")), reason: reason, journalID: optionalJournalID(journalID), reversesID: entryID,
	}, emptied, extra, decimals)
	return types.LoanResult{ID: conv.FirstString(loan, "id"), Status: status, Outstanding: left, JournalEntryID: journalID}, err
}
