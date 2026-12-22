package service

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
)

// SaleApprovalCheck is what checkSaleApproval answers: the approval checkout
// would refuse this cart without, in checkout's own words and binding, or that
// there is not the stock to sell it (Blocked, with only the message).
type SaleApprovalCheck struct {
	Required bool           `json:"required"`
	Blocked  bool           `json:"blocked,omitempty"`
	Message  string         `json:"message,omitempty"`
	Approval map[string]any `json:"approval,omitempty"`
}

// CheckSaleApproval tells the till, when payment opens, whether the shop has
// the stock and whether the cart's discount needs a manager, so the cashier
// knows before taking the money. It prices the cart and judges the discount
// exactly as checkout does and writes nothing. Any other reason checkout would
// refuse the cart is left to checkout, which decides again: an answer here
// never lets a sale through.
func (s *DefaultService) CheckSaleApproval(ctx context.Context, req types.ProcessSaleRequest) (*SaleApprovalCheck, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CheckSaleApproval")
	defer span.End()

	// A token in the request would be spent; what is asked is what is needed.
	req.DiscountApprovalToken = ""
	// The service charge comes after the discount is decided and needs no
	// approval; left out, asking never adds the company's service charge product.
	req.OrderType, req.ServiceCharge = "", nil
	p, ctx, err := s.parseSaleParams(ctx, req)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		bound, err := s.bindSaleSession(txCtx, p)
		if err != nil {
			return err
		}
		if err := s.checkSaleStock(txCtx, bound); err != nil {
			return err
		}
		_, err = s.reconcileSaleTotals(txCtx, s.Repo(), bound)
		return err
	})
	var refused *apperr.AppError
	if errors.As(err, &refused) && refused.ErrorCode == apperr.ErrCodeInsufficientStock {
		return &SaleApprovalCheck{Blocked: true, Message: refused.Message}, nil
	}
	if details, message, ok := approvalRequiredDetails(err); ok {
		return &SaleApprovalCheck{Required: true, Message: message, Approval: details}, nil
	}
	if err != nil && apperr.HTTPStatus(err) >= 500 {
		return nil, err
	}
	return &SaleApprovalCheck{}, nil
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
		if item.ProductID == "" || item.Quantity <= 0 {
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
