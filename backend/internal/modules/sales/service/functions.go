package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions registers all sales-module named functions.
// processSaleTransaction, processVoidTransaction, and settleCustomerDue register via platform/commands.
func RegisterFunctions(registry *functions.Registry, svc Service) {
	if def, ok := svc.(*DefaultService); ok {
		functions.RegisterTyped(
			registry,
			"getSaleTaxRates",
			def.GetSaleTaxRates,
			// Rates are not sensitive: the product form lists them too, so
			// every business role (tax:view) may read them.
			functions.WithPermission("tax", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		// Names only: whoever sells may put the sale down to a colleague.
		functions.RegisterTyped(
			registry,
			"listSalespeople",
			def.ListSalespeople,
			functions.WithPermission("sale", plugincaps.ActionCreate),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"getShopSetupStatus",
			def.GetShopSetupStatus,
			functions.WithPermission("sale", plugincaps.ActionCreate),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"checkSaleApproval",
			def.CheckSaleApproval,
			functions.WithPermission("sale", plugincaps.ActionCreate),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(registry, "getSalesOrderMetrics",
			func(ctx context.Context, _ struct{}) (map[string]any, error) {
				snap, err := def.GetSalesOrderMetrics(ctx)
				if err != nil {
					return nil, err
				}
				if snap == nil {
					return map[string]any{
						"total_count":     int64(0),
						"confirmed_count": int64(0),
						"pending_count":   int64(0),
						"total_amount":    float64(0),
					}, nil
				}
				return map[string]any{
					"total_count":         snap.TotalCount,
					"confirmed_count":     snap.PositiveCount,
					"pending_count":       snap.PendingCount,
					"total_amount":        snap.TotalAmount,
					"amounts_by_currency": snap.AmountsByCurrency,
				}, nil
			},
			functions.WithPermission("salesorder", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		registerDeliveryFunctions(registry, def)
		functions.RegisterTyped(registry, "getQuotationMetrics",
			func(ctx context.Context, _ struct{}) (map[string]any, error) {
				snap, err := def.GetQuotationMetrics(ctx)
				if err != nil {
					return nil, err
				}
				if snap == nil {
					return map[string]any{
						"total_count":    int64(0),
						"accepted_count": int64(0),
						"pending_count":  int64(0),
						"total_amount":   float64(0),
					}, nil
				}
				return map[string]any{
					"total_count":         snap.TotalCount,
					"accepted_count":      snap.PositiveCount,
					"pending_count":       snap.PendingCount,
					"total_amount":        snap.TotalAmount,
					"amounts_by_currency": snap.AmountsByCurrency,
				}, nil
			},
			functions.WithPermission("quotation", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		// processReturn is the POS return: pos:access admits cashiers, and the
		// service itself requires refund authority or a manager's approval.
		functions.RegisterTyped(
			registry,
			"processReturn",
			def.ProcessReturn,
			functions.WithPermission("pos", plugincaps.ActionAccess),
			functions.WithRecord("Sale", "sale_id"),
		)
		// refundExchangeCredit pays out the exchange credit a return still
		// holds after its exchange sale never went through; the service
		// requires refund authority or a supervisor's approval, like the return.
		functions.RegisterTyped(
			registry,
			"refundExchangeCredit",
			def.RefundExchangeCredit,
			functions.WithPermission("pos", plugincaps.ActionAccess),
			functions.WithRecord("Return", "return_id"),
		)
		functions.RegisterTyped(
			registry,
			"getSaleExchangeCredit",
			def.GetSaleExchangeCredit,
			functions.WithPermission("pos", plugincaps.ActionAccess),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"resolveOfflineReturn",
			def.ResolveOfflineReturn,
			functions.WithPermission("pos", plugincaps.ActionAccess),
			functions.WithRecord("Sale", "sale_id"),
		)
		// The service requires a supervisor's approval with void authority.
		functions.RegisterTyped(
			registry,
			"discardOfflineSale",
			def.DiscardOfflineSale,
			functions.WithPermission("pos", plugincaps.ActionAccess),
		)
		functions.RegisterTyped(
			registry,
			"listPendingSaleJournals",
			def.ListPendingSaleJournals,
			functions.WithPermission("journalentry", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"depositStoreCredit",
			def.DepositStoreCredit,
			functions.WithPermission("payment", plugincaps.ActionCreate),
			functions.WithRecord("Customer", "customer_id"),
		)
		registerDepositFunctions(registry, def)
		registerTillOrderFunctions(registry, def)
		functions.RegisterTyped(
			registry,
			"convertQuotation",
			def.ConvertQuotation,
			functions.WithPermission("quotation", plugincaps.ActionEdit),
			functions.WithLifecycle(functions.Lifecycle{Entity: "quotation", IDKey: "quotation_id"}),
		)
		functions.RegisterTyped(
			registry,
			"invoiceSalesOrder",
			def.InvoiceSalesOrder,
			functions.WithPermission("invoice", plugincaps.ActionCreate),
			functions.WithBranchChoice(),
			functions.WithLifecycle(functions.Lifecycle{Entity: "salesOrder", Verb: "invoice", IDKey: "sales_order_id"}),
		)
		functions.RegisterTyped(
			registry,
			"previewCreditNote",
			def.PreviewCreditNote,
			functions.WithPermission("invoice", plugincaps.ActionCreate),
		)
		functions.RegisterTyped(
			registry,
			"issueCreditNote",
			def.IssueCreditNote,
			functions.WithPermission("invoice", plugincaps.ActionCreate),
		)
		// Receipts need access to the sale (sale:view, company and data
		// scope); the service asks pos:access for a printed copy and
		// sale:edit for an emailed one.
		functions.RegisterTyped(
			registry,
			"getSaleReceipt",
			def.GetSaleReceipt,
			functions.WithPermission("sale", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"printSaleReceipt",
			def.PrintSaleReceipt,
			functions.WithPermission("sale", plugincaps.ActionView),
		)
		functions.RegisterTyped(
			registry,
			"previewReceiptTemplate",
			def.PreviewReceiptTemplate,
			functions.WithPermission("receipttemplate", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"emailSaleReceipt",
			def.EmailSaleReceipt,
			functions.WithPermission("sale", plugincaps.ActionView),
		)
		// The service checks edit on the document emailed (quotation,
		// sales order or invoice; invoice edit for a customer statement).
		functions.RegisterTyped(
			registry,
			"emailSalesDocument",
			def.EmailSalesDocument,
			functions.WithAllowAll(),
		)
		// The service checks that the caller may see the document (and, for a
		// statement, the customer's invoices).
		functions.RegisterTyped(
			registry,
			"getSalesDocumentPdf",
			def.GetSalesDocumentPDF,
			functions.WithAllowAll(),
			functions.WithReadOnly(),
		)
		// Links to documents ask for the same: the service checks it for the kind
		// of document that is named.
		functions.RegisterTyped(
			registry,
			"createDocumentLink",
			def.CreateDocumentLink,
			functions.WithAllowAll(),
		)
		functions.RegisterTyped(
			registry,
			"listDocumentLinks",
			def.ListDocumentLinks,
			functions.WithAllowAll(),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"revokeDocumentLink",
			def.RevokeDocumentLink,
			functions.WithAllowAll(),
		)
		functions.RegisterTyped(
			registry,
			"getInvoiceQr",
			def.GetInvoiceQR,
			functions.WithPermission("invoice", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"getInvoiceEmail",
			def.GetInvoiceEmail,
			functions.WithPermission("invoice", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"getCustomerStatement",
			def.GetCustomerStatement,
			functions.WithPermission("invoice", plugincaps.ActionView),
			functions.WithReadOnly(),
		)
		functions.RegisterTyped(
			registry,
			"retryPendingSaleJournals",
			def.RetryPendingSaleJournals,
			functions.WithPermission("journalentry", plugincaps.ActionCreate),
		)
	}
	functions.RegisterTyped(
		registry,
		"getRecentSales",
		svc.GetRecentSales,
		functions.WithPermission("sale", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"resolvePrice",
		svc.ResolvePrice,
		functions.WithPermission("product", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"resolveBulkPrices",
		svc.ResolveBulkPrices,
		functions.WithPermission("product", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"applyPromotions",
		svc.ApplyPromotions,
		functions.WithPermission("sale", plugincaps.ActionCreate),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"calculateLoyaltyPoints",
		svc.CalculateLoyaltyPoints,
		functions.WithPermission("sale", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	if def, ok := svc.(*DefaultService); ok {
		functions.RegisterTyped(registry, "listPendingRefunds", def.ListPendingRefunds,
			functions.WithPermission("sale", plugincaps.ActionVoid), functions.WithReadOnly(), functions.WithWholeCompany())
		functions.RegisterTyped(registry, "markPendingRefundManual", def.MarkPendingRefundManual,
			functions.WithPermission("sale", plugincaps.ActionVoid), functions.WithWholeCompany(),
			functions.WithRecord("Payment", "payment_id"))
	}
}

// registerDepositFunctions registers the deposits of quotations and sales
// orders. The service checks the caller may open the document itself; money
// needs payment:create, taking back a decision payment:edit, as elsewhere.
func registerDepositFunctions(registry *functions.Registry, svc *DefaultService) {
	take, order := functions.WithPermission("payment", plugincaps.ActionCreate), functions.WithRecord("SalesOrder", "sales_order_id")
	functions.RegisterTyped(registry, "getOrderDeposits", svc.GetOrderDeposits,
		functions.WithPermission("payment", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "takeOrderDeposit", svc.TakeOrderDeposit, take, order)
	functions.RegisterTyped(registry, "refundOrderDeposit", svc.RefundOrderDeposit, take, order)
	functions.RegisterTyped(registry, "keepOrderDeposit", svc.KeepOrderDeposit, take, order)
	functions.RegisterTyped(registry, "applyOrderDeposits", svc.ApplyOrderDeposits, take,
		functions.WithLifecycle(functions.Lifecycle{Entity: "salesOrder", Verb: "apply_deposits", IDKey: "sales_order_id"}))
	functions.RegisterTyped(registry, "returnKeptDeposit", svc.ReturnKeptDeposit,
		functions.WithPermission("payment", plugincaps.ActionEdit), order)
}

// registerTillOrderFunctions registers what a till does with sales orders:
// finding one to take money for, and goods set aside until they are paid for.
func registerTillOrderFunctions(registry *functions.Registry, svc *DefaultService) {
	till, order := functions.WithPermission("pos", plugincaps.ActionAccess), functions.WithRecord("SalesOrder", "sales_order_id")
	functions.RegisterTyped(registry, "findTillOrders", svc.FindTillOrders, till, functions.WithReadOnly())
	functions.RegisterTyped(registry, "getTillOrder", svc.GetTillOrder, till, functions.WithReadOnly())
	functions.RegisterTyped(registry, "quoteLayaway", svc.QuoteLayaway, till, functions.WithReadOnly())
	functions.RegisterTyped(registry, "createLayaway", svc.CreateLayaway, till, functions.WithRecord("Customer", "customer_id"))
	functions.RegisterTyped(registry, "collectLayaway", svc.CollectLayaway, till, order)
	functions.RegisterTyped(registry, "cancelLayaway", svc.CancelLayaway, till, order)
	functions.RegisterTyped(registry, "changeLayawayDate", svc.ChangeLayawayDate,
		functions.WithPermission("salesorder", plugincaps.ActionEdit))
}

// registerDeliveryFunctions registers the deliveries of sales orders. Making
// one is a permission of its own (a sales rep prepares the pick list); sending,
// changing and cancelling it is the warehouse's (salesdelivery:edit).
func registerDeliveryFunctions(registry *functions.Registry, svc *DefaultService) {
	edit := functions.WithPermission("salesdelivery", plugincaps.ActionEdit)
	record := func(verb, reasonKey string) functions.RegistryOption {
		return functions.WithLifecycle(functions.Lifecycle{Entity: "salesDelivery", Verb: verb, IDKey: "delivery_id", ReasonKey: reasonKey})
	}
	functions.RegisterTyped(registry, "getSalesOrderFulfilment", svc.GetSalesOrderFulfilment,
		functions.WithPermission("salesdelivery", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getSalesDeliveryParts", svc.GetSalesDeliveryParts,
		functions.WithPermission("salesdelivery", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "createSalesDelivery", svc.CreateSalesDelivery,
		functions.WithPermission("salesdelivery", plugincaps.ActionCreate), functions.WithBranchChoice(),
		functions.WithRecord("SalesOrder", "sales_order_id"))
	functions.RegisterTyped(registry, "updateSalesDelivery", svc.UpdateSalesDelivery, edit)
	functions.RegisterTyped(registry, "dispatchSalesDelivery", svc.DispatchSalesDelivery, edit, record("dispatch", ""))
	functions.RegisterTyped(registry, "confirmSalesDelivery", svc.ConfirmSalesDelivery, edit, record("confirm", ""))
	functions.RegisterTyped(registry, "cancelSalesDelivery", svc.CancelSalesDelivery, edit, record("cancel", "reason"))
}
