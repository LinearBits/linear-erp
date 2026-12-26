package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type onlinePaymentsResponse struct {
	// Account is the company's connection to its payment provider; null while
	// it has none.
	Account *onlinepay.Account `json:"account"`
	// Providers lists every payment provider available on this server.
	Providers []onlinepay.ProviderInfo `json:"providers,omitempty"`
}

// RegisterOnlinePaymentFunctions registers the settings of the account a
// company takes online payments through.
func RegisterOnlinePaymentFunctions(registry *functions.Registry, deps pluginkit.ServiceDeps) {
	pay := deps.OnlinePay
	answer := func(account *onlinepay.Account, err error) (onlinePaymentsResponse, error) {
		return onlinePaymentsResponse{Account: account, Providers: pay.Providers()}, err
	}
	configure, company := functions.WithPermission("settings", plugincaps.ActionConfigure), functions.WithWholeCompany()

	functions.RegisterTyped(registry, "getOnlinePayments",
		func(ctx context.Context, _ struct{}) (onlinePaymentsResponse, error) {
			return answer(pay.Get(ctx))
		}, configure, functions.WithReadOnly(), company)

	functions.RegisterTyped(registry, "saveOnlinePayments",
		func(ctx context.Context, req onlinepay.Change) (onlinePaymentsResponse, error) {
			return answer(pay.Save(ctx, req))
		}, configure, company)

	functions.RegisterTyped(registry, "removeOnlinePayments",
		func(ctx context.Context, _ struct{}) (onlinePaymentsResponse, error) {
			return answer(nil, pay.Remove(ctx))
		}, configure, company)
}
