package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
)

// RegisterFunctions wires the webhook functions; all of them need
// settings:configure, like the workspace webhooks page.
func RegisterFunctions(registry *functions.Registry, svc types.WebhookService) {
	functions.RegisterTyped(
		registry,
		"registerWebhook",
		svc.RegisterWebhook,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
	)
	functions.RegisterTyped(
		registry,
		"listWebhooks",
		svc.ListWebhooks,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"updateWebhook",
		svc.UpdateWebhook,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
	)
	functions.RegisterTyped(
		registry,
		"deleteWebhook",
		svc.DeleteWebhook,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
	)
	functions.RegisterTyped(
		registry,
		"getWebhookLogs",
		svc.GetWebhookLogs,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"listDeadLetterLogs",
		svc.ListDeadLetterLogs,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"retryDeadLetter",
		svc.RetryDeadLetter,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
	)
	functions.RegisterTyped(
		registry,
		"sendTestWebhook",
		svc.SendTestWebhook,
		functions.WithPermission("settings", plugincaps.ActionConfigure),
	)
}
