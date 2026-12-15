package service

import (
	"testing"

	"github.com/google/uuid"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRemittanceReplayChecksPaymentDetails(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed(payrolltypes.EntityPayrollLiability, map[string]any{
		"id": "liability", "tenant_id": "t1", "company_id": "c1", "liability": payrolltypes.LiabilityIncomeTax, "outstanding": 90.0,
	})
	paidAccount, otherAccount := uuid.NewString(), uuid.NewString()
	for code, id := range map[string]string{"BANK-1": paidAccount, "BANK-2": otherAccount} {
		repo.Seed("Account", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "account_code": code, "account_type": "asset", "account_subtype": "bank",
		})
	}
	base := payrolltypes.RemitPayrollLiabilityRequest{
		RemittanceID: uuid.NewString(), Liability: payrolltypes.LiabilityIncomeTax, Amount: 10,
		Reference: "TAX-RECEIPT-1", PaymentDate: "2026-09-20", PaymentAccountID: "BANK-1",
	}
	repo.Seed(payrolltypes.EntityPayrollRemittance, map[string]any{
		"id": base.RemittanceID, "tenant_id": "t1", "company_id": "c1", "liability": base.Liability, "amount": base.Amount,
		"payment_date": base.PaymentDate, "payment_account_id": paidAccount, "reference": base.Reference, "journal_id": "booked-journal",
	})
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	service := &payrollRunPort{crud: crud.NewCRUDPort(repo), txMgr: testutil.NoOpTxManager{}}
	for _, req := range []payrolltypes.RemitPayrollLiabilityRequest{base, {
		RemittanceID: base.RemittanceID, Liability: base.Liability, Amount: base.Amount,
		Reference: base.Reference, PaymentDate: base.PaymentDate, PaymentAccountID: paidAccount,
	}} {
		got, err := service.RemitPayrollLiability(ctx, req)
		if err != nil || !got.AlreadyRecorded || got.JournalID != "booked-journal" {
			t.Fatalf("same payment replay = %+v, %v", got, err)
		}
	}
	for name, change := range map[string]func(*payrolltypes.RemitPayrollLiabilityRequest){
		"date":      func(req *payrolltypes.RemitPayrollLiabilityRequest) { req.PaymentDate = "2026-09-21" },
		"reference": func(req *payrolltypes.RemitPayrollLiabilityRequest) { req.Reference = "TAX-RECEIPT-2" },
		"account":   func(req *payrolltypes.RemitPayrollLiabilityRequest) { req.PaymentAccountID = "BANK-2" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := base
			change(&changed)
			if _, err := service.RemitPayrollLiability(ctx, changed); !apperr.IsConflict(err) {
				t.Fatalf("different payment replay = %v, want conflict", err)
			}
		})
	}
}
