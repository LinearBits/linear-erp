package online

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the page's settings, for whoever configures the point
// of sale of the whole company, and the orders, for whoever uses the till they
// name.
func RegisterFunctions(registry *functions.Registry, s *Service) {
	configure := functions.WithPermission(pluginID, plugincaps.ActionConfigure)
	functions.RegisterTyped(registry, "getOnlineOrderPage",
		func(ctx context.Context, _ struct{}) (*PageSettings, error) { return s.PageSettings(ctx) },
		configure, functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "saveOnlineOrderPage", s.SavePage, configure, functions.WithWholeCompany())
	functions.RegisterTyped(registry, "replaceOnlineOrderLink",
		func(ctx context.Context, _ struct{}) (*PageSettings, error) { return s.ReplaceLink(ctx) },
		configure, functions.WithWholeCompany())

	till := functions.WithPermission(pluginID, plugincaps.ActionView)
	functions.RegisterTyped(registry, "listOnlineOrders", s.List, till, functions.WithReadOnly())
	functions.RegisterTyped(registry, "listOnlineOrderMessages", s.Messages, till, functions.WithReadOnly())
	functions.RegisterTyped(registry, "acceptOnlineOrder", s.Accept, till)
	functions.RegisterTyped(registry, "declineOnlineOrder", s.Decline, till)
	functions.RegisterTyped(registry, "markOnlineOrderReady", s.Ready, till)
	functions.RegisterTyped(registry, "refundOnlineOrder", s.RefundOrder, till)
	functions.RegisterTyped(registry, "getOnlineOrderPushConfig", s.PushConfig, till, functions.WithReadOnly())
	functions.RegisterTyped(registry, "subscribeOnlineOrderPush", s.SubscribePush, till)
	functions.RegisterTyped(registry, "unsubscribeOnlineOrderPush", s.UnsubscribePush, till)
}
