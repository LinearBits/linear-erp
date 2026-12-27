package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// guardCustomerArchive keeps a customer with money on their account in the
// active list: what they owe, or the credit the shop owes them, is settled
// (or refunded) first. It runs in the archive's transaction, so a refusal
// leaves the customer active.
func (s *DefaultService) guardCustomerArchive(ctx context.Context, id, action string) error {
	if action != crud.LifecycleArchive || s.crud == nil {
		return nil
	}
	row, err := s.crud.Get(ctx, "Customer", id)
	if err != nil || row == nil {
		return err
	}
	name := conv.AsString(row["full_name"])
	companyID := conv.AsString(row["company_id"])
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.crud, companyID)
	if err != nil {
		return err
	}
	if owed := money.Round(conv.ToFloat64(row["account_balance"]), decimals); owed != 0 {
		if owed > 0 {
			return apperr.Conflict(fmt.Sprintf("%s still owes %s; settle the balance before archiving them", name, money.Text(owed, decimals)))
		}
		return apperr.Conflict(fmt.Sprintf("%s has a credit of %s on account; refund or use it before archiving them", name, money.Text(-owed, decimals)))
	}
	if credit := money.Round(conv.ToFloat64(row["store_credit_balance"]), decimals); credit > 0 {
		return apperr.Conflict(fmt.Sprintf("%s has %s store credit; use or refund it before archiving them", name, money.Text(credit, decimals)))
	}
	return nil
}
