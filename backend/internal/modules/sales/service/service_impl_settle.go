package service

import (
	"github.com/shopspring/decimal"

	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) SettleCustomerDue(
	ctx context.Context,
	req types.SettleCustomerDueRequest,
) (*types.SettleCustomerDueResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.SettleCustomerDue")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "SettleCustomerDue")
	req.CustomerID = strings.TrimSpace(req.CustomerID)

	if req.CustomerID == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	if req.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, apperr.Validation("amount must be positive")
	}

	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return nil, err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	tenantID := resolved.TenantID
	companyID := resolved.CompanyID
	if strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("settlement requires company scope")
	}
	paymentMethod := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	switch tender.Classify(paymentMethod) {
	case tender.Cash, tender.Card, tender.Bank:
	default:
		// Money has to come in: store credit, gift cards, points or "on
		// account" pay nothing off a receivable.
		return nil, apperr.Validation("a customer balance is settled with cash, card or bank transfer (payment_method)")
	}
	if err := s.requireTillForCash(ctx, paymentMethod, req.RegisterID); err != nil {
		return nil, err
	}
	now := time.Now()
	customerID := req.CustomerID
	// A settlement takes money: a retried request must not take it twice.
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
	idemKey := "settle:" + strings.TrimSpace(req.IdempotencyKey)

	var (
		paymentID   string
		payment     types.Payment
		journalID   string
		allocations []types.SettleAllocation
		unapplied   decimal.Decimal
		replayed    bool
	)

	tryReplay := func(txCtx context.Context) error {
		existing, err := s.findIdempotencyRecord(txCtx, tenantID, companyID, idemKey)
		if err != nil || existing == nil {
			return err
		}
		paymentID, err = s.replayMoneyInPayment(txCtx, existing, "customer_settlement", customerID, paymentMethod, amount, decimals)
		replayed = err == nil
		return err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := tryReplay(txCtx); err != nil || replayed {
			return err
		}
		repo := s.Repo()
		// What the customer owes now (this also locks the customer, so
		// concurrent settlements take turns); a settlement pays no more.
		owed, err := s.receivables.RefreshCustomerBalance(txCtx, customerID, false)
		if err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.customer_due.balance_read_failed", "sales.service", "settle", err)
		}
		// A duplicate may have settled the balance while this request waited for the customer lock.
		if err := tryReplay(txCtx); err != nil || replayed {
			return err
		}
		if amount.GreaterThan(decimal.NewFromFloat(owed).Round(int32(decimals))) {
			return apperr.Validation(fmt.Sprintf("the settlement amount exceeds customer balance (%s owed)", money.Text(owed, decimals)))
		}

		pricing, err := s.companySalePricing(txCtx, tenantID, companyID)
		if err != nil {
			return err
		}
		paymentID = uuid.New().String()
		payment = types.Payment{
			BaseModel: types.BaseModel{
				ID:        paymentID,
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			PaymentType:     "customer_settlement",
			ReferenceType:   "customer",
			ReferenceID:     customerID,
			ReferenceNumber: strings.TrimSpace(req.Reference),
			CustomerID:      customerID,
			PaymentMethod:   paymentMethod,
			Direction:       paymentflow.In,
			Status:          "completed",
			Currency:        pricing.Currency,
			ExchangeRate:    1,
			Amount:          amount.InexactFloat64(),
			Notes:           req.Notes,
			RegisterID:      req.RegisterID,
			SessionID:       req.SessionID,
		}
		if err := s.insertPayment(txCtx, repo, payment); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.customer_due.payment_create_failed", "sales.service", "settle", err)
		}

		// Finance applies it to the customer's open invoices, oldest due
		// first; the rest stays on the account as a credit.
		settled, rest, err := s.receivables.AllocatePaymentToOpenInvoices(txCtx, paymentID)
		if err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.customer_due.allocation_failed", "sales.service", "settle", err)
		}
		for _, a := range settled {
			allocations = append(allocations, types.SettleAllocation{
				InvoiceID: a.InvoiceID, Amount: decimal.NewFromFloat(a.Amount), BalanceDue: decimal.NewFromFloat(a.BalanceDue), SaleID: a.SaleID,
			})
		}
		unapplied = decimal.NewFromFloat(rest)
		newBalance, err := s.receivables.RefreshCustomerBalance(txCtx, customerID, false)
		if err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.customer_due.balance_update_failed", "sales.service", "settle", err)
		}

		if _, err := createRecord(txCtx, repo, "CustomerTransaction", map[string]any{
			"id":               uuid.New().String(),
			"tenant_id":        tenantID,
			"company_id":       companyID,
			"customer_id":      customerID,
			"transaction_type": "payment",
			"reference_type":   "payment",
			"reference_id":     paymentID,
			"payment_method":   paymentMethod,
			"amount":           amount.Neg().InexactFloat64(),
			"balance_after":    newBalance,
			"notes":            req.Notes,
			"created_at":       now,
			"updated_at":       now,
		}); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.customer_due.transaction_create_failed", "sales.service", "settle", err)
		}

		journalID, err = s.postSettlementJournal(txCtx, companyID, paymentID, paymentMethod, req.RegisterID, amount)
		if err != nil {
			return err
		}

		if err := s.recordPaymentCash(txCtx, req, tenantID, companyID, paymentID, paymentMethod, "customer_settlement", amount); err != nil {
			return err
		}

		// Unique (tenant, company, key): a concurrent duplicate fails here and
		// rolls back; its caller then answers with the winner's payment.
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
		if pgerr.IsUniqueViolationOf(err, idempotencyRecordKeyConstraint) {
			if replayErr := tryReplay(ctx); replayErr != nil {
				return nil, replayErr
			}
			if replayed {
				return &types.SettleCustomerDueResponse{Success: true, PaymentID: paymentID, Replayed: true}, nil
			}
		}
		return nil, err
	}
	if replayed {
		return &types.SettleCustomerDueResponse{Success: true, PaymentID: paymentID, Replayed: true}, nil
	}

	logging.DomainEvent(
		ctx, "sales.customer_due.settled",
		slog.String("customer_id", customerID),
		slog.Float64("amount", amount.InexactFloat64()),
		slog.String("tenant_id", tenantID),
		slog.String("company_id", companyID),
	)

	if allocations == nil {
		allocations = []types.SettleAllocation{}
	}
	return &types.SettleCustomerDueResponse{
		Success:     true,
		PaymentID:   paymentID,
		Payment:     &payment,
		JournalID:   journalID,
		Allocations: allocations,
		Unapplied:   unapplied.InexactFloat64(),
	}, nil
}

func (s *DefaultService) replayMoneyInPayment(
	ctx context.Context,
	record map[string]any,
	paymentType, customerID, paymentMethod string,
	amount decimal.Decimal,
	decimals int,
) (string, error) {
	paymentID := crud.Stringify(record["sale_id"])
	payment, err := s.Repo().Get(ctx, "Payment", paymentID)
	if err != nil {
		return "", err
	}
	if payment == nil ||
		crud.Stringify(payment["tenant_id"]) != crud.Stringify(record["tenant_id"]) ||
		crud.Stringify(payment["company_id"]) != crud.Stringify(record["company_id"]) {
		return "", apperr.Conflict("idempotency key already used for a different payment")
	}
	storedAmount, ok := conv.AsFloat64(payment["amount"])
	if !ok ||
		crud.Stringify(payment["payment_type"]) != paymentType ||
		crud.Stringify(payment["status"]) != "completed" ||
		crud.Stringify(payment["customer_id"]) != customerID ||
		strings.ToLower(strings.TrimSpace(crud.Stringify(payment["payment_method"]))) != paymentMethod ||
		!decimal.NewFromFloat(storedAmount).Round(int32(decimals)).Equal(amount) {
		return "", apperr.Conflict("idempotency key already used for a different payment")
	}
	return paymentID, nil
}

func (s *DefaultService) GetRecentSales(
	ctx context.Context,
	req types.GetRecentSalesRequest,
) (*types.GetRecentSalesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetRecentSales")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "GetRecentSales")
	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return nil, err
	}
	filters := plugincaps.RoleRecordFilters(ctx, s.auth, "Sale", map[string]any{
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
	})

	page := req.Page
	size := req.Size
	if size == 0 {
		size = req.Limit
	}
	res := pagination.Resolve(page, size)

	// Newest first: a plain list reads in id order, and sale ids are random.
	result, err := s.Repo().QueryEntityPage(ctx, "Sale", plugincaps.QueryPageParams{
		Filters: filters, Sort: "-created_at,-id", Limit: res.Size, Offset: res.Offset, IncludeTotal: true,
	})
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.recent.list_failed", "sales.service", "get_recent", err)
	}
	sales := result.Items
	total := int64(len(sales))
	if result.Total != nil {
		total = *result.Total
	}
	typedSales := make([]types.Sale, 0, len(sales))
	for _, it := range sales {
		ts, err := conv.ToStructResult[*types.Sale](it)
		if err != nil {
			return nil, err
		}
		typedSales = append(typedSales, *ts)
	}

	return &types.GetRecentSalesResponse{
		Sales: typedSales,
		Total: total,
		Page:  int(res.Page),
		Size:  int(res.Size),
	}, nil
}
