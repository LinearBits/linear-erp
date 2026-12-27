package sales

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var salesManifest = pluginkit.New("sales").
	Title("Sales").
	Description("Sales orders, promotions, price lists, coupons, receipt templates and POS sales policies.").
	MountAtRoot().
	EnabledByDefault().
	Provides(
		pluginkit.Capability(plugincaps.CapSalesPolicy),
		pluginkit.Capability(plugincaps.CapSalesPricing),
		pluginkit.Capability(plugincaps.CapSalesPromotions),
		pluginkit.Capability(plugincaps.CapSalesCheckout),
		pluginkit.Capability(plugincaps.CapSalesLookup),
		pluginkit.Capability(plugincaps.CapSalesReporting),
		pluginkit.Capability(plugincaps.CapVisitDeposits),
		pluginkit.Capability(plugincaps.CapBookingRefunds),
		pluginkit.Capability(plugincaps.CapInvoiceEmails),
		// An enquiry that asks for prices becomes a quotation.
		pluginkit.Capability(plugincaps.CapQuotationDrafts),
		pluginkit.Capability(plugincaps.CapCustomerPapers),
		pluginkit.Capability(plugincaps.CapReturnSettlement),
		// An order from the public page is priced as the till would.
		pluginkit.Capability(plugincaps.CapOrderQuotes),
	).
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		pluginkit.Capability(plugincaps.CapPOSLookup),
		pluginkit.Capability(plugincaps.CapPOSSessionOps),
	).
	// Cross-suite capabilities, optional commerce apps, and returns validation degrade when disabled or absent.
	Uses(
		pluginkit.Capability(plugincaps.CapGiftCard),
		pluginkit.Capability(plugincaps.CapLoyaltyPoints),
		pluginkit.Capability(plugincaps.CapPromotionsLookup),
		pluginkit.Capability(plugincaps.CapWorkflow),
		pluginkit.Capability(plugincaps.CapFinancePost),
		// Sale, void and return journals: posted now, or kept by finance (or the
		// outbox when finance is off) and retried.
		pluginkit.Capability(plugincaps.CapJournalRequests),
		pluginkit.Capability(plugincaps.CapFinanceReceivables),
		// Money customers pay ahead for a quotation or an order.
		pluginkit.Capability(plugincaps.CapOrderDeposits),
		pluginkit.Capability(plugincaps.CapTaxCalculation),
		pluginkit.Capability(plugincaps.CapCurrencyExchange),
		pluginkit.Capability(plugincaps.CapCustomerLookup),
		pluginkit.Capability(plugincaps.CapCustomerCredit),
		// An invoice goes to the people chosen for a customer's invoices.
		pluginkit.Capability(plugincaps.CapInvoiceContacts),
		// A promotion can be for the members of some customer segments.
		pluginkit.Capability(plugincaps.CapCustomerSegments),
		pluginkit.Capability(plugincaps.CapFinanceLookup),
		pluginkit.Capability(plugincaps.CapInventoryLookup),
		pluginkit.Capability(plugincaps.CapInventoryStock),
		// What the bundles on a sale are made of.
		pluginkit.Capability(plugincaps.CapCatalogStockFacts),
		// A confirmed sales order holds its stock until it is delivered,
		// invoiced or cancelled; a delivery takes its goods out.
		pluginkit.Capability(plugincaps.CapSalesOrderStock),
		pluginkit.Capability(plugincaps.CapReturnsProcess),
		// A till sale of a ticket type or a booking bills it with that app. A
		// membership is sold on an invoice: the till refuses a line naming one.
		pluginkit.Capability(plugincaps.CapTicketBilling),
		pluginkit.Capability(plugincaps.CapBookingBilling),
		pluginkit.Capability(plugincaps.CapMembershipBilling),
		// The sale that takes the money for an online order finishes it.
		pluginkit.Capability(plugincaps.CapOnlineOrders),
		// The copy of an invoice its customer was sent is kept with it.
		pluginkit.Capability(plugincaps.CapAttachments),
		// The electronic form of an invoice, attached to its email.
		pluginkit.Capability(plugincaps.CapEInvoices),
	).
	// Stock that arrives, or that a cancelled order frees, is set aside for the
	// oldest sales order waiting for it.
	Subscribes("stock.updated", "sales_order.cancelled").
	CatalogStatus("production").
	PermSet("sale", "view", "create", "edit", "void").
	PermSet("salesorder").
	PermSet("salesdelivery", "view", "create", "edit").
	Perm("payment", "create").
	Perm("invoice", "view", "create").
	Perm("tax", "view").
	Perm("journalentry", "view", "create").
	EntityWithListPolicy("sale", "sales", pluginkit.FlagStandardIsolation|pluginkit.FlagVoidable, []string{
		"customer_id", "register_id", "cashier_id", "sales_rep_id", "sale_date",
		"idempotency_key", "invoice_number", "session_id",
	}, []string{"sale_date"}).
	WithEntityLifecycle([]string{"pending", "completed", "cancelled", "voided", "refunded", "partially_refunded"}, "pending", []string{
		"sale_date", "customer_id", "total", "items",
	},
		pluginkit.StatusTransition{From: "pending", To: "completed"},
		pluginkit.StatusTransition{From: "completed", To: "voided"},
		pluginkit.StatusTransition{From: "completed", To: "refunded"},
		pluginkit.StatusTransition{From: "completed", To: "partially_refunded"},
		pluginkit.StatusTransition{From: "pending", To: "cancelled"},
	).
	WithEntityReadOnly().
	// Quotations and sales orders: lines, totals and numbers are the sales
	// service's; a quotation becomes an order only through convertQuotation,
	// and an order becomes invoiced only through invoiceSalesOrder.
	EntityWithRestrictedFieldsAndListPolicy("salesorder", "sales_orders", pluginkit.FlagStandardIsolation,
		[]string{"order_number", "subtotal", "total", "quotation_id", "converted_to_invoice", "converted_invoice_id", "approval_note", "has_backorder", "payment_status"},
		[]string{"customer_id", "sales_rep_id", "quotation_id", "has_backorder", "payment_status", "delivery_zone"}, []string{"order_date"}).
	// A confirmation that needs approval waits as pending_approval; the
	// decision confirms the order or sends it back to pending.
	WithEntityLifecycle([]string{"pending", "pending_approval", "confirmed", "processing", "invoiced", "cancelled"}, "pending", []string{"customer_id"},
		pluginkit.StatusTransition{From: "pending", To: "confirmed"},
		pluginkit.StatusTransition{From: "pending", To: "pending_approval"},
		pluginkit.StatusTransition{From: "pending_approval", To: "confirmed"},
		pluginkit.StatusTransition{From: "pending_approval", To: "pending"},
		pluginkit.StatusTransition{From: "pending_approval", To: "cancelled"},
		pluginkit.StatusTransition{From: "confirmed", To: "processing"},
		pluginkit.StatusTransition{From: "pending", To: "cancelled"},
		pluginkit.StatusTransition{From: "confirmed", To: "cancelled"},
		pluginkit.StatusTransition{From: "processing", To: "cancelled"},
	).
	// A delivery of a sales order: a pick list while it is a draft, a delivery
	// note once it is dispatched. The delivery functions write it with the
	// order's delivered quantities and its stock.
	EntityWithListPolicy("salesdelivery", "sales_deliveries", pluginkit.FlagStandardIsolation, []string{
		"sales_order_id", "customer_id", "warehouse_id", "delivery_zone",
	}, []string{"dispatched_at", "delivery_number"}).
	WithEntityLifecycle([]string{"draft", "dispatched", "delivered", "cancelled"}, "draft", []string{"sales_order_id"},
		pluginkit.StatusTransition{From: "draft", To: "dispatched"},
		pluginkit.StatusTransition{From: "dispatched", To: "delivered"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "dispatched", To: "cancelled"},
		pluginkit.StatusTransition{From: "delivered", To: "cancelled"},
	).
	WithEntityReadOnly().
	// A return is created completed by processReturn and is final: its refund
	// and restock stand, and voiding it would free its units to be returned
	// (and refunded) again.
	EntityWithListPolicy("return", "returns", pluginkit.FlagStandardIsolation, []string{
		"customer_id", "sale_id", "session_id",
	}, []string{"return_date"}).
	WithEntityLifecycle([]string{plugincaps.ReturnStatusCompleted}, plugincaps.ReturnStatusCompleted, []string{"sale_id"}).
	WithEntityReadOnly().
	// Checkout inserts a sale's lines. Void and return processing are the only
	// later changes. A generic write cannot create, edit, or delete a line.
	EntityWithListPolicy("saleitem", "sale_items", pluginkit.FlagStandardIsolation, []string{
		"sale_id", "product_id", "product_variant_id",
	}, nil).
	WithEntityReadOnly().
	EntityWithRestrictedFieldsAndListPolicy("quotation", "quotations", pluginkit.FlagStandardIsolation,
		[]string{"quotation_number", "subtotal", "total", "sales_order_id"},
		[]string{"customer_id", "sales_rep_id"}, []string{"valid_until"}).
	WithEntityLifecycle([]string{"draft", "sent", "accepted", "rejected", "expired", "converted", "cancelled"}, "draft", []string{"customer_id"},
		pluginkit.StatusTransition{From: "draft", To: "sent"},
		pluginkit.StatusTransition{From: "sent", To: "accepted"},
		pluginkit.StatusTransition{From: "sent", To: "rejected"},
		pluginkit.StatusTransition{From: "sent", To: "expired"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "sent", To: "cancelled"},
		pluginkit.StatusTransition{From: "accepted", To: "cancelled"},
	).
	// The dates, the last invoice and what went wrong are the server's.
	EntityWithRestrictedFieldsAndListPolicy("recurringinvoice", "recurring_invoices", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable,
		[]string{"customer_name", "anchor_day", "source_invoice_id", "last_invoice_id", "last_run_on", "problem"},
		[]string{"customer_id", "source_invoice_id"}, []string{"next_date"}).
	WithEntityLifecycle([]string{"active", "paused", "ended"}, "active", []string{"name", "customer_id", "frequency", "next_date", "items"},
		pluginkit.StatusTransition{From: "active", To: "paused"},
		pluginkit.StatusTransition{From: "paused", To: "active"},
		pluginkit.StatusTransition{From: "active", To: "ended"},
		pluginkit.StatusTransition{From: "paused", To: "ended"},
	).
	// The till parks an order, then retrieves it or voids it. Retrieved and
	// voided stay final so the order cannot return to the parked list.
	EntityWithListPolicy("parkedorder", "parked_orders", pluginkit.FlagStandardIsolation, []string{"register_id"}, nil).
	WithEntityLifecycle([]string{"parked", "retrieved", "voided"}, "parked", nil,
		pluginkit.StatusTransition{From: "parked", To: "retrieved"},
		pluginkit.StatusTransition{From: "parked", To: "voided"},
	).
	// Checkout inserts a promotion claim. A void marks it released. A generic
	// write cannot create, edit, or delete one, so a save cannot grant or
	// return a promotion use.
	EntityWithListPolicy("salepromotionclaim", "sale_promotion_claims", pluginkit.FlagStandardIsolation, []string{
		"sale_id", "promotion_id", "customer_id", "released",
	}, nil).
	WithEntityReadOnly().
	// Checkout inserts a coupon redemption and records the discount. A void
	// marks it released. A generic write cannot create, edit, or delete one,
	// so a save cannot grant or return a coupon use.
	Entity("couponredemption", "coupon_redemptions").
	WithEntityReadOnly().
	// A price list is live when its status is active and its approval is approved.
	// A save may set active or inactive. A blank create becomes active. The
	// Active checkbox and approval follow that status. Retiring a list uses
	// the archive flag, not an approval value.
	EntityWithListPolicy("pricelist", "price_lists", pluginkit.FlagStandardIsolation, []string{"is_active"}, []string{"priority"}).
	WithEntityLifecycle([]string{"active", "inactive"}, "active", []string{"name"}).
	// A coupon is a catalog row. A save may set active or inactive. A blank
	// create becomes active. Checkout redeems only an active coupon and owns
	// current_uses. A coupon is removed by archiving, which keeps its redemptions.
	EntityWithRestrictedFieldsAndListPolicy("coupon", "coupons", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable,
		[]string{"current_uses"}, []string{"code"}, []string{"code"}).
	WithEntityLifecycle([]string{"active", "inactive"}, "active", []string{"code"}).
	// A template has no status. Checkout prints the company's active default.
	EntityWithListPolicy("receipttemplate", "receipt_templates", pluginkit.FlagStandardIsolation, []string{"is_active"}, nil).
	// The receipt functions issue and number each copy. A generic write cannot
	// create, edit, delete, archive, or void one.
	EntityWithListPolicy("receipt", "receipts", pluginkit.FlagStandardIsolation,
		[]string{"sale_id", "receipt_type"}, []string{"issued_at"}).
	WithEntityReadOnly().
	PermSet("receipt", "view", "create", "edit", "delete").
	PermSet("quotation").
	PermSet("receipttemplate", "view").
	Functions(
		"getSaleTaxRates",
		"listSalespeople",
		"getShopSetupStatus",
		"checkSaleApproval",
		"processSaleTransaction",
		"processVoidTransaction",
		"settleCustomerDue",
		"getRecentSales",
		"processReturn",
		"resolveOfflineReturn",
		"refundExchangeCredit",
		"getSaleExchangeCredit",
		"discardOfflineSale",
		"resolvePrice",
		"resolveBulkPrices",
		"applyPromotions",
		"calculateLoyaltyPoints",
		"listPendingRefunds",
		"markPendingRefundManual",
		"listPendingSaleJournals",
		"retryPendingSaleJournals",
		"depositStoreCredit",
		"getOrderDeposits",
		"takeOrderDeposit",
		"refundOrderDeposit",
		"keepOrderDeposit",
		"applyOrderDeposits",
		"returnKeptDeposit",
		"findTillOrders",
		"getTillOrder",
		"quoteLayaway",
		"createLayaway",
		"collectLayaway",
		"cancelLayaway",
		"changeLayawayDate",
		"convertQuotation",
		"invoiceSalesOrder",
		"getSalesOrderFulfilment",
		"getSalesDeliveryParts",
		"createSalesDelivery",
		"updateSalesDelivery",
		"dispatchSalesDelivery",
		"confirmSalesDelivery",
		"cancelSalesDelivery",
		"previewCreditNote",
		"issueCreditNote",
		"getSaleReceipt",
		"printSaleReceipt",
		"emailSaleReceipt",
		"emailSalesDocument",
		"getCustomerStatement",
		"getSalesDocumentPdf",
		"createDocumentLink",
		"listDocumentLinks",
		"revokeDocumentLink",
		"getInvoiceEmail",
		"getInvoiceQr",
		"makeInvoiceRecurring",
		"previewReceiptTemplate",
		"getSalesOrderMetrics",
		"getQuotationMetrics",
	).
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *SalesModule) Manifest() pluginkit.Manifest { return salesManifest }

var _ pluginkit.Plugin = (*SalesModule)(nil)
