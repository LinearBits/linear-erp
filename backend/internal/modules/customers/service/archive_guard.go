package service

import (
	"context"
	"fmt"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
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
	if owed := conv.ToFloat64(row["account_balance"]); math.Abs(owed) >= 0.005 {
		if owed > 0 {
			return apperr.Conflict(fmt.Sprintf("%s still owes %.2f; settle the balance before archiving them", name, owed))
		}
		return apperr.Conflict(fmt.Sprintf("%s has a credit of %.2f on account; refund or use it before archiving them", name, -owed))
	}
	if credit := conv.ToFloat64(row["store_credit_balance"]); credit >= 0.005 {
		return apperr.Conflict(fmt.Sprintf("%s has %.2f store credit; use or refund it before archiving them", name, credit))
	}
	return nil
}
