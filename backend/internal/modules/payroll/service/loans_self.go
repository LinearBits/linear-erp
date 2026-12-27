package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetMyLoans returns the caller's own advances and loans, newest first, and
// whether the company lets staff ask for one.
func (s *Service) GetMyLoans(ctx context.Context, _ types.MyLoansRequest) (*types.MyLoansResponse, error) {
	employeeID, err := s.ownEmployeeID(ctx)
	if err != nil {
		return nil, err
	}
	companyID := tenant.FromContext(ctx).CompanyID
	settings, err := hrsettings.Load(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return nil, err
	}
	out := &types.MyLoansResponse{CanRequest: settings.StaffLoanRequests, Loans: []types.MyLoan{}}
	if out.Currency, err = plugincaps.CompanyCurrency(ctx, s.deps.CRUD, companyID); err != nil {
		return nil, err
	}
	loans, err := allRows(ctx, s.deps.CRUD.List, types.EntityEmployeeLoan, map[string]any{"company_id": companyID, "employee_id": employeeID})
	if err != nil || len(loans) == 0 {
		return out, err
	}
	waiting, err := allRows(ctx, s.deps.CRUD.List, types.EntityPayrollPayItem, map[string]any{
		"company_id": companyID, "employee_id": employeeID, "source_type": types.PayItemSourceLoan, "status": types.PayItemApproved,
	})
	if err != nil {
		return nil, err
	}
	next := map[string]map[string]any{}
	for _, item := range waiting {
		loan := mapString(item, "source_id")
		if first := next[loan]; first == nil || payrollDate(item, "effective_date") < payrollDate(first, "effective_date") {
			next[loan] = item
		}
	}
	for _, row := range loans {
		if mapString(row, "employee_id") != employeeID {
			continue
		}
		loan := types.MyLoan{
			ID: mapString(row, "id"), Kind: mapString(row, "kind"), Status: mapString(row, "status"),
			Principal: conv.ToFloat64(row["principal"]), Outstanding: conv.ToFloat64(row["outstanding"]),
			InstallmentAmount: conv.ToFloat64(row["installment_amount"]), FirstDeductionDate: dateOnly(row["first_deduction_date"]),
			Reason: mapString(row, "reason"), DecisionNote: mapString(row, "decision_note"), CreatedAt: mapString(row, "created_at"),
		}
		if item := next[loan.ID]; item != nil {
			loan.NextDeductionDate, loan.NextDeductionAmount = dateOnly(item["effective_date"]), conv.ToFloat64(item["amount"])
		}
		out.Loans = append(out.Loans, loan)
	}
	sort.SliceStable(out.Loans, func(i, j int) bool { return out.Loans[i].CreatedAt > out.Loans[j].CreatedAt })
	return out, nil
}

// RequestLoan is an employee asking for an advance or a loan of their own,
// where the company lets them. One request waits for an answer at a time.
func (s *Service) RequestLoan(ctx context.Context, req types.RequestLoanRequest) (*types.LoanResult, error) {
	employeeID, err := s.ownEmployeeID(ctx)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	req.RequestID = strings.TrimSpace(req.RequestID)
	if uuid.Validate(req.RequestID) != nil {
		return nil, apperr.Validation("request_id must be a UUID chosen by the caller")
	}
	settings, err := hrsettings.Load(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	if !settings.StaffLoanRequests {
		return nil, apperr.Forbidden("your company does not take requests for advances here; ask whoever runs payroll")
	}
	loan := map[string]any{
		"id": req.RequestID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
		"kind": req.Kind, "principal": req.Principal, "installment_amount": req.InstallmentAmount,
		"first_deduction_date": req.FirstDeductionDate, "reason": req.Reason,
		"status": types.LoanRequested, "outstanding": 0, "created_by_id": scope.UserID,
	}
	if err := s.checkLoan(ctx, loan); err != nil {
		return nil, err
	}
	if first, ok := mapDate(loan, "first_deduction_date"); ok && first.Before(companyday.Today(ctx, s.deps.CRUD, scope.CompanyID, time.Now())) {
		return nil, apperr.Validation("the first deduction cannot be in the past")
	}
	out := &types.LoanResult{ID: req.RequestID, Status: types.LoanRequested}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		if err := lockKey(txCtx, "employee_loans:"+scope.CompanyID+":"+employeeID); err != nil {
			return err
		}
		stored, err := allRows(txCtx, s.deps.CRUD.List, types.EntityEmployeeLoan, map[string]any{"company_id": scope.CompanyID, "employee_id": employeeID})
		if err != nil {
			return err
		}
		if recorded := findRow(stored, req.RequestID); recorded != nil {
			if mapString(recorded, "status") == types.LoanRequested && !sameLoanTerms(recorded, loan) {
				return apperr.Conflict("this request was sent before with other details; reload and check it")
			}
			*out = alreadyDone(recorded)
			return nil
		}
		for _, row := range stored {
			if mapString(row, "status") == types.LoanRequested {
				return apperr.Conflict("you already have a request waiting for an answer")
			}
		}
		_, err = createRecord(txCtx, s.deps.CRUD, types.EntityEmployeeLoan, loan)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !out.AlreadyDone {
		s.deps.Audit.Write(ctx, types.EntityEmployeeLoan, out.ID, "request", nil)
	}
	return out, nil
}

// sameLoanTerms compares two loans' terms, both already normalized.
func sameLoanTerms(a, b map[string]any) bool {
	first, _ := mapDate(a, "first_deduction_date")
	second, _ := mapDate(b, "first_deduction_date")
	return mapString(a, "kind") == mapString(b, "kind") && first.Equal(second) &&
		conv.ToFloat64(a["principal"]) == conv.ToFloat64(b["principal"]) &&
		conv.ToFloat64(a["installment_amount"]) == conv.ToFloat64(b["installment_amount"])
}

// WithdrawMyLoanRequest takes back the caller's own request while nobody has
// decided on it.
func (p *payrollRunPort) WithdrawMyLoanRequest(ctx context.Context, req types.LoanRequest) (types.LoanResult, error) {
	return p.loanStep(ctx, req.ID, "withdraw", nil, func(ctx context.Context, scope tenant.Scope, loan map[string]any, _ int) (types.LoanResult, error) {
		own, err := p.ownEmployeeIDs(ctx, scope.CompanyID, scope.UserID)
		if err != nil {
			return types.LoanResult{}, err
		}
		if !own[conv.FirstString(loan, "employee_id")] {
			return types.LoanResult{}, apperr.NotFound(types.EntityEmployeeLoan, conv.FirstString(loan, "id"))
		}
		switch conv.FirstString(loan, "status") {
		case types.LoanRequested:
			return p.setLoanStatus(ctx, loan, types.LoanCancelled, map[string]any{"decision_note": "Withdrawn by the employee"})
		case types.LoanCancelled:
			return alreadyDone(loan), nil
		}
		return types.LoanResult{}, apperr.Conflict("this request was already decided")
	})
}
