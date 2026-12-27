package erp

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// KnownEvents is the set of ERP event types a workflow may subscribe to. Each
// entry has a reviewed emit site (TestKnownEventsHaveReviewedEmitSites): a
// module publishes it explicitly, or an entity's CRUD service is configured
// to and a write path that reaches that service is on record. An event type
// that is only declared, or only configured on a service whose status no
// write moves through that service, is left out until a module publishes it:
// a workflow subscribed to it would never run.
var KnownEvents = map[string]bool{
	// Sales and returns
	string(events.SaleCreated):         true,
	string(events.SaleVoided):          true,
	string(events.SaleDiscountApplied): true,
	string(events.ReturnCompleted):     true,
	string(events.RmaSubmitted):        true,
	string(events.RmaApproved):         true,
	string(events.RmaRejected):         true,
	// Promotions
	string(events.PromotionLaunched):  true,
	string(events.PromotionPaused):    true,
	string(events.PromotionExpired):   true,
	string(events.PromotionCancelled): true,
	// Support cases and tickets
	string(events.SupportCaseCreated):     true,
	string(events.SupportCaseResolved):    true,
	string(events.SupportCaseClosed):      true,
	string(events.TicketCreated):          true,
	string(events.TicketResolved):         true,
	string(events.TicketClosed):           true,
	string(events.TicketSLABreached):      true,
	string(events.SupportCaseSLABreached): true,
	// Inventory
	string(events.StockUpdated):           true,
	string(events.StockAdjusted):          true,
	string(events.StockLow):               true,
	string(events.StockTransferShipped):   true,
	string(events.StockTransferReceived):  true,
	string(events.StockTransferCancelled): true,
	string(events.StockCountSubmitted):    true,
	string(events.StockCountApproved):     true,
	// Finance
	string(events.PaymentReceived):      true,
	string(events.PaymentSent):          true,
	string(events.BillIssued):           true,
	string(events.BillApproved):         true,
	string(events.BillPaid):             true,
	string(events.CreditNoteIssued):     true,
	string(events.AccountReconciled):    true,
	string(events.PaymentFailed):        true,
	string(events.PaymentRefunded):      true,
	string(events.InvoiceCreated):       true,
	string(events.InvoicePaid):          true,
	string(events.InvoiceOverdue):       true,
	string(events.InvoiceBecameOverdue): true,
	string(events.InvoiceVoided):        true,
	string(events.JournalCreated):       true,
	string(events.ExpenseRecorded):      true,
	string(events.ExpenseSubmitted):     true,
	string(events.ExpenseApproved):      true,
	string(events.ExpenseRejected):      true,
	string(events.BudgetWarning):        true,
	string(events.BudgetExceeded):       true,
	// Ledger
	string(events.JournalPosted):        true,
	string(events.JournalReversed):      true,
	string(events.FiscalPeriodClosed):   true,
	string(events.FiscalPeriodReopened): true,
	string(events.FiscalPeriodLocked):   true,
	string(events.BudgetApproved):       true,
	// Purchasing. order.created is published for purchase orders only; the
	// payload's entity_type names the kind of order.
	string(events.OrderCreated):            true,
	string(events.PurchaseOrderSubmitted):  true,
	string(events.PurchaseOrderApproved):   true,
	string(events.PurchaseOrderRejected):   true,
	string(events.PurchaseOrderSent):       true,
	string(events.PurchaseOrderReceived):   true,
	string(events.PurchaseOrderClosed):     true,
	string(events.PurchaseOrderCancelled):  true,
	string(events.GoodsReceiptPosted):      true,
	string(events.RFQCreated):              true,
	string(events.RFQSent):                 true,
	string(events.RFQAwarded):              true,
	string(events.RFQCancelled):            true,
	string(events.VendorQuotationReceived): true,
	// Sales documents
	string(events.QuotationSent):       true,
	string(events.QuotationAccepted):   true,
	string(events.QuotationRejected):   true,
	string(events.QuotationConverted):  true,
	string(events.QuotationExpired):    true,
	string(events.SalesOrderConfirmed): true,
	string(events.SalesOrderCancelled): true,
	// Approvals
	string(events.ApprovalRequested): true,
	string(events.ApprovalDecided):   true,
	string(events.ApprovalEscalated): true,
	string(events.ApprovalReminded):  true,
	// Customers and catalog
	string(events.CustomerCreated):             true,
	string(events.CustomerUpdated):             true,
	string(events.CustomerCreditLimitChanged):  true,
	string(events.CustomerCreditLimitExceeded): true,
	// Loyalty and gift cards
	string(events.LoyaltyTierChanged):  true,
	string(events.GiftCardIssued):      true,
	string(events.GiftCardRedeemed):    true,
	string(events.ProductCreated):      true,
	string(events.ProductUpdated):      true,
	string(events.ProductPriceChanged): true,
	// People
	string(events.UserCreated):          true,
	string(events.UserStatusChanged):    true,
	string(events.EmployeeHired):        true,
	string(events.EmployeeTerminated):   true,
	string(events.LeaveRequested):       true,
	string(events.LeaveApproved):        true,
	string(events.LeaveRejected):        true,
	string(events.LeaveCancelled):       true,
	string(events.PayrollRunCreated):    true,
	string(events.PayrollRunCalculated): true,
	string(events.PayrollRunSubmitted):  true,
	string(events.PayrollRunApproved):   true,
	string(events.PayrollRunPaid):       true,
	string(events.PayrollRunCancelled):  true,
	string(events.PayrollRunReversed):   true,
	string(events.PayslipFinalized):     true,
	string(events.PayslipPaid):          true,
	// POS and sessions
	string(events.POSessionOpened):           true,
	string(events.POSessionClosed):           true,
	string(events.POSessionForceClosed):      true,
	string(events.POSessionVarianceExceeded): true,
	string(events.POSCashAdjusted):           true,
	string(events.SessionOpened):             true,
	string(events.SessionClosed):             true,
	// Sign-in
	string(events.AuthLoginSucceeded): true,
	string(events.AuthLoginFailed):    true,
	string(events.AuthLogout):         true,
	string(events.AuthSessionTimeout): true,
	string(events.AuthRefreshReuse):   true,
	string(events.AuthMFARequired):    true,
	// Any record (the generic record events can be narrowed to one record
	// type and, for a status change, to the status it moved to)
	string(events.EntityCreated):       true,
	string(events.EntityUpdated):       true,
	string(events.EntityStatusChanged): true,
	string(events.EntityArchived):      true,
	string(events.EntityRestored):      true,
	string(events.EntityVoided):        true,
	string(events.EntityDeleted):       true,
	string(events.TransactionVoided):   true,
	// Tasks
	string(events.TaskCreated):   true,
	string(events.TaskCompleted): true,
	// Scheduled monitors
	string(events.TaskOverdue): true,
	// Company
	string(events.CompanyProvisioned): true,
	// Workflows: another workflow's run ended (the trigger depth guard caps
	// chains of runs starting runs)
	string(events.WorkflowRunCompleted): true,
	string(events.WorkflowRunFailed):    true,
}

// ResolveEventName maps a workflow node eventName to the canonical events.Type
// string. Returns empty when unknown.
func ResolveEventName(name string) string {
	name = strings.TrimSpace(name)
	if KnownEvents[name] {
		return name
	}
	return ""
}

// EventMatches returns true when the configured eventName matches the published event.
func EventMatches(configuredName string, published events.Type) bool {
	resolved := ResolveEventName(configuredName)
	return resolved != "" && resolved == string(published)
}
