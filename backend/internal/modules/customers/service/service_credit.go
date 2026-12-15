package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Store-credit ledger labels (CustomerTransaction.transaction_type).
const (
	StoreCreditIssueType      = "store_credit_issue"
	StoreCreditRedemptionType = "store_credit_redemption"
)

// IssueStoreCredit adds store credit (store_credit_balance) and records the
// CustomerTransaction in one transaction. Every store-credit issue goes
// through here: return credits, void restores of a store_credit tender,
// deposits.
func (s *DefaultService) IssueStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.IssueStoreCredit")
	defer span.End()
	return s.moveStoreCredit(ctx, req, 1, StoreCreditIssueType)
}

// RedeemStoreCredit spends store credit; it never goes below zero and never
// touches the receivable.
func (s *DefaultService) RedeemStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RedeemStoreCredit")
	defer span.End()
	return s.moveStoreCredit(ctx, req, -1, StoreCreditRedemptionType)
}

func (s *DefaultService) moveStoreCredit(
	ctx context.Context,
	req plugincaps.StoreCreditRequest,
	sign float64,
	defaultType string,
) (*plugincaps.StoreCreditResult, error) {
	if math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) {
		return nil, apperr.Validation("store credit amount must be positive")
	}
	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	refType := strings.TrimSpace(req.ReferenceType)
	refID := strings.TrimSpace(req.ReferenceID)
	if refType == "" || refID == "" {
		return nil, apperr.Validation("reference_type and reference_id are required")
	}
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(resolved.CompanyID) == "" {
		return nil, apperr.Forbidden("store credit requires company scope")
	}
	// Minor units of the company currency, like the
	// customer_credit_liability journal it mirrors.
	decimals, err := plugincaps.CompanyDecimals(ctx, s.crud, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	amount := money.Round(req.Amount, decimals)
	if amount <= 0 {
		return nil, apperr.Validation("store credit amount must be positive")
	}
	if !validate.NumericFitsScale(amount, 10, 4) {
		return nil, apperr.Validation("store credit amount exceeds the supported range")
	}
	requestedType := strings.TrimSpace(req.TransactionType)
	txType := requestedType
	if txType == "" {
		txType = defaultType
	}
	performedBy := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if performedBy == "" {
		performedBy = strings.TrimSpace(req.PerformedBy)
	}
	paymentMethod := strings.TrimSpace(req.PaymentMethod)
	if paymentMethod == "" {
		paymentMethod = "store_credit"
	}

	out := &plugincaps.StoreCreditResult{}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Serialize same-reference calls so the lookup below is
		// authoritative (a racer blocks, then sees the committed row).
		if lerr := s.custRepo.AcquireCreditIdempotencyLock(txCtx, resolved.TenantID, resolved.CompanyID, refType, refID); lerr != nil {
			return apperr.Internal("acquire store credit idempotency lock", lerr)
		}
		existing, lerr := s.custRepo.FindTransactionByReference(txCtx, resolved.TenantID, resolved.CompanyID, refType, refID)
		if lerr != nil {
			return apperr.Internal("lookup prior store credit", lerr)
		}
		if existing != nil {
			if existing.CustomerID != customerID || existing.Amount*sign <= 0 ||
				money.ToMinor(existing.Amount, decimals) != money.ToMinor(sign*amount, decimals) ||
				(requestedType != "" && existing.TransactionType != requestedType) ||
				(txType == "goodwill" && existing.Notes != strings.TrimSpace(req.Notes)) {
				return apperr.Conflict(fmt.Sprintf("reference %s %s is already recorded with different store credit details", refType, refID))
			}
			out.BalanceAfter = existing.BalanceAfter
			out.BalanceBefore = existing.BalanceAfter - existing.Amount
			out.TransactionID = existing.ID
			out.Idempotent = true
			return nil
		}
		before, after, berr := s.custRepo.AdjustStoreCredit(txCtx, resolved.TenantID, resolved.CompanyID, customerID, sign*amount)
		if berr != nil {
			return berr
		}
		if !validate.NumericFitsScale(after, 10, 4) {
			return apperr.Validation("store credit balance exceeds the supported range")
		}
		notes := strings.TrimSpace(req.Notes)
		if notes == "" && strings.TrimSpace(req.ReferenceNumber) != "" {
			notes = refType + " " + strings.TrimSpace(req.ReferenceNumber)
		}
		row := &types.CustomerTransaction{
			BaseModel: types.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  resolved.TenantID,
				CompanyID: resolved.CompanyID,
			},
			CustomerID:      customerID,
			TransactionType: txType,
			Amount:          sign * amount,
			BalanceAfter:    after,
			ReferenceType:   refType,
			ReferenceID:     refID,
			Notes:           notes,
			PerformedBy:     performedBy,
			PaymentMethod:   paymentMethod,
		}
		if cerr := s.custRepo.CreateTransaction(txCtx, row); cerr != nil {
			if pgerr.IsUniqueViolation(cerr) {
				return apperr.Conflict("duplicate store credit for reference")
			}
			return apperr.Internal("record store credit transaction", cerr)
		}
		out.BalanceBefore = before
		out.BalanceAfter = after
		out.TransactionID = row.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
