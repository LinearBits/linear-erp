package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) refreshCustomerBalance(ctx context.Context, tenantID, companyID, customerID string, enforceCreditLimit bool) (float64, error) {
	rows, _, err := s.Repo().ListForUpdate(ctx, "Customer", map[string]any{
		"id": customerID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return 0, fmt.Errorf("lock customer: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	balance, err := s.financeRepo.ReceivableBalance(ctx, tenantID, companyID, customerID)
	if err != nil {
		return 0, fmt.Errorf("customer balance: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	balance = money.Round(balance, decimals)
	// The credit limit check every receivable increase goes through (a sale
	// on account, an issued sales invoice): what the customer owes may rise
	// up to their limit, never past it. A change that lowers it always lands.
	limit := conv.ToFloat64(rows[0]["credit_limit"])
	previous := conv.ToFloat64(rows[0]["account_balance"])
	overLimit := limit > 0 && money.ToMinor(balance, decimals) > money.ToMinor(limit, decimals)
	rises := money.ToMinor(balance, decimals) > money.ToMinor(previous, decimals)
	if enforceCreditLimit && overLimit && rises {
		return 0, apperr.Validation(fmt.Sprintf("The customer's balance would be %.*f, over their credit limit of %.*f. Take a payment first or raise the limit.", decimals, balance, decimals, limit))
	}
	updated := map[string]any{"account_balance": balance, "updated_at": time.Now()}
	if _, err := s.Repo().Update(ctx, "Customer", customerID, updated); err != nil {
		return 0, fmt.Errorf("update customer balance: %w", err)
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "Customer", customerID, rows[0], updated); err != nil {
		return 0, fmt.Errorf("announce customer balance update: %w", err)
	}
	if overLimit && money.ToMinor(previous, decimals) <= money.ToMinor(limit, decimals) {
		if err := events.PublishDomainEvent(ctx, s.deps.EventBus, s.deps.Outbox, events.CustomerCreditLimitExceeded, tenantID, companyID, customerID, "Customer", map[string]any{
			"entity_name":     "Customer",
			"customer_id":     customerID,
			"full_name":       rows[0]["full_name"],
			"credit_limit":    limit,
			"allow_credit":    conv.ToBool(rows[0]["allow_credit"]),
			"account_balance": balance,
		}); err != nil {
			return 0, err
		}
	}
	s.invalidatePartyCache(ctx, "Customer", tenantID, companyID, customerID)
	return balance, nil
}

// RefreshCustomerBalance recomputes a customer's receivable (see
// refreshPartyBalances). It runs in the caller's transaction.
func (s *DefaultService) RefreshCustomerBalance(ctx context.Context, customerID string, enforceCreditLimit bool) (float64, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, err
	}
	return s.refreshCustomerBalance(ctx, resolved.TenantID, resolved.CompanyID, customerID, enforceCreditLimit)
}

// AllocatePayment applies the unapplied part of a posted receipt (or
// customer settlement) to an open invoice of the same customer, or of a
// disbursement to a bill of the same supplier.
func (s *DefaultService) AllocatePayment(ctx context.Context, req types.AllocatePaymentRequest) (*types.AllocationResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.PaymentID) == "" || strings.TrimSpace(req.InvoiceID) == "" {
		return nil, apperr.Validation("payment_id and invoice_id are required")
	}
	if err := validateAllocationAmount(req.Amount); err != nil {
		return nil, err
	}
	on, err := allocationDate(req.Date)
	if err != nil {
		return nil, err
	}
	var out *types.AllocationResponse
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		payment, err := s.lockPaymentRow(txCtx, resolved.TenantID, resolved.CompanyID, req.PaymentID)
		if err != nil {
			return err
		}
		if payment == nil {
			return apperr.NotFound("Payment", req.PaymentID)
		}
		inv, err := s.lockInvoiceRow(txCtx, resolved.TenantID, resolved.CompanyID, req.InvoiceID)
		if err != nil {
			return err
		}
		if inv == nil {
			return apperr.NotFound("Invoice", req.InvoiceID)
		}
		if err := requirePostablePaymentRow(payment); err != nil {
			return err
		}
		if err := s.checkAllocationDay(txCtx, resolved.CompanyID, req.Date, on, map[string]map[string]any{"invoice_date": inv, "paid_at": payment}); err != nil {
			return err
		}
		invKind := invoicekind.Classify(crud.Stringify(inv["invoice_type"]))
		switch paymentType := crud.Stringify(payment["payment_type"]); {
		case containsString(types.ReceivablePaymentTypes, paymentType) && invKind == invoicekind.Sales,
			containsString(types.PayablePaymentTypes, paymentType) && invKind == invoicekind.Purchase:
		default:
			return apperr.Validation("a customer payment applies to a customer invoice, a supplier payment to a bill")
		}
		customer, supplier := sameParty(payment, inv)
		if customer == "" && supplier == "" {
			return apperr.Validation("the payment and the invoice belong to different parties")
		}
		journal, err := s.financeRepo.GetJournalByDedupeKey(txCtx, resolved.TenantID, resolved.CompanyID, documentJournalKey("payment", req.PaymentID))
		if err != nil {
			return err
		}
		if journal == nil && crud.Stringify(payment["payment_type"]) != "customer_settlement" {
			return apperr.Validation("the payment is not posted")
		}
		allocs, err := s.financeRepo.InvoiceAllocationsFrom(txCtx, resolved.TenantID, resolved.CompanyID, types.AllocationPayment, req.PaymentID)
		if err != nil {
			return err
		}
		replay, err := replayedAllocation(allocs, inv, types.AllocationPayment, req.PaymentID, req.IdempotencyKey, req.Amount, req.Date)
		if err != nil {
			return err
		}
		if replay != nil {
			out = replay
			return nil
		}
		applied := allocatedTotal(allocs)
		if len(allocs) > 0 {
			base, err := s.companyBaseCurrency(txCtx, resolved.TenantID, resolved.CompanyID)
			if err != nil {
				return err
			}
			if documentCurrency(payment, base) == base {
				applied, err = s.allocatedBaseForAllocations(txCtx, resolved.TenantID, resolved.CompanyID, allocs, base)
				if err != nil {
					return err
				}
			}
		}
		refunded, err := s.refundedFrom(txCtx, resolved.TenantID, resolved.CompanyID, types.AllocationPayment, req.PaymentID)
		if err != nil {
			return err
		}
		if containsString(types.ReceivablePaymentTypes, crud.Stringify(payment["payment_type"])) && customer != "" {
			reserved, _, err := s.reservedCreditAmount(txCtx, resolved.TenantID, resolved.CompanyID, customer, types.AllocationPayment, req.PaymentID)
			if err != nil {
				return err
			}
			refunded += reserved
		}
		open, err := unappliedPaymentAmount(payment, applied+refunded)
		if err != nil {
			return err
		}
		amount := req.Amount
		if amount == 0 {
			due, err := invoiceSettlementAmount(inv, "balance_due")
			if err != nil {
				return err
			}
			amount = math.Min(open, due)
		}
		if exceedsAlloc(amount, open, payment) {
			return apperr.Validation(fmt.Sprintf("the amount %.*f exceeds the payment's unapplied %.*f", allocDecimals(payment), amount, allocDecimals(payment), open))
		}
		a, err := s.allocate(txCtx, resolved.TenantID, resolved.CompanyID, inv, types.AllocationPayment, req.PaymentID, amount, on, req.IdempotencyKey)
		if err != nil {
			return err
		}
		if err := s.postAllocationFX(txCtx, resolved.TenantID, resolved.CompanyID, a, inv, payment, customer, supplier); err != nil {
			return err
		}
		out = &types.AllocationResponse{Success: true, AllocationID: a.ID, InvoiceID: a.InvoiceID, Amount: a.Amount,
			InvoiceBalanceDue: conv.ToFloat64(inv["balance_due"])}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreditReturnToAccount takes a return refunded to the customer's account off
// what the customer owes: first the sale's invoice (invoiceID), then the
// customer's other open invoices in the return's currency, in the order the
// company's finance.payment_allocation rule names, oldest due first without
// one. It cannot credit more than is owed in that currency. It returns the
// customer's balance after, and runs in the caller's transaction.
func (s *DefaultService) CreditReturnToAccount(ctx context.Context, customerID, invoiceID, returnID, currency string, amount float64) (float64, error) {
	if amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) || money.Round(amount, money.MaxDecimals) <= 0 {
		return 0, apperr.Validation("return credit amount must be positive at supported precision")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, err
	}
	customers, _, err := s.Repo().ListForUpdate(ctx, "Customer", map[string]any{
		"id": customerID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return 0, fmt.Errorf("lock customer: %w", err)
	}
	if len(customers) == 0 {
		return 0, apperr.NotFound("Customer", customerID)
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return 0, err
	}
	creditCurrency := normalizeCurrencyCode(currency)
	if invoiceID != "" {
		original, err := s.lockInvoiceRow(ctx, resolved.TenantID, resolved.CompanyID, invoiceID)
		if err != nil {
			return 0, err
		}
		if original == nil {
			return 0, apperr.NotFound("Invoice", invoiceID)
		}
		if crud.Stringify(original["customer_id"]) != customerID || invoicekind.Classify(crud.Stringify(original["invoice_type"])) != invoicekind.Sales {
			return 0, apperr.Validation("the return invoice must be a sales invoice of this customer")
		}
		originalCurrency := documentCurrency(original, base)
		if creditCurrency != "" && creditCurrency != originalCurrency {
			return 0, apperr.Validation("the return and its sale invoice must be in the same currency")
		}
		creditCurrency = originalCurrency
	}
	if creditCurrency == "" {
		creditCurrency = base
	}
	if err := validateAllocationPrecision(amount, money.Decimals(creditCurrency)); err != nil {
		return 0, err
	}
	prior, err := s.financeRepo.InvoiceAllocationsFrom(ctx, resolved.TenantID, resolved.CompanyID, types.AllocationReturn, returnID)
	if err != nil {
		return 0, fmt.Errorf("lookup return allocations: %w", err)
	}
	if len(prior) > 0 {
		for _, a := range prior {
			inv, err := s.Repo().Get(ctx, "Invoice", a.InvoiceID)
			if err != nil {
				return 0, fmt.Errorf("load return allocation invoice: %w", err)
			}
			if inv == nil || crud.Stringify(inv["tenant_id"]) != resolved.TenantID || crud.Stringify(inv["company_id"]) != resolved.CompanyID || crud.Stringify(inv["customer_id"]) != customerID || documentCurrency(inv, base) != creditCurrency {
				return 0, apperr.Conflict("this return was already credited to a different account or currency")
			}
		}
		if allocatedTotal(prior) != money.Round(amount, money.MaxDecimals) {
			return 0, apperr.Conflict("this return was already credited for a different amount")
		}
		return s.refreshCustomerBalance(ctx, resolved.TenantID, resolved.CompanyID, customerID, false)
	}
	rows, err := s.listOpenInvoicesForUpdate(ctx, resolved.TenantID, resolved.CompanyID, "customer_id", customerID, invoicekind.TypeSales)
	if err != nil {
		return 0, err
	}
	open := make([]map[string]any, 0, len(rows))
	for _, inv := range rows {
		if invoiceStatusAcceptsPayment(crud.Stringify(inv["status"])) && documentCurrency(inv, base) == creditCurrency {
			open = append(open, inv)
		}
	}
	decimals := money.Decimals(creditCurrency)
	left := money.Round(amount, decimals)
	credit := func(inv map[string]any, plan allocationPlan) error {
		due, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil || due <= 0 || plan.skips(due, left) {
			return err
		}
		a, err := s.allocate(ctx, resolved.TenantID, resolved.CompanyID, inv, types.AllocationReturn, returnID,
			math.Min(left, due), time.Now(), "")
		if err != nil {
			return err
		}
		left = money.Round(left-a.Amount, decimals)
		return nil
	}
	if i := slices.IndexFunc(open, func(inv map[string]any) bool { return crud.Stringify(inv["id"]) == invoiceID }); i >= 0 {
		if err := credit(open[i], defaultAllocationPlan); err != nil {
			return 0, err
		}
		open = slices.Delete(open, i, i+1)
	}
	if left > 0 {
		plan := creditAllocationPlan(ctx, allocationSource{kind: allocSourceReturn, partyType: "customer", amount: left, currency: creditCurrency}, open)
		sortOpenItems(open, plan.strategy)
		// A return leaves no credit on the account: what settles no other
		// invoice in full part-pays them, in the same order.
		for _, pass := range []allocationPlan{plan, defaultAllocationPlan} {
			for _, inv := range open {
				if left <= 0 {
					break
				}
				if err := credit(inv, pass); err != nil {
					return 0, err
				}
			}
		}
	}
	if money.ToMinor(left, decimals) > 0 {
		return 0, apperr.Validation(fmt.Sprintf("the customer owes less than the %.*f to credit to their account; refund the rest another way", decimals, amount))
	}
	return s.refreshCustomerBalance(ctx, resolved.TenantID, resolved.CompanyID, customerID, false)
}

// GetOpenItems lists a subledger's open items as of a date, with each party's
// name, oldest due first.
func (s *DefaultService) GetOpenItems(ctx context.Context, req types.GetOpenItemsRequest) (*types.GetOpenItemsResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	side := strings.TrimSpace(req.Side)
	partyEntity, nameField := "Customer", "full_name"
	switch side {
	case types.SideReceivable:
	case types.SidePayable:
		partyEntity, nameField = "vendor", "name"
	default:
		return nil, apperr.Validation(`side must be "receivable" or "payable"`)
	}
	asOf, err := s.asOfEndOfDay(ctx, resolved.CompanyID, req.AsOf)
	if err != nil {
		return nil, err
	}
	partyID := strings.TrimSpace(req.PartyID)
	var items []types.OpenItemRow
	if partyID != "" {
		items, err = s.financeRepo.PartyOpenItems(ctx, resolved.TenantID, resolved.CompanyID, side, partyID, asOf)
	} else {
		items, err = s.financeRepo.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, side, asOf)
	}
	if err != nil {
		return nil, err
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(base)
	out := &types.GetOpenItemsResponse{AsOf: asOf.Format("2006-01-02"), Items: []types.OpenItem{}}
	names := s.batchLookupPartyNames(ctx, resolved, partyEntity, nameField, items, partyID)
	// A picked calendar day is kept as that day; an instant (a created_at
	// fallback) is dated by the company's calendar.
	loc := s.companyLocation(ctx, resolved.CompanyID)
	docDay := func(t time.Time) string {
		if u := t.UTC(); u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 && u.Nanosecond() == 0 {
			return u.Format(time.DateOnly)
		}
		return localAccountingDay(t, loc).Format(time.DateOnly)
	}
	for _, it := range items {
		if partyID != "" && it.PartyID != partyID {
			continue
		}
		name := names[it.PartyID]
		// A document without a currency of its own is in the base currency.
		currency := normalizeCurrencyCode(it.Currency)
		if currency == "" {
			currency = base
		}
		out.Items = append(out.Items, types.OpenItem{
			Kind: it.Kind, ID: it.ID, Type: it.Type, Number: it.Number, PartyID: it.PartyID, PartyName: name,
			Date: docDay(it.Date), DueDate: docDay(it.DueDate), Amount: money.Round(it.Amount, decimals),
			Currency: currency, ForeignAmount: money.Round(it.ForeignAmount, money.Decimals(currency)),
		})
		out.Total += it.Amount
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].DueDate < out.Items[j].DueDate })
	out.Total = money.Round(out.Total, decimals)
	return out, nil
}

const openItemsPartyLookupChunk = 500

func (s *DefaultService) batchLookupPartyNames(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	partyEntity, nameField string,
	items []types.OpenItemRow,
	filterPartyID string,
) map[string]string {
	names := make(map[string]string)
	seen := make(map[string]struct{})
	uniqueIDs := make([]any, 0)
	for _, it := range items {
		if filterPartyID != "" && it.PartyID != filterPartyID {
			continue
		}
		if it.PartyID == "" {
			continue
		}
		if _, dup := seen[it.PartyID]; dup {
			continue
		}
		seen[it.PartyID] = struct{}{}
		uniqueIDs = append(uniqueIDs, it.PartyID)
	}
	if len(uniqueIDs) == 0 {
		return names
	}
	for start := 0; start < len(uniqueIDs); start += openItemsPartyLookupChunk {
		end := min(start+openItemsPartyLookupChunk, len(uniqueIDs))
		chunk := uniqueIDs[start:end]
		rows, _, lookupErr := s.Repo().List(ctx, partyEntity, map[string]any{
			"id":               map[string]any{"$in": chunk},
			"tenant_id":        resolved.TenantID,
			"company_id":       resolved.CompanyID,
			"include_archived": true,
			"__fields":         []string{"id", nameField},
			"__skip_total":     true,
		}, int32(len(chunk)), 0)
		if lookupErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "finance.open_items.lookup_party_failed",
				logging.ErrorAttr(lookupErr),
				slog.String("entity", partyEntity),
				slog.Int("chunk_size", len(chunk)),
			)
			continue
		}
		for _, row := range rows {
			id := crud.Stringify(row["id"])
			if id != "" {
				names[id] = crud.Stringify(row[nameField])
			}
		}
	}
	return names
}
