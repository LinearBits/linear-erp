package sales

import (
	"context"
	"encoding/json"

	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type checkoutPort struct {
	svc salesservice.Service
}

func NewCheckoutPort(svc salesservice.Service) plugincaps.SalesCheckoutPort {
	return checkoutPort{svc: svc}
}

func decodeCheckout[T any](payload json.RawMessage) (T, error) {
	var req T
	if err := json.Unmarshal(payload, &req); err != nil {
		return req, apperr.BadRequest("invalid payload: " + err.Error())
	}
	return req, nil
}

func (p checkoutPort) ProcessSaleTransaction(ctx context.Context, payload json.RawMessage) (any, error) {
	req, err := decodeCheckout[salestypes.ProcessSaleRequest](payload)
	if err != nil {
		return nil, err
	}
	return p.svc.ProcessSaleTransaction(ctx, req)
}

func (p checkoutPort) VoidSale(ctx context.Context, payload json.RawMessage) (any, error) {
	req, err := decodeCheckout[salestypes.VoidSaleRequest](payload)
	if err != nil {
		return nil, err
	}
	return p.svc.VoidSale(ctx, req)
}

func (p checkoutPort) SettleCustomerDue(ctx context.Context, payload json.RawMessage) (any, error) {
	req, err := decodeCheckout[salestypes.SettleCustomerDueRequest](payload)
	if err != nil {
		return nil, err
	}
	return p.svc.SettleCustomerDue(ctx, req)
}
