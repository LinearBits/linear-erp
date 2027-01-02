package service

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
)

// SaleApprovalCheck is what checkSaleApproval answers: the approval checkout
// would refuse this cart without, in checkout's own words and binding, or why
// it cannot be sold at all (Blocked, with only the message): there is not the
// stock, or a rule of the company refuses it.
type SaleApprovalCheck struct {
	Required bool           `json:"required"`
	Blocked  bool           `json:"blocked,omitempty"`
	Message  string         `json:"message,omitempty"`
	Approval map[string]any `json:"approval,omitempty"`
}

// errOnlyAsked undoes the transaction of a check, which keeps nothing. To the
// transaction it is a refusal like any other, not a fault to report.
var errOnlyAsked error = apperr.Conflict("the sale was only asked about")

// CheckSaleApproval tells the till, when payment opens or the cashier picks
// another way to pay, whether the shop has the stock, whether a rule of the
// company refuses the sale and whether the cart's discount needs a manager, so
// that the cashier knows before taking the money or charging a card. It judges
// the cart exactly as checkout does, as if it were paid in full the way it
// names, and keeps nothing. Any other reason checkout would refuse the cart is
// left to checkout, which decides again: an answer here never lets a sale
// through.
func (s *DefaultService) CheckSaleApproval(ctx context.Context, req types.ProcessSaleRequest) (*SaleApprovalCheck, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CheckSaleApproval")
	defer span.End()

	// A token in the request would be spent; what is asked is what is needed.
	req.DiscountApprovalToken = ""
	req.TaxExemptApprovalToken = ""
	p, ctx, err := s.parseSaleParams(ctx, req)
	if err != nil {
		return nil, err
	}
	p.AmountReceived, p.TipAmount = p.Total, decimal.Zero
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		bound, err := s.bindSaleSession(txCtx, p)
		if err != nil {
			return err
		}
		if err := s.checkSaleStock(txCtx, bound); err != nil {
			return err
		}
		bound, err = s.reconcileSaleTotals(txCtx, s.Repo(), bound)
		if _, _, needed := approvalRequiredDetails(err); err != nil && !needed {
			return err
		}
		if refusal := newSaleRefusal(txCtx, bound); refusal != nil {
			return refusal
		}
		return cmp.Or(err, errOnlyAsked)
	})
	if details, message, ok := approvalRequiredDetails(err); ok {
		return &SaleApprovalCheck{Required: true, Message: message, Approval: details}, nil
	}
	var refused *apperr.AppError
	if errors.As(err, &refused) && (refused.ErrorCode == apperr.ErrCodeInsufficientStock || rulehooks.IsRefusal(err)) {
		return &SaleApprovalCheck{Blocked: true, Message: refused.Message}, nil
	}
	if err != nil && apperr.HTTPStatus(err) >= 500 {
		return nil, err
	}
	return &SaleApprovalCheck{}, nil
}

// newSaleRefusal is what the company's rules on new sales and on new gift cards
// say against the sale this cart would become, or nil. They cannot read yet what
// is known only once it is paid, such as its number.
func newSaleRefusal(ctx context.Context, p saleParams) error {
	sale := saleCreatedPayload(p)
	for _, later := range []string{"id", "sale_number", "invoice_number", "amount_received", "change_given", "tip_amount", events.CheckoutPayloadKey} {
		delete(sale, later)
	}
	if refusal := newRecordRefusal(ctx, "Sale", sale); refusal != nil {
		return refusal
	}
	for _, item := range p.Items {
		if item.Quantity <= 0 || strings.TrimSpace(item.GiftCardNumber) != "" || !isGiftCardProduct(p.ProductByID[item.ProductID]) {
			continue
		}
		value := item.LineTotal.InexactFloat64()
		if !item.IsGiftCard {
			value = saleRound(p, value/item.Quantity)
		}
		card := map[string]any{
			"amount": value, "initial_balance": value, "balance": value, "current_balance": value, "currency": p.Currency,
			"status": "ACTIVE", "customer_id": cmp.Or(strings.TrimSpace(item.GiftCardCustomerID), p.CustomerID),
			"reference_type": "sale",
		}
		if refusal := newRecordRefusal(ctx, "GiftCard", card); refusal != nil {
			return refusal
		}
	}
	return nil
}

// newRecordRefusal asks the company's rule on new records of this kind about
// one that is not written. The transaction it is asked in is undone, so what the
// rule lets through is not kept as a decision.
func newRecordRefusal(ctx context.Context, entity string, draft map[string]any) error {
	rules, hook := crud.DefaultRegistry().Rules(), rulehooks.Record(entity, rulehooks.Create)
	// Rules that cannot be read are checkout's to report.
	if live, _ := rules.Has(ctx, hook); !live {
		return nil
	}
	if _, err := rules.Ask(ctx, hook, rulehooks.Subject{Record: draft}); rulehooks.IsRefusal(err) {
		return err
	}
	return nil
}

// checkSaleStock refuses a cart the shop has no stock to sell. Any other
// trouble with its lines is checkout's to say.
func (s *DefaultService) checkSaleStock(ctx context.Context, p saleParams) error {
	port, ok := s.inventoryWrite.(plugincaps.SaleStockPort)
	if !ok {
		return nil
	}
	warehouse, err := s.resolveSaleWarehouseID(ctx, p)
	if err != nil {
		return nil //nolint:nilerr // checkout names the missing warehouse
	}
	items := make([]plugincaps.StockItem, 0, len(p.Items))
	for _, item := range p.Items {
		if item.IsCustom || item.ProductID == "" || item.Quantity <= 0 {
			continue
		}
		for _, part := range saleLineParts(item) {
			items = append(items, plugincaps.StockItem{
				ProductID: part.ProductID, VariantID: part.VariantID,
				WarehouseID: stringutil.FirstNonEmpty(part.WarehouseID, warehouse),
				Delta:       -part.Quantity, MovementType: "sale",
			})
		}
	}
	err = port.CheckSaleStock(ctx, plugincaps.StockUpdateRequest{TenantID: p.TenantID, CompanyID: p.CompanyID, Items: items})
	var refused *apperr.AppError
	if errors.As(err, &refused) && refused.ErrorCode == apperr.ErrCodeInsufficientStock {
		return err
	}
	return nil
}

// approvalRequiredDetails returns the binding a refusal asks an approval for.
func approvalRequiredDetails(err error) (map[string]any, string, bool) {
	var app *apperr.AppError
	if !errors.As(err, &app) {
		return nil, "", false
	}
	details, ok := app.Details.(map[string]any)
	if !ok || details["reason"] != "approval_required" {
		return nil, "", false
	}
	return details, app.Message, true
}
