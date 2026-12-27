package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CollectLayaway hands over goods that are paid in full: it makes and issues the
// order's invoice, which the money held settles, and the goods leave stock.
// Asked again, it names the invoice they left with.
func (s *DefaultService) CollectLayaway(ctx context.Context, req types.CollectLayawayRequest) (*types.CollectLayawayResponse, error) {
	port, err := s.tillOrdersPort(ctx)
	if err != nil {
		return nil, err
	}
	var out *types.CollectLayawayResponse
	var owing error
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out, owing = nil, nil
		if _, _, err := s.tillOf(txCtx, req.RegisterID, req.SessionID); err != nil {
			return err
		}
		opened, layaway, err := s.lockLayaway(txCtx, req.SalesOrderID)
		if err != nil {
			return err
		}
		if layaway.State == types.LayawayCancelled {
			return apperr.Conflict("This was cancelled: its goods went back on sale.")
		}
		var lines []InvoiceSalesOrderLine
		if layaway.State == types.LayawayOpen {
			if lines, err = s.collectedLines(txCtx, opened, req); err != nil {
				return err
			}
			// The new total stays on the order, so the till can take the rest.
			if owing, err = s.retaxLayaway(txCtx, opened); err != nil || owing != nil {
				return err
			}
		}
		invoice, err := s.invoiceOrder(txCtx, InvoiceSalesOrderRequest{
			SalesOrderID: opened.owner.ID, WarehouseID: conv.AsString(opened.row["warehouse_id"]), Lines: lines,
		}, true)
		if err != nil {
			return err
		}
		if layaway.State == types.LayawayOpen {
			s.WriteAudit(txCtx, "layaway_collected", opened.owner.ID, map[string]any{
				"order_number": opened.owner.Number, "invoice_id": invoice.InvoiceID, "register_id": req.RegisterID, "verified_age": req.VerifiedAge,
			})
			if opened, err = s.openDepositDocument(txCtx, opened.owner.ID, "", false); err != nil {
				return err
			}
			collected := *layaway
			collected.State = types.LayawayCollected
			if err := announceLayaway(txCtx, opened.row, layaway, &collected); err != nil {
				return err
			}
		}
		view, err := s.tillOrder(txCtx, port, opened)
		if err != nil {
			return err
		}
		out = &types.CollectLayawayResponse{TillOrder: *view, InvoiceID: invoice.InvoiceID, InvoiceNumber: invoice.InvoiceNumber}
		return nil
	})
	if err == nil {
		err = owing
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// retaxLayaway brings the order's tax up to date. The invoice is taxed on the
// day the goods are handed over, so a rate that changed while they were set
// aside would send them out with part of the invoice unpaid. owing says what is
// left to pay for that reason.
func (s *DefaultService) retaxLayaway(ctx context.Context, d *depositDocument) (owing, err error) {
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), conv.AsString(d.row["company_id"]), d.currency)
	if err != nil {
		return nil, err
	}
	if pricing.TaxExempt, err = docpricing.CustomerTaxExempt(ctx, s.Repo(), conv.AsString(d.row["customer_id"])); err != nil {
		return nil, err
	}
	fresh := maps.Clone(d.row)
	if err := priceSalesDocument(ctx, fresh, pricing, docpricing.CatalogTaxerWithArchived(s.catalogLookup, s.taxCalc)); err != nil {
		return nil, err
	}
	before, total := d.money("total"), money.Round(conv.ToFloat64(fresh["total"]), d.decimals)
	if money.ToMinor(total, d.decimals) == money.ToMinor(before, d.decimals) {
		return nil, nil
	}
	if d.row, err = updateRecord(ctx, s.Repo(), entitySalesOrder, d.row, map[string]any{
		"items": fresh["items"], "subtotal": fresh["subtotal"], "tax_amount": fresh["tax_amount"], "total": fresh["total"],
	}); err != nil {
		return nil, err
	}
	s.WriteAudit(ctx, "layaway_retaxed", d.owner.ID, map[string]any{"order_number": d.owner.Number, "from": before, "to": total})
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return nil, err
	}
	at, err := s.orderDeposits(ctx, port, d)
	if err != nil || at.LeftToPay <= 0 {
		return nil, err
	}
	if err := port.ApplyToOpenInvoices(ctx, d.owner.ID); err != nil {
		return nil, err
	}
	return apperr.Conflict(fmt.Sprintf("The tax changed while these goods were set aside: they now come to %s %.*f. %s %.*f is left to pay.",
		at.Currency, d.decimals, total, at.Currency, d.decimals, at.LeftToPay)).
		WithDetails(map[string]any{"reason": "layaway_unpaid", "left_to_pay": at.LeftToPay}), nil
}

// collectedLines are everything the order has left to bill, with the units
// named for its tracked goods. The buyer's age is checked now, when they take
// the goods.
func (s *DefaultService) collectedLines(ctx context.Context, opened *depositDocument, req types.CollectLayawayRequest) ([]InvoiceSalesOrderLine, error) {
	shown, err := s.tillOrderLines(ctx, opened.row, opened.decimals)
	if err != nil {
		return nil, err
	}
	minAge := 0
	var names, productIDs []string
	for _, line := range shown {
		if line.MinAge > 0 && line.ToCollect > 0 {
			minAge = max(minAge, line.MinAge)
			names, productIDs = append(names, line.Name), append(productIDs, line.ProductID)
		}
	}
	if req.VerifiedAge < minAge {
		return nil, apperr.Validation(fmt.Sprintf("%s may only be sold to buyers of %d or older: check the buyer's ID", strings.Join(names, ", "), minAge)).
			WithDetails(map[string]any{"reason": "age_verification_required", "min_age": minAge, "product_ids": productIDs})
	}
	billing, err := s.salesOrderBilling(ctx, opened.row)
	if err != nil {
		return nil, err
	}
	lines := make([]InvoiceSalesOrderLine, 0, len(billing.open))
	for i, open := range billing.open {
		if open > deliveryQuantityEpsilon {
			line := InvoiceSalesOrderLine{Line: i, Quantity: open}
			for _, units := range req.Units {
				if units.Line == i {
					line.SerialNumbers, line.Batches = units.SerialNumbers, units.Batches
				}
			}
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// tillOf is the till a layaway step is made at: one the caller may use.
func (s *DefaultService) tillOf(ctx context.Context, registerID, sessionID string) (string, string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", "", apperr.Validation("open a till session first").WithDetails(map[string]any{"reason": "session_not_open"})
	}
	return s.tillSession(ctx, registerID, sessionID)
}

// CancelLayaway puts the goods back on sale and settles what was paid: the
// share agreed on when they were set aside stays with the company, the rest is
// paid back at the till by whoever may refund that much.
func (s *DefaultService) CancelLayaway(ctx context.Context, req types.CancelLayawayRequest) (*types.CancelLayawayResponse, error) {
	reason := strings.TrimSpace(req.Reason)
	key := strings.TrimSpace(req.IdempotencyKey)
	switch {
	case key == "":
		return nil, apperr.Validation("idempotency_key is required")
	case reason == "":
		return nil, apperr.Validation("Say why it is cancelled.")
	case len([]rune(reason)) > 500:
		return nil, apperr.Validation("The reason is at most 500 characters.")
	}
	port, err := s.tillOrdersPort(ctx)
	if err != nil {
		return nil, err
	}
	var out types.CancelLayawayResponse
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out = types.CancelLayawayResponse{}
		registerID, sessionID, err := s.tillOf(txCtx, req.RegisterID, req.SessionID)
		if err != nil {
			return err
		}
		opened, layaway, err := s.lockLayaway(txCtx, req.SalesOrderID)
		if err != nil {
			return err
		}
		switch layaway.State {
		case types.LayawayCollected:
			return apperr.Conflict("These goods were collected. Take them back as a return.")
		case types.LayawayOpen:
			req.RegisterID, req.SessionID, req.Reason = registerID, sessionID, reason
			if err := s.endLayaway(txCtx, port, opened, layaway, req, key); err != nil {
				return err
			}
			if opened, err = s.openDepositDocument(txCtx, opened.owner.ID, "", false); err != nil {
				return err
			}
		}
		view, err := s.tillOrder(txCtx, port, opened)
		if err != nil {
			return err
		}
		out.TillOrder = *view
		for _, deposit := range view.Order.Deposits {
			for _, use := range deposit.Uses {
				switch use.RequestKey {
				case key + ":refund":
					out.Refunded += use.Amount
				case key + ":keep":
					out.Kept += use.Amount
				}
			}
		}
		out.Refunded, out.Kept = money.Round(out.Refunded, opened.decimals), money.Round(out.Kept, opened.decimals)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *DefaultService) endLayaway(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument, layaway *types.Layaway, req types.CancelLayawayRequest, key string) error {
	held, err := port.DocumentDeposits(ctx, d.owner)
	if err != nil {
		return err
	}
	if held.AwaitingRefund > 0 {
		return apperr.Conflict("A refund of what was paid is waiting for approval. Settle it first.")
	}
	// The goods go back on sale after the money: they are locked before it, as a
	// sale locks its goods before it books anything.
	if stock, err := s.salesOrderStock(ctx); err == nil {
		if err := stock.LockSalesOrderStock(ctx, d.row, conv.AsString(d.row["warehouse_id"]), ""); err != nil {
			return err
		}
	} else if !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return err
	}
	keep := money.Round(held.Held*layaway.KeepPercent/100, d.decimals)
	if keep > 0 {
		account, err := s.layawayKeepAccount(ctx, layaway.KeepAccountID)
		if err != nil {
			return err
		}
		if _, err := port.ReleaseDeposit(ctx, plugincaps.ReleaseDepositRequest{
			For: d.owner, Outcome: plugincaps.DepositKept, Amount: keep, AccountID: account,
			Reason: req.Reason, IdempotencyKey: key + ":keep",
		}); err != nil {
			return err
		}
	}
	if back := money.Round(held.Held-keep, d.decimals); back > 0 {
		method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
		if method == "" {
			method = "cash"
		}
		if _, err := s.refundDeposit(ctx, port, d, types.RefundOrderDepositRequest{
			SalesOrderID: d.owner.ID, Amount: back, PaymentMethod: method, RegisterID: req.RegisterID, SessionID: req.SessionID,
			Reference: req.Reference, Reason: req.Reason, ApprovalToken: req.ApprovalToken, IdempotencyKey: key + ":refund",
		}); err != nil {
			return err
		}
	}
	if _, err := s.salesOrders.Update(ctx, d.owner.ID, map[string]any{"status": salesOrderCancelled}); err != nil {
		return err
	}
	if err := s.layaways.SetCancelReason(ctx, layaway.ID, req.Reason); err != nil {
		return err
	}
	cancelled := *layaway
	cancelled.State, cancelled.CancelReason = types.LayawayCancelled, req.Reason
	if err := announceLayaway(ctx, d.row, layaway, &cancelled); err != nil {
		return err
	}
	s.WriteAudit(ctx, "layaway_cancelled", d.owner.ID, map[string]any{
		"order_number": d.owner.Number, "register_id": req.RegisterID, "reason": req.Reason, "held": held.Held, "kept": keep,
	})
	return nil
}

// layawayKeepAccount is the income account for the part the shop keeps: the one
// agreed on, or the one in the settings now when that can no longer be used.
func (s *DefaultService) layawayKeepAccount(ctx context.Context, agreed string) (string, error) {
	settings, err := salessettings.Load(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", err
	}
	for _, id := range []string{agreed, settings.LayawayKeepAccountID} {
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		account, err := s.Repo().Get(ctx, "Account", id)
		if err != nil && !apperr.IsNotFound(err) {
			return "", err
		}
		if account == nil || conv.AsString(account["company_id"]) != tenant.FromContext(ctx).CompanyID || !conv.ToBool(account["is_active"]) {
			continue
		}
		switch strings.ToLower(conv.AsString(account["account_type"])) {
		case "revenue", "income", "other_income":
			return id, nil
		}
	}
	return "", apperr.Conflict("Choose the income account for the part of a cancelled layaway the shop keeps, in Settings, Sales.")
}

// ChangeLayawayDate gives the customer until another day.
func (s *DefaultService) ChangeLayawayDate(ctx context.Context, req types.ChangeLayawayDateRequest) (*types.TillOrder, error) {
	port, err := s.tillOrdersPort(ctx)
	if err != nil {
		return nil, err
	}
	var out *types.TillOrder
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		opened, layaway, err := s.lockLayaway(txCtx, req.SalesOrderID)
		if err != nil {
			return err
		}
		if layaway.State != types.LayawayOpen {
			return apperr.Conflict("These goods are no longer set aside.")
		}
		day, err := layawayDay(req.CollectBy, s.companyToday(txCtx))
		if err != nil {
			return err
		}
		if day == "" {
			return apperr.Validation("collect_by is required")
		}
		if err := s.layaways.SetCollectBy(txCtx, layaway.ID, day); err != nil {
			return err
		}
		moved := *layaway
		moved.CollectBy = day
		if err := announceLayaway(txCtx, opened.row, layaway, &moved); err != nil {
			return err
		}
		s.WriteAudit(txCtx, "layaway_date_changed", opened.owner.ID, map[string]any{
			"order_number": opened.owner.Number, "from": layaway.CollectBy, "to": day,
		})
		out, err = s.tillOrder(txCtx, port, opened)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
