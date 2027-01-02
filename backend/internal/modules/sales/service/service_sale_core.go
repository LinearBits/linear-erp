package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/domain/events"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type saleParams = sale.Params

// salePaymentDetails builds the sale's payment_details from the request's
// tender fields: the tenders, redemptions and references the void, return and
// receipt flows read back.
func salePaymentDetails(req types.ProcessSaleRequest) ([]byte, error) {
	details := map[string]any{}
	rawFields := []struct {
		key string
		raw json.RawMessage
	}{
		{"split_payments", req.SplitPayments},
		{"gift_card_redemptions", req.GiftCards},
		{"applied_promotions", req.AppliedPromos},
	}
	for _, f := range rawFields {
		if len(f.raw) == 0 || string(f.raw) == "null" {
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(f.raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, apperr.BadRequest("invalid " + f.key)
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return nil, apperr.BadRequest("invalid " + f.key)
		}
		details[f.key] = value
	}
	if req.TipAmount.IsPositive() {
		details["tip_amount"] = req.TipAmount.InexactFloat64()
	}
	if !req.LoyaltyDiscount.IsZero() || !req.LoyaltyRedeemed.IsZero() {
		details["loyalty"] = map[string]float64{
			"discount":        req.LoyaltyDiscount.InexactFloat64(),
			"points_redeemed": req.LoyaltyRedeemed.InexactFloat64(),
		}
	}
	if len(req.PaymentDetails.CardReferences) > 0 {
		details["card_references"] = req.PaymentDetails.CardReferences
	}
	if len(req.PaymentDetails.TenderReferences) > 0 {
		refs, err := cleanTenderReferences(req.PaymentDetails.TenderReferences)
		if err != nil {
			return nil, err
		}
		details["tender_references"] = refs
	}
	if id := strings.TrimSpace(req.PaymentDetails.ExchangeReturnID); id != "" {
		details["exchange_return_id"] = id
	}
	if id := strings.TrimSpace(req.PaymentDetails.OriginalSaleID); id != "" {
		details["original_sale_id"] = id
	}
	if len(details) == 0 {
		return nil, nil
	}
	return json.Marshal(details)
}

func (s *DefaultService) parseSaleParams(
	ctx context.Context,
	req types.ProcessSaleRequest,
) (saleParams, context.Context, error) {
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return saleParams{}, ctx, err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)

	Subtotal := req.Subtotal
	Tax := req.Tax
	Discount := req.Discount
	if err := validateSaleAmounts(Subtotal, Tax, Discount); err != nil {
		return saleParams{}, ctx, err
	}
	if !saleAmountIsFinite(req.Total) {
		return saleParams{}, ctx, apperr.Validation("total must be a finite number")
	}
	if !saleAmountIsFinite(req.TipAmount) || req.TipAmount.IsNegative() {
		return saleParams{}, ctx, apperr.Validation("tip_amount must be a non-negative finite number")
	}
	Currency := saleCurrencyOrDefault(req.Currency)
	PaymentMethod := strings.TrimSpace(req.PaymentMethod)
	PaymentDetails, err := salePaymentDetails(req)
	if err != nil {
		return saleParams{}, ctx, err
	}

	SaleID := saleID(resolved.TenantID, resolved.CompanyID, req.IdempotencyKey)

	Items := req.Items
	if err := withoutServiceChargeLines(Items); err != nil {
		return saleParams{}, ctx, err
	}
	OrderType, err := saleOrderType(req.OrderType)
	if err != nil {
		return saleParams{}, ctx, err
	}
	var ServiceCharge decimal.Decimal
	if req.ServiceCharge != nil {
		if ServiceCharge = *req.ServiceCharge; !saleAmountIsFinite(ServiceCharge) || ServiceCharge.IsNegative() {
			return saleParams{}, ctx, apperr.Validation("service_charge must be a non-negative finite number")
		}
	}
	Total := resolvedSaleTotal(Subtotal.Add(ServiceCharge), Tax, Discount, req.Total)

	return saleParams{
		SaleID:                 SaleID,
		TenantID:               resolved.TenantID,
		CompanyID:              resolved.CompanyID,
		Items:                  Items,
		Subtotal:               Subtotal,
		Tax:                    Tax,
		Discount:               Discount,
		Total:                  Total,
		PaymentMethod:          PaymentMethod,
		PaymentDetails:         PaymentDetails,
		ExchangeReturnID:       strings.TrimSpace(req.PaymentDetails.ExchangeReturnID),
		OriginalSaleID:         strings.TrimSpace(req.PaymentDetails.OriginalSaleID),
		AmountReceived:         req.AmountReceived,
		ChangeGiven:            req.ChangeGiven,
		Currency:               Currency,
		CustomerID:             req.CustomerID,
		CustomerName:           req.CustomerName,
		RegisterID:             req.RegisterID,
		SessionID:              req.SessionID,
		QueuedAt:               req.QueuedAt,
		CartTabID:              strings.TrimSpace(req.CartTabID),
		CashierName:            req.CashierName,
		SalesRepID:             strings.TrimSpace(req.SalesRepID),
		AmountToAcct:           req.AmountToAccount,
		TipAmount:              req.TipAmount,
		WarehouseID:            req.WarehouseID,
		Notes:                  req.Notes,
		VerifiedAge:            req.VerifiedAge,
		OrderType:              OrderType,
		ServiceCharge:          ServiceCharge,
		OnlineOrderID:          strings.TrimSpace(req.OnlineOrderID),
		AppliedPromos:          req.AppliedPromos,
		CouponCode:             strings.TrimSpace(req.CouponCode),
		CouponDiscount:         req.CouponDiscount,
		DiscountApprovalToken:  strings.TrimSpace(req.DiscountApprovalToken),
		TaxExemptOverride:      req.TaxExemptOverride,
		TaxExemptReason:        strings.TrimSpace(req.TaxExemptReason),
		TaxExemptCertificate:   strings.TrimSpace(req.TaxExemptCertificate),
		TaxExemptApprovalToken: strings.TrimSpace(req.TaxExemptApprovalToken),
		GiftCardTokens:         req.GiftCardTokens,
		IdempotencyKey:         req.IdempotencyKey,
		Now:                    time.Now(),
	}, ctx, nil
}

func (s *DefaultService) ProcessSaleTransaction(
	ctx context.Context,
	req types.ProcessSaleRequest,
) (*types.ProcessSaleResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ProcessSaleTransaction")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "ProcessSaleTransaction")

	if len(req.Items) == 0 {
		return nil, apperr.Validation("sale must include at least one valid item")
	}
	for _, item := range req.Items {
		if item.UnitPrice.LessThan(decimal.Zero) {
			return nil, apperr.Validation("item unit_price cannot be negative")
		}
	}
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	if req.IdempotencyKey == "" {
		return nil, apperr.Validation("idempotency key is required for sale transactions")
	}

	p, ctx, err := s.parseSaleParams(ctx, req)
	if err != nil {
		return nil, err
	}
	if p.RequestHash, err = sale.RequestHash(req); err != nil {
		return nil, err
	}

	repo := s.Repo()
	var res *types.ProcessSaleResponse
	base := p
	err = s.withSaleNumberTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		p, res = base, nil
		// Every published rule the checkout evaluates from here on (pricing,
		// promotions, discount authority, checkout validation, loyalty) is
		// stored on the sale it decided.
		txCtx, decisions := logicinvoke.WithDecisions(txCtx)
		// A retry that arrives while the first attempt is still running waits
		// here, then finds the committed sale instead of ringing it up twice.
		if err := sale.LockIdempotencyKey(txCtx, p.TenantID, p.CompanyID, p.IdempotencyKey); err != nil {
			return err
		}
		existing, found, err := sale.LookupExistingSale(txCtx, repo, p)
		if err != nil {
			return err
		}
		if found {
			if existing.RequestHash != p.RequestHash {
				return apperr.Conflict("this checkout was already booked as sale " + existing.SaleNumber +
					" with different details; start a new sale")
			}
			res = sale.BuildIdempotentResponse(existing)
			res.GiftCards = s.replayedSaleGiftCards(txCtx, repo, p, existing.ID)
			res.Tickets = s.replayedSaleTickets(txCtx, p, existing.ID)
			return nil
		}
		if err := s.refuseDiscardedOfflineSale(txCtx, p.TenantID, p.CompanyID, p.IdempotencyKey); err != nil {
			return err
		}
		if err := s.markSaleBooked(txCtx, p); err != nil {
			return err
		}

		var reconcileErr error
		if p.CustomerID, reconcileErr = s.queuedSaleCustomer(txCtx, p); reconcileErr != nil {
			return reconcileErr
		}
		if p, reconcileErr = s.bindSaleSession(txCtx, p); reconcileErr != nil {
			return reconcileErr
		}
		if p.QueuedAt != nil {
			p.Objections = &[]types.RuleObjection{}
		}
		p, reconcileErr = s.reconcileSaleTotals(txCtx, repo, p)
		if reconcileErr != nil {
			return reconcileErr
		}
		if p, reconcileErr = checkSaleAge(p); reconcileErr != nil {
			return reconcileErr
		}
		if reconcileErr = s.checkSaleTip(txCtx, p); reconcileErr != nil {
			return reconcileErr
		}
		if p, reconcileErr = s.resolveSaleTendersChecked(txCtx, repo, p); reconcileErr != nil {
			return reconcileErr
		}
		if p.InvoiceNumber, reconcileErr = s.allocateSaleInvoiceNumber(txCtx, p); reconcileErr != nil {
			return reconcileErr
		}
		p.LogicApplied = decisions.List()
		preStageLogicCount := len(p.LogicApplied)
		txCtx = audit.OnlyCommitted(txCtx)
		var saleResult *types.Sale
		if err := s.runSaleStages(txCtx, repo, p, &saleResult); err != nil {
			return err
		}
		if postDecisions := decisions.List(); len(postDecisions) > preStageLogicCount {
			p.LogicApplied = postDecisions
			if saleResult != nil {
				saleResult.LogicApplied = postDecisions
			}
			if stored, err := repo.Get(txCtx, "Sale", p.SaleID); err == nil && stored != nil {
				if raw, ok := logicinvoke.PayloadWithDecisions(stored["raw_payload"], postDecisions); ok {
					if _, err := repo.Update(txCtx, "Sale", p.SaleID, map[string]any{"raw_payload": raw}); err != nil {
						return fmt.Errorf("record post-stage sale logic decisions: %w", err)
					}
				}
			}
		}
		s.auditSaleAge(txCtx, p)
		// A gift card, a ticket or a booking of the sale is a record of its
		// own, which a rule may refuse as long as the sale can be refused.
		settled := rulehooks.Settled(txCtx)
		ownCtx := txCtx
		if p.Objections != nil {
			ownCtx = settled
		}
		issuedGiftCards, err := s.issueSaleGiftCards(ownCtx, p)
		if err != nil {
			return err
		}
		issuedTickets, err := s.billSaleSources(ownCtx, p)
		if err != nil {
			return err
		}
		if err := s.finishOnlineOrder(settled, p); err != nil {
			return err
		}
		if err := s.recordSaleTip(settled, repo, p); err != nil {
			return err
		}
		if err := s.persistSaleTaxEntries(settled, p.SaleID, p.Items); err != nil {
			return err
		}
		if err := s.postSaleJournal(settled, repo, p); err != nil {
			return err
		}
		// A cashier-entered discount (beyond promotions and coupons) is its
		// own trigger: workflows watch discounts and over-limit approvals.
		if p.ManualDiscount > 0 {
			if err := s.PublishEventTx(txCtx, events.SaleDiscountApplied, p.TenantID, p.CompanyID, p.SaleID, saleDiscountPayload(p)); err != nil {
				return fmt.Errorf("publish sale discount event: %w", err)
			}
		}
		if err := s.claimSaleInvoiceNumber(txCtx, p); err != nil {
			return err
		}
		res = &types.ProcessSaleResponse{
			Success:       true,
			SaleID:        p.SaleID,
			InvoiceNumber: p.InvoiceNumber,
			Total:         p.Total,
			Sale:          saleResult,
			GiftCards:     issuedGiftCards,
			Tickets:       issuedTickets,
		}
		return nil
	})
	if err != nil {
		st := apperr.HTTPStatus(err)
		if st >= 400 && st < 500 {
			_ = logging.LogDomainErrorAndReturn(ctx, "sales.transaction.rejected", "sales.service", "process_sale", err)
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"sales.transaction.failed",
			"sales.service",
			"process_sale",
			err,
		)
	}

	if res.WasIdempotent {
		logging.InfraEvent(ctx, slog.LevelInfo, "sales.transaction.idempotent_hit", slog.String("sale_id", res.SaleID))
		return res, nil
	}
	logging.DomainEvent(
		ctx, "sales.transaction.completed",
		slog.String("sale_id", p.SaleID),
		slog.String("invoice_number", p.InvoiceNumber),
		slog.Float64("Total", p.Total.InexactFloat64()),
	)
	return res, nil
}

// resolveSaleTendersChecked resolves the sale's tenders server-side, checks
// redeemed loyalty points against the company's redemption rule and, when
// that changes the on-account amount the credit check saw (e.g. a tip or gift
// card applied to an account_credit sale), re-runs the credit check.
func (s *DefaultService) resolveSaleTendersChecked(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) (saleParams, error) {
	checked := accountCreditChargeAmount(p)
	rate, err := saleLoyaltyRedemptionRate(ctx, repo, p)
	if err != nil {
		return p, err
	}
	resolved, err := resolveSaleTenders(p, rate)
	if err != nil {
		return p, err
	}
	if err := s.checkAcceptedTenders(ctx, resolved); err != nil {
		return p, err
	}
	if err := checkTenderReferences(resolved); err != nil {
		return p, err
	}
	if err := validateLoyaltyRedemption(ctx, repo, resolved, rate); err != nil {
		return p, err
	}
	if resolved.AmountToAcct.IsPositive() && saleMinor(resolved, resolved.AmountToAcct.InexactFloat64()) != saleMinor(resolved, checked) {
		if resolved, err = s.validateSaleAccountCredit(ctx, resolved); err != nil {
			return p, err
		}
	}
	return resolved, nil
}

// saleDiscountPayload is what sale.discount.applied carries: the manual
// discount, its share of the subtotal, and who approved it over the limit
// (empty when it was within the cashier's own limit).
func saleDiscountPayload(p saleParams) map[string]any {
	pct := 0.0
	if p.Subtotal.IsPositive() {
		pct = math.Round(p.ManualDiscount/p.Subtotal.InexactFloat64()*10000) / 100
	}
	return map[string]any{
		"discount":       p.ManualDiscount,
		"discount_pct":   pct,
		"subtotal":       p.Subtotal.InexactFloat64(),
		"total":          p.Total.InexactFloat64(),
		"over_limit":     p.DiscountApprovedBy != "",
		"approved_by":    p.DiscountApprovedBy,
		"employee_id":    p.CashierID,
		"register_id":    p.RegisterID,
		"session_id":     p.SessionID,
		"invoice_number": p.InvoiceNumber,
		"currency":       p.Currency,
	}
}

// saleCreatedPayload is the SaleCreated contract read by loyalty (customer_id,
// net_amount, channel) and commissions (sales_rep_id, else employee_id, net_amount). net_amount is
// pre-tax, post-discount so rewards are not earned on tax collected. It holds
// the columns of the sale too, for the rules and workflows of the company.
func saleCreatedPayload(p saleParams) map[string]any {
	net := p.Total.Sub(p.Tax)
	if net.IsNegative() {
		net = decimal.Zero
	}
	payload := map[string]any{
		"id":             p.SaleID,
		"status":         saleStatusCompleted,
		"sale_date":      p.Now,
		"total":          p.Total.InexactFloat64(),
		"subtotal":       p.Subtotal.InexactFloat64(),
		"tax":            p.Tax.InexactFloat64(),
		"discount":       p.Discount.InexactFloat64(),
		"net_amount":     net.InexactFloat64(),
		"payment_method": p.PaymentMethod,
		"channel":        saleChannel(p),
		"tip_amount":     p.TipAmount.InexactFloat64(),
		"currency":       p.Currency,
		"customer_id":    p.CustomerID,
		"employee_id":    p.CashierID,
		"cashier_id":     p.CashierID,
		"sales_rep_id":   p.SalesRepID,
		"register_id":    p.RegisterID,
		"session_id":     p.SessionID,
		"invoice_number": p.InvoiceNumber,
		// Workflows name the sale in messages ({{entity.sale_number}} …).
		"sale_number":             p.InvoiceNumber,
		"customer_name":           p.CustomerName,
		"cashier_name":            p.CashierName,
		"company_id":              p.CompanyID,
		"amount_received":         p.AmountReceived.InexactFloat64(),
		"change_given":            p.ChangeGiven.InexactFloat64(),
		events.CheckoutPayloadKey: true,
	}
	for column, text := range map[string]string{"order_type": p.OrderType, "notes": p.Notes} {
		if text != "" {
			payload[column] = text
		}
	}
	return payload
}
