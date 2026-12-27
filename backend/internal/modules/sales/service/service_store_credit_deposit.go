package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DepositStoreCredit records money a customer hands over as store credit, in
// one transaction: the Payment, the drawer pay-in for cash at a register, the
// store credit (customers module, idempotent on the payment) and the journal
// Dr cash/bank / Cr customer credit liability.
func (s *DefaultService) DepositStoreCredit(
	ctx context.Context,
	req types.DepositStoreCreditRequest,
) (*types.DepositStoreCreditResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DepositStoreCredit")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "DepositStoreCredit")

	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	if !req.Amount.IsPositive() {
		return nil, apperr.Validation("amount must be positive")
	}
	method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "cash"
	}
	switch tender.Classify(method) {
	case tender.Cash, tender.Card, tender.Bank:
	default:
		return nil, apperr.Validation("store credit can only be bought with cash, card or bank transfer")
	}
	if err := s.requireTillForCash(ctx, method, req.RegisterID); err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return nil, err
	}
	// A company named only by the request is the scope of every write below.
	ctx = tenant.WithScope(ctx, resolved.Scope)
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	if strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("store credit deposit requires company scope")
	}
	credit := s.customerCredit
	if credit == nil {
		return nil, apperr.Internal("customer credit port not available", nil)
	}
	// A deposit takes money: a retried request must not take it twice.
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.Repo(), companyID)
	if err != nil {
		return nil, err
	}
	amount := req.Amount.Round(int32(decimals))
	if !amount.IsPositive() {
		return nil, apperr.Validation("amount must be positive")
	}
	idemKey := "store-credit-deposit:" + strings.TrimSpace(req.IdempotencyKey)
	now := time.Now()
	out := &types.DepositStoreCreditResponse{Success: true}

	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		existing, err := s.findIdempotencyRecord(txCtx, tenantID, companyID, idemKey)
		if err != nil {
			return err
		}
		if existing != nil {
			out.PaymentID, err = s.replayMoneyInPayment(txCtx, existing, "store_credit_deposit", customerID, method, amount, decimals)
			if err != nil {
				return err
			}
			out.Replayed = true
			return nil
		}
		repo := s.Repo()
		paymentID := uuid.New().String()
		payment := types.Payment{
			BaseModel: types.BaseModel{
				ID:        paymentID,
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			PaymentType:     "store_credit_deposit",
			ReferenceType:   "customer",
			ReferenceID:     customerID,
			ReferenceNumber: strings.TrimSpace(req.Reference),
			CustomerID:      customerID,
			PaymentMethod:   method,
			Direction:       paymentflow.In,
			Status:          "completed",
			Amount:          amount.InexactFloat64(),
			Notes:           req.Notes,
			RegisterID:      req.RegisterID,
			SessionID:       req.SessionID,
		}
		if err := s.insertPayment(txCtx, repo, payment); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.store_credit_deposit.payment_failed", "sales.service", "deposit", err)
		}
		notes := strings.TrimSpace(req.Notes)
		if notes == "" {
			notes = "Store credit deposit"
		}
		res, err := credit.IssueStoreCredit(txCtx, plugincaps.StoreCreditRequest{
			TenantID:        tenantID,
			CompanyID:       companyID,
			CustomerID:      customerID,
			Amount:          amount.InexactFloat64(),
			ReferenceType:   "payment",
			ReferenceID:     paymentID,
			ReferenceNumber: strings.TrimSpace(req.Reference),
			TransactionType: "deposit",
			PaymentMethod:   method,
			Notes:           notes,
		})
		if err != nil {
			return err
		}
		out.PaymentID = paymentID
		out.StoreCreditBalance = res.BalanceAfter
		out.JournalID, err = s.postStoreCreditDepositJournal(txCtx, companyID, paymentID, method, strings.TrimSpace(req.RegisterID), amount)
		if err != nil {
			return err
		}
		if err := s.recordPaymentCash(txCtx, types.SettleCustomerDueRequest{
			RegisterID: strings.TrimSpace(req.RegisterID),
			SessionID:  strings.TrimSpace(req.SessionID),
		}, tenantID, companyID, paymentID, method, "store_credit_deposit", amount); err != nil {
			return err
		}
		if _, err := repo.Create(txCtx, "IdempotencyRecord", map[string]any{
			"id":         uuid.New().String(),
			"tenant_id":  tenantID,
			"company_id": companyID,
			"key":        idemKey,
			"sale_id":    paymentID,
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if pgerr.IsUniqueViolationOf(err, "idx_idempotency_records_tenant_company_key") {
			existing, lookupErr := s.findIdempotencyRecord(ctx, tenantID, companyID, idemKey)
			if lookupErr != nil {
				return nil, lookupErr
			}
			if existing != nil {
				paymentID, replayErr := s.replayMoneyInPayment(ctx, existing, "store_credit_deposit", customerID, method, amount, decimals)
				if replayErr != nil {
					return nil, replayErr
				}
				out = &types.DepositStoreCreditResponse{Success: true, PaymentID: paymentID, Replayed: true}
				if err := s.fillReplayedStoreCredit(ctx, customerID, out); err != nil {
					return nil, err
				}
				return out, nil
			}
		}
		return nil, err
	}
	if out.Replayed {
		if err := s.fillReplayedStoreCredit(ctx, customerID, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// fillReplayedStoreCredit reports the customer's current store credit on a
// replay (the POS shows it; zero would read as "credit gone").
func (s *DefaultService) fillReplayedStoreCredit(ctx context.Context, customerID string, out *types.DepositStoreCreditResponse) error {
	info, err := s.customerLookup.GetCustomer(ctx, customerID)
	if err != nil {
		return err
	}
	if info == nil {
		return apperr.NotFoundMsg("customer not found")
	}
	out.StoreCreditBalance = info.StoreCredit
	return nil
}

// postStoreCreditDepositJournal posts Dr the tender's account (as a sale
// with that tender), Cr customer credit liability (finance resolves or adds
// both accounts).
func (s *DefaultService) postStoreCreditDepositJournal(
	ctx context.Context,
	companyID, paymentID, method, registerID string,
	amount decimal.Decimal,
) (string, error) {
	if !amount.IsPositive() {
		return "", nil
	}
	value := amount.InexactFloat64()
	return s.postJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   companyID,
		Date:        companyFiscalDate(ctx, s.deps.CRUD, companyID),
		Description: "Customer store credit deposit",
		Lines: []plugincaps.JournalLine{
			{AccountID: saleTenderAccount(method), Debit: value, Description: "Store credit deposit received"},
			{AccountID: saleAcctCustomerCredit, Credit: value, Description: "Store credit owed to customer"},
		},
		DedupeKey:     "store-credit-deposit:" + paymentID,
		ReferenceType: "payment",
		ReferenceID:   paymentID,
		JournalType:   "payment",
		CostSource:    plugincaps.CostSource{RegisterID: registerID},
	})
}
