package commands

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// ProcessSaleTransactionHandler executes sale checkout.
type ProcessSaleTransactionHandler struct {
	Registry pluginkit.ServiceRegistry
}

func (h ProcessSaleTransactionHandler) Handle(ctx context.Context, cmd ProcessSaleTransactionCmd) (any, error) {
	port, err := resolveSalesCheckout(ctx, h.Registry)
	if err != nil {
		return nil, err
	}
	return port.ProcessSaleTransaction(ctx, cmd.Payload)
}

// ProcessVoidTransactionHandler voids a completed sale.
type ProcessVoidTransactionHandler struct {
	Registry pluginkit.ServiceRegistry
}

func (h ProcessVoidTransactionHandler) Handle(ctx context.Context, cmd ProcessVoidTransactionCmd) (any, error) {
	port, err := resolveSalesCheckout(ctx, h.Registry)
	if err != nil {
		return nil, err
	}
	return port.VoidSale(ctx, cmd.Payload)
}

// SettleCustomerDueHandler settles outstanding customer balance.
type SettleCustomerDueHandler struct {
	Registry pluginkit.ServiceRegistry
}

func (h SettleCustomerDueHandler) Handle(ctx context.Context, cmd SettleCustomerDueCmd) (any, error) {
	port, err := resolveSalesCheckout(ctx, h.Registry)
	if err != nil {
		return nil, err
	}
	return port.SettleCustomerDue(ctx, cmd.Payload)
}
