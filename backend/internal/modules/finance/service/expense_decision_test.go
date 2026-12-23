package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func accrualFinance() *stubFinanceRepo {
	return &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-acc"}}
}

func expenseStatus(t *testing.T, ctx context.Context, mock *testutil.MockEntityRepository, id string) map[string]any {
	t.Helper()
	row, err := crud.NewCRUDPort(mock).Get(ctx, "Expense", id)
	if err != nil || row == nil {
		t.Fatalf("get expense %s: %v", id, err)
	}
	return row
}

func TestApproveExpense_PostsAccrualAndRecordsApprover(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "exp-1", "tenant_id": "t1", "company_id": "c1", "amount": 40.0, "status": "pending"})
	finance := accrualFinance()
	svc, ctx := newHookTestService(t, mock, finance)

	out, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-1"})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if out["status"] != "approved" {
		t.Fatalf("status = %v", out["status"])
	}
	row := expenseStatus(t, ctx, mock, "exp-1")
	if row["status"] != "approved" || row["approved_by"] != "u1" {
		t.Fatalf("expense after approve = %+v", row)
	}
	if finance.createdJournal == nil || finance.createdJournal.ReferenceID != "exp-1" {
		t.Fatal("approving must post the accrual journal")
	}
	if _, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-1"}); err == nil {
		t.Fatal("an approved expense must not be approved (and accrued) twice")
	}
}

func TestExpenseDecision_Refusals(t *testing.T) {
	cases := []struct {
		name    string
		seed    map[string]any
		extra   func(*testutil.MockEntityRepository)
		ctx     func(context.Context) context.Context
		reject  string
		wantErr func(error) bool
	}{
		{
			name:    "missing id",
			seed:    nil,
			wantErr: apperr.IsBadRequest,
		},
		{
			name:    "draft expense",
			seed:    map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "status": "draft"},
			wantErr: apperr.IsBadRequest,
		},
		{
			name:    "another company's expense",
			seed:    map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c2", "amount": 5.0, "status": "pending"},
			wantErr: apperr.IsNotFound,
		},
		{
			name: "own expense",
			seed: map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "status": "pending", "created_by_id": "u1"},
			ctx: func(ctx context.Context) context.Context {
				return tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
			},
			wantErr: apperr.IsForbidden,
		},
		{
			name: "expense reimbursed to the caller",
			seed: map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "status": "pending", "paid_by": "emp-7"},
			ctx: func(ctx context.Context) context.Context {
				return tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u9", EmployeeID: "emp-7", Role: "manager"})
			},
			wantErr: apperr.IsForbidden,
		},
		{
			name: "pending approval request",
			seed: map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "status": "pending"},
			extra: func(m *testutil.MockEntityRepository) {
				m.Seed("ApprovalWorkflow", map[string]any{"id": "aw", "tenant_id": "t1", "company_id": "c1",
					"entity_type": "expense", "entity_id": "e", "status": "pending"})
			},
			wantErr: apperr.IsConflict,
		},
	}
	for _, tc := range cases {
		for _, verb := range []string{"approve", "reject"} {
			t.Run(tc.name+"/"+verb, func(t *testing.T) {
				mock := testutil.NewMockEntityRepository()
				id := ""
				if tc.seed != nil {
					mock.Seed("Expense", tc.seed)
					id = "e"
				}
				if tc.extra != nil {
					tc.extra(mock)
				}
				svc, ctx := newHookTestService(t, mock, accrualFinance())
				if tc.ctx != nil {
					ctx = tc.ctx(ctx)
				}
				var err error
				if verb == "approve" {
					_, err = svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: id})
				} else {
					_, err = svc.RejectExpense(ctx, types.RejectExpenseRequest{ExpenseID: id, Reason: "no receipt"})
				}
				if err == nil || !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
			})
		}
	}
}

func TestRejectExpense_RecordsReasonAndBooksNothing(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "exp-2", "tenant_id": "t1", "company_id": "c1", "amount": 40.0, "status": "pending"})
	finance := accrualFinance()
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.RejectExpense(ctx, types.RejectExpenseRequest{ExpenseID: "exp-2", Reason: "  "}); err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("a rejection needs a reason, got %v", err)
	}
	if _, err := svc.RejectExpense(ctx, types.RejectExpenseRequest{ExpenseID: "exp-2", Reason: strings.Repeat("x", 2001)}); err == nil {
		t.Fatal("an over-long reason must be refused")
	}
	if _, err := svc.RejectExpense(ctx, types.RejectExpenseRequest{ExpenseID: "exp-2", Reason: " no receipt "}); err != nil {
		t.Fatalf("reject: %v", err)
	}
	row := expenseStatus(t, ctx, mock, "exp-2")
	if row["status"] != "rejected" || row["rejection_reason"] != "no receipt" {
		t.Fatalf("expense after reject = %+v", row)
	}
	if finance.createdJournal != nil {
		t.Fatal("a rejected expense must not be booked")
	}
	if _, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-2"}); err == nil {
		t.Fatal("a rejected expense must not be approved")
	}
}

// The last stage of an expense's approval request in the Approvals inbox may
// not be the employee the expense is reimbursed to: approving it there accrues
// it just as the direct approval does, which refuses them.
func TestExpenseChainOutcomeRefusesThePayeesOwnApproval(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "status": "pending", "paid_by": "emp-7", "created_by_id": "clerk"})
	svc, ctx := newHookTestService(t, mock, accrualFinance())
	payee := tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u9", EmployeeID: "emp-7", Role: "manager"})
	if err := svc.applyExpenseChainOutcome(payee, "e", approvalchain.StatusApproved, ""); !apperr.IsForbidden(err) {
		t.Fatalf("payee approving in the inbox: err = %v, want forbidden", err)
	}
	mock.Seed("Expense", map[string]any{"id": "own", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "status": "pending", "paid_by": "emp-1", "created_by_id": "owner"})
	owner := tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner", EmployeeID: "emp-1", Role: "company_admin"})
	if err := svc.applyExpenseChainOutcome(owner, "own", approvalchain.StatusApproved, ""); err != nil {
		t.Fatalf("the only approver, whom the inbox let decide their own: %v", err)
	}
	other := tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u2", EmployeeID: "emp-2", Role: "manager"})
	if err := svc.applyExpenseChainOutcome(other, "e", approvalchain.StatusApproved, ""); err != nil {
		t.Fatalf("another approver: %v", err)
	}
}
