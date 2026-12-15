package webhooks

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var webhooksManifest = pluginkit.New("webhooks").
	Title("Webhooks").
	Description("Outbound webhook delivery for platform domain events to external HTTP endpoints.").
	EnabledByDefault().
	MountAtRoot().
	CatalogStatus("production").
	Provides(pluginkit.Capability(plugincaps.CapWebhooksDelivery)).
	PermSet("webhook").
	// registerWebhook, updateWebhook, and deleteWebhook own the row.
	// A generic write cannot change the URL or the signing secret.
	// deleteWebhook sets deleted_at; a deleted webhook reads as not found.
	EntityWithPolicy("webhook", "webhooks", pluginkit.FlagStandardIsolation|pluginkit.FlagDefaultActive|pluginkit.FlagSoftDeletable).
	WithEntityReadOnly().
	// Delivery writes the log. A generic write cannot invent one.
	// Logs and queued deliveries belong to their webhook's company (company_id is required).
	EntityWithPolicy("webhooklog", "webhook_logs", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	// Delivery queues the attempt. A generic write cannot invent one or its secret.
	EntityWithPolicy("webhookdeliveryqueue", "webhook_delivery_queue", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	Functions("registerWebhook", "listWebhooks", "updateWebhook", "deleteWebhook", "getWebhookLogs", "listDeadLetterLogs", "retryDeadLetter", "sendTestWebhook").
	Subscribes("*").
	Build()

func (m *WebhookModule) Manifest() pluginkit.Manifest { return webhooksManifest }

var _ pluginkit.Plugin = (*WebhookModule)(nil)
