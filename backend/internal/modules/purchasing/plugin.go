package purchasing

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var purchasingManifest = pluginkit.New("purchasing").
	Title("Purchasing").
	Description("Purchase orders, vendor quotations and procurement.").
	MountAtRoot().
	EnabledByDefault().
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapBudgeting),
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		pluginkit.Capability(plugincaps.CapFinancePost),
		// What is low and where: without inventory nothing is planned.
		pluginkit.Capability(plugincaps.CapInventoryReorder),
		pluginkit.Capability(plugincaps.CapTaxCalculation),
	).
	CatalogStatus("production").
	// receive gates receiving goods against an order (receiving's
	// receivePurchaseOrder); approve gates approve/reject/cancel/close.
	PermSet("purchaseorder", "view", "create", "edit", "approve", "receive").
	PermSet("rfq").
	PermSet("vendorquotation").
	// create asks for goods; approve declines or reopens a request. Turning
	// one into orders takes purchaseorder:create.
	PermSet("purchaserequest", "view", "create", "edit", "approve").
	// Approval stamps and the receipt rate are written by the lifecycle
	// functions and receiving only; totals are derived from the lines.
	EntityWithRestrictedFieldsAndListPolicy("purchaseorder", "purchase_orders", pluginkit.FlagStandardIsolation,
		[]string{"order_number", "approved_at", "approved_by", "received_at", "exchange_rate"},
		// expected_at: the procurement hub counts open orders past their expected day.
		[]string{"supplier_id", "expected_at"},
		[]string{"issued_at", "expected_at", "received_at"}).
	WithEntityLifecycle(nil, "draft", []string{"order_number", "supplier_id"}).
	// received_quantity is written by receiving only.
	EntityWithRestrictedFieldsAndListPolicy("purchaseorderitem", "purchase_order_items", pluginkit.FlagStandardIsolation,
		[]string{"received_quantity"}, []string{"product_id", "purchase_order_id"}, nil).
	// RFQ numbers and award results are server-written; quotation supplier
	// names, currency and totals are derived.
	// A new RFQ is a draft or sent. A later save may send or cancel it.
	// awardRfq is the only way to award one. closed is not stored.
	EntityWithRestrictedFields("rfq", "rfqs", pluginkit.FlagStandardIsolation,
		[]string{"rfq_number", "awarded_quotation_id", "awarded_supplier_id"}).
	WithEntityLifecycle([]string{"draft", "sent", "awarded", "cancelled"}, "draft", nil).
	// A quotation is logged as received. awardRfq marks one awarded and the
	// rest rejected. A generic write cannot move one.
	// The RFQ page lists an RFQ's quotations, so rfq_id must be a filter.
	EntityWithRestrictedFieldsAndListPolicy("vendorquotation", "vendor_quotations", pluginkit.FlagStandardIsolation,
		[]string{"supplier_name", "currency", "total_amount"}, []string{"rfq_id", "supplier_id"}, nil).
	WithEntityLifecycle([]string{"received", "awarded", "rejected"}, "received", nil).
	// Goods someone asked for. orderPurchaseRequest and decidePurchaseRequest
	// settle it; a generic write changes what is asked for while it waits.
	EntityWithRestrictedFieldsAndListPolicy("purchaserequest", "purchase_requests", pluginkit.FlagStandardIsolation,
		[]string{"request_number", "decided_by", "decided_at", "decision_reason"},
		[]string{"warehouse_id", "needed_by"}, []string{"needed_by"}).
	WithEntityLifecycle([]string{"submitted", "ordered", "declined", "cancelled"}, "submitted", nil).
	Provides(plugincaps.CapPurchasingLookup, plugincaps.CapPurchasingReceive, plugincaps.CapPurchasingCommitments).
	Functions("approvePurchaseOrder", "awardRfq", "getPurchaseOrderMetrics", "getPurchaseOrderApproveOutcomes", "emailPurchaseOrder", "getPurchaseOrderPdf",
		"getReorderPlan", "draftReorderOrders", "orderPurchaseRequest", "decidePurchaseRequest").
	Requires(plugincaps.CapVendorLookup).
	Build()

func (m *PurchasingModule) Manifest() pluginkit.Manifest { return purchasingManifest }

var _ pluginkit.Plugin = (*PurchasingModule)(nil)
