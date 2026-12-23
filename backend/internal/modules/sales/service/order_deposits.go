package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Deposits of quotations and sales orders. Finance holds the money, keeps its
// ledger and settles the order's invoices with it as they are issued
// (plugincaps.OrderDepositsPort); sales decides when it may be taken, how much,
// and what cannot happen to a document while it holds any.

const (
	fieldDepositPercent = "deposit_percent"
	fieldDepositAmount  = "deposit_amount"
	fieldPaymentStatus  = "payment_status"
)

var depositAskFields = []string{fieldDepositPercent, fieldDepositAmount}

func orderDepositsPort(ctx context.Context, registry pluginkit.ServiceRegistry) (plugincaps.OrderDepositsPort, error) {
	if registry == nil {
		return nil, fmt.Errorf("no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.Resolve[plugincaps.OrderDepositsPort](ctx, registry, plugincaps.CapOrderDeposits)
}

// heldDepositsPort is orderDepositsPort for money a document holds already: it
// stays the customer's also while Finance is off.
func heldDepositsPort(ctx context.Context, registry pluginkit.ServiceRegistry) (plugincaps.OrderDepositsPort, error) {
	if registry == nil {
		return nil, fmt.Errorf("no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.ResolveToUndo[plugincaps.OrderDepositsPort](ctx, registry, plugincaps.CapOrderDeposits)
}

// depositsNeedFinance is the port for a function that takes or moves money.
func (s *DefaultService) depositsNeedFinance(ctx context.Context) (plugincaps.OrderDepositsPort, error) {
	port, err := orderDepositsPort(ctx, s.deps.Registry)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, apperr.Conflict("Turn on Finance to take deposits: it keeps the money and its books.").
			WithDetails(map[string]any{"reason": "finance_off"})
	}
	return port, err
}

func (d salesDocument) depositOwner(row map[string]any) plugincaps.DepositOwner {
	kind := plugincaps.DepositForSalesOrder
	if d.entity == entityQuotation {
		kind = plugincaps.DepositForQuotation
	}
	return plugincaps.DepositOwner{Type: kind, ID: conv.AsString(row["id"]), Number: conv.AsString(row[d.numberField])}
}

// depositDocument is the quotation or sales order a deposit call names.
type depositDocument struct {
	doc      salesDocument
	row      map[string]any
	owner    plugincaps.DepositOwner
	status   string
	currency string
	base     string
	decimals int
}

func (d *depositDocument) money(field string) float64 {
	return money.Round(conv.ToFloat64(d.row[field]), d.decimals)
}

// askedDeposit is the deposit a quotation or a sales order asks for, never more
// than its total, and the share of it it was asked as.
func askedDeposit(row map[string]any, decimals int) (amount, percent float64) {
	total := money.Round(conv.ToFloat64(row["total"]), decimals)
	percent = conv.ToFloat64(row[fieldDepositPercent])
	amount = money.Round(conv.ToFloat64(row[fieldDepositAmount]), decimals)
	if percent > 0 {
		amount = money.Round(total*percent/100, decimals)
	}
	return math.Min(amount, total), percent
}

// openDepositDocument reads the document, locked with lock.
func (s *DefaultService) openDepositDocument(ctx context.Context, orderID, quotationID string, lock bool) (*depositDocument, error) {
	orderID, quotationID = strings.TrimSpace(orderID), strings.TrimSpace(quotationID)
	doc, id := salesOrderDocument, orderID
	switch {
	case (orderID == "") == (quotationID == ""):
		return nil, apperr.Validation("name a sales order or a quotation")
	case quotationID != "":
		doc, id = quotationDocument, quotationID
	}
	row, err := s.depositDocumentRow(ctx, doc.entity, id, lock)
	if err != nil {
		return nil, err
	}
	pricing, err := s.companySalePricing(ctx, conv.AsString(row["tenant_id"]), conv.AsString(row["company_id"]))
	if err != nil {
		return nil, err
	}
	base := strings.ToUpper(strings.TrimSpace(pricing.Currency))
	currency := strings.ToUpper(strings.TrimSpace(conv.AsString(row["currency"])))
	if currency == "" {
		currency = base
	}
	return &depositDocument{
		doc: doc, row: row, owner: doc.depositOwner(row), status: conv.AsString(row["status"]),
		currency: currency, base: base, decimals: money.Decimals(base),
	}, nil
}

func (s *DefaultService) depositDocumentRow(ctx context.Context, entity, id string, lock bool) (map[string]any, error) {
	if !lock {
		return s.Repo().Get(ctx, entity, id)
	}
	rows, _, err := s.Repo().ListForUpdate(ctx, entity, map[string]any{"id": id, "__skip_total": true}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound(entity, id)
	}
	return rows[0], nil
}

// orderDeposits is where the document stands.
func (s *DefaultService) orderDeposits(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) (types.OrderDeposits, error) {
	held, err := port.DocumentDeposits(ctx, d.owner)
	if err != nil {
		return types.OrderDeposits{}, err
	}
	out := types.OrderDeposits{
		Number: d.owner.Number, Status: d.status, Currency: d.currency,
		CustomerID: conv.AsString(d.row["customer_id"]), CustomerName: conv.AsString(d.row["customer_name"]),
		Total: d.money("total"), Held: held.Held, AwaitingRefund: held.AwaitingRefund, Deposits: held.Deposits,
	}
	if d.doc.entity == entityQuotation {
		out.QuotationID = d.owner.ID
	} else {
		out.SalesOrderID = d.owner.ID
		paid, err := port.OrderMoney(ctx, d.owner.ID)
		if err != nil {
			return out, err
		}
		out.Invoiced, out.Paid = paid.Invoiced, paid.Settled
		if out.Layaway, err = s.layawayOf(ctx, d); err != nil {
			return out, err
		}
	}
	received := out.Paid + out.Held
	out.LeftToPay = money.Round(math.Max(out.Total-received, 0), d.decimals)
	out.Asked, out.AskedPercent = askedDeposit(d.row, d.decimals)
	out.AskedLeft = money.Round(math.Max(math.Min(out.Asked-received, out.LeftToPay), 0), d.decimals)
	out.TakeRefusal = depositRefusal(d, out.LeftToPay)
	out.CanTake = out.TakeRefusal == ""
	return out, nil
}

// depositRefusal says why the document takes no deposit now, "" when it does.
func depositRefusal(d *depositDocument, left float64) string {
	switch {
	case d.doc.entity == entityQuotation && d.status == quotationConverted:
		return "This quotation became a sales order. Take the deposit on the order."
	case d.doc.entity == entityQuotation && d.status != quotationAccepted:
		return "A deposit is taken once the customer accepts the quotation."
	case d.status == salesOrderCancelled:
		return "This sales order is cancelled."
	case left <= 0:
		return "Nothing is left to pay."
	case d.status == salesOrderInvoiced:
		return "This sales order is fully invoiced. Receive the payment on its invoice."
	case d.currency != d.base:
		return fmt.Sprintf("Deposits are taken in %s. This quotation is in %s.", d.base, d.currency)
	}
	return ""
}

// normalizeDepositAsk checks what the document asks for ahead: a share of its
// total or an amount, one of them. Naming one clears the other.
func (h salesDocumentHooks) normalizeDepositAsk(ctx context.Context, companyID string, data map[string]any) error {
	if !anyKey(data, depositAskFields) {
		return nil
	}
	read := func(field string) (float64, error) {
		raw, given := data[field]
		if text, isText := raw.(string); isText && strings.TrimSpace(text) == "" {
			raw = nil
		}
		if !given || raw == nil {
			if given {
				data[field] = nil
			}
			return 0, nil
		}
		v, ok := conv.AsFloat64(raw)
		if !ok || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, apperr.Validation("the deposit must be a positive number")
		}
		if v == 0 {
			data[field] = nil
		}
		return v, nil
	}
	percent, err := read(fieldDepositPercent)
	if err != nil {
		return err
	}
	amount, err := read(fieldDepositAmount)
	if err != nil {
		return err
	}
	switch {
	case percent > 0 && amount > 0:
		return apperr.Validation("ask for the deposit as a percentage or as an amount, not both")
	case percent > 100:
		return apperr.Validation("a deposit is at most 100 percent")
	case percent > 0:
		data[fieldDepositPercent], data[fieldDepositAmount] = percent, nil
	case amount > 0:
		decimals, err := plugincaps.CompanyDecimals(ctx, h.port(), companyID)
		if err != nil {
			return err
		}
		data[fieldDepositAmount], data[fieldDepositPercent] = money.Round(amount, decimals), nil
	}
	return nil
}

// refuseWithDeposits keeps a document that holds money from being cancelled:
// the money is refunded or kept first, which is a decision somebody makes. A
// refund that waits for approval counts as made.
func (h salesDocumentHooks) refuseWithDeposits(ctx context.Context, row map[string]any, message string) error {
	port, err := heldDepositsPort(ctx, h.deps.Registry)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	held, err := port.DocumentDeposits(ctx, h.doc.depositOwner(row))
	if err != nil {
		return err
	}
	if held.Held-held.AwaitingRefund <= 0.00005 {
		return nil
	}
	return apperr.Conflict(message).WithDetails(map[string]any{"reason": "deposit_held", "held": held.Held})
}

func (h salesDocumentHooks) depositHeldMessage() string {
	return fmt.Sprintf("A deposit is held for this %s. Refund it or keep it first, then cancel.", h.doc.label())
}
