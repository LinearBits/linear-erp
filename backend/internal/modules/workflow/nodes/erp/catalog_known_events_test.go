package erp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// The count is pinned so a change to the catalog is a deliberate one: the
// studio offers the same list (ERP_EVENTS in studio/nodes/erp-catalog.ts,
// held to this catalog through the backend-studio-contract.json fixture that
// TestStudioContractFixture writes), with a label, a sentence and a sample
// trigger event for each entry.
func TestKnownEventsCountBaseline(t *testing.T) {
	const expected = 133
	if len(KnownEvents) != expected {
		t.Fatalf("KnownEvents count = %d, want %d (regenerate the studio contract fixture and add the studio label, sentence and sample)", len(KnownEvents), expected)
	}
}

func TestResolveEventName_MonitorEvents(t *testing.T) {
	for _, name := range []string{"invoice.overdue", "task.overdue", "budget.warning", "budget.exceeded", "auth.mfa.required"} {
		if got := ResolveEventName(name); got != name {
			t.Fatalf("ResolveEventName(%q) = %q", name, got)
		}
	}
}

// platformEvents are published but are platform plumbing, not something a
// business workflow starts on; they are left out of the catalog on purpose.
// Every other declared event is offered (TestEveryDeclaredEventIsOffered): an
// event nothing publishes is deleted, not declared.
var platformEvents = map[events.Type]bool{
	// A token refresh happens every few minutes for every signed-in user.
	events.AuthRefreshSucceeded: true,
	// Scheduling uses this correction to reconcile shifts after the original departure.
	events.EmployeeTerminationDateChanged: true,
	// Canvas plugin registration is operator tooling.
	events.PluginRegistered: true, events.PluginEnabled: true, events.PluginDisabled: true, events.PluginDeleted: true,
}

func TestKnownEventsLeaveOutPlatformEvents(t *testing.T) {
	for eventType := range platformEvents {
		if KnownEvents[string(eventType)] || EventMatches(string(eventType), eventType) {
			t.Fatalf("%s is platform plumbing and must not be a trigger", eventType)
		}
	}
	for _, eventType := range []events.Type{
		events.ReturnCompleted, events.RmaSubmitted, events.RmaApproved, events.RmaRejected, events.EntityVoided,
		events.PurchaseOrderApproved, events.InvoiceVoided, events.PayslipPaid, events.TaskCompleted,
		events.RFQCreated, events.RFQSent, events.RFQAwarded, events.RFQCancelled, events.VendorQuotationReceived,
		events.ApprovalReminded, events.CompanyProvisioned, events.WorkflowRunCompleted, events.WorkflowRunFailed,
	} {
		if !EventMatches(string(eventType), eventType) {
			t.Fatalf("%s is published and must be available as a trigger", eventType)
		}
	}
}

// Nothing declared is dead: every event constant is offered as a trigger or
// named in platformEvents with the reason it is not.
func TestEveryDeclaredEventIsOffered(t *testing.T) {
	internalDir, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for name, constant := range eventConstants(t, internalDir) {
		if !KnownEvents[name] && !platformEvents[events.Type(name)] {
			t.Errorf("events.%s (%s) is declared but neither offered as a trigger nor listed as a platform event: publish and offer it, or delete it", constant, name)
		}
	}
}

// emitSite is where a catalog event leaves the ERP, as found by review.
type emitSite struct {
	// file, relative to backend/internal, references the event constant.
	file string
	// reach is set when file only configures the event on an entity's CRUD
	// service (EventCreated, EventUpdated, StatusEvents). Such an event fires
	// only when a write goes through that service, and a lifecycle action
	// that persists through the raw CRUD port bypasses it; reach names the
	// write path that was checked to go through the service. It is empty
	// when file publishes the event itself.
	reach string
}

// Files that emit several catalog events.
const (
	authPublisher     = "modules/auth/authevents/publisher.go"
	crudLifecycle     = "platform/crud/service_mutations_lifecycle.go"
	erpMonitors       = "platform/jobs/erp_monitors.go"
	expenseApproval   = "modules/finance/service/expense_approval.go"
	financeServices   = "modules/finance/service/service_impl.go"
	budgetCheck       = "modules/budgeting/service/budget_check.go"
	fiscalPeriods     = "modules/finance/service/fiscal_period.go"
	payrollRunApprove = "modules/payroll/service/run_port_approve.go"
	payrollRunPay     = "modules/payroll/service/run_port_pay.go"
	payrollCalc       = "modules/payroll/service/calc_run.go"
	customerService   = "modules/customers/service/service_impl.go"
	catalogService    = "modules/catalog/service/service_impl.go"
	employeeService   = "modules/hr/service/service.go"
	rmaModule         = "modules/rma/module.go"
	promotionsService = "modules/promotions/service/service.go"
	supportModule     = "modules/support/module.go"
	ticketsModule     = "modules/tickets/module.go"
	crudRecords       = "platform/crud/record_events.go"
	purchaseOrders    = "modules/purchasing/service/service.go"
	rfqServices       = "modules/purchasing/service/rfq.go"
	runEvents         = "modules/workflow/service/workflow/run_events.go"
	leaveService      = "modules/hr/service/service.go"
	salesDocuments    = "modules/sales/service/sales_documents.go"
	inventoryCRUD     = "modules/inventory/service/service_impl.go"
	approvalEvents    = "platform/approvalchain/events.go"
	taskService       = "modules/collaboration/service/task_guard.go"
)

// Reviewed write paths shared by several configured events.
const (
	entityAPICreates = "a record created through the entity API is created by this service"
	entityAPIUpdates = "a record edited through the entity API is updated by this service"
	rmaActions       = "submitRmaRequest, approveRmaRequest and rejectRmaRequest persist through the RmaRequest service (rma/service/functions.go passes no CRUD port)"
	poActions        = "approvePurchaseOrder and the approval chain outcomes run crud.ApplyEntityActionLocked with the raw CRUD port, which publishes the status move through this service (crud.PublishStatusChange)"
	rfqStatus        = "an RFQ's status moves through the entity API (the RFQ page sends or cancels it) and is updated by this service"
	leaveDecisions   = "ApproveLeaveRequest, RejectLeaveRequest and CancelLeaveRequest update the row through the LeaveRequest service (hr/service/service_leave.go s.leaveRequests.Update)"
	quotationStatus  = "a quotation's status moves through the entity API (the record page, erp-record-action) and is updated by this service"
	transferActions  = "shipStockTransfer, receiveStockTransfer and cancelStockTransfer publish their status move with crud.PublishStatusChange (inventory/service/stock_transfer_actions.go setStockTransferStatus)"
)

// knownEventEmitSites holds one reviewed emit site per catalog event. Adding
// an event to KnownEvents means adding its emit site here, and for an event a
// CRUD service is merely configured with, the write path that reaches it.
var knownEventEmitSites = map[events.Type]emitSite{
	events.SaleCreated:            {file: "modules/sales/service/service_sale_core.go"},
	events.SaleVoided:             {file: "modules/sales/service/service_impl_void.go"},
	events.SaleDiscountApplied:    {file: "modules/sales/service/service_sale_core.go"},
	events.ReturnCompleted:        {file: "modules/sales/service/service_return_process_replay.go"},
	events.RmaSubmitted:           {file: rmaModule, reach: rmaActions},
	events.RmaApproved:            {file: rmaModule, reach: rmaActions},
	events.RmaRejected:            {file: rmaModule, reach: rmaActions},
	events.PromotionLaunched:      {file: promotionsService, reach: "promotion status transitions to active update the row through the Promotion CRUD service"},
	events.PromotionPaused:        {file: promotionsService, reach: "promotion status transitions to paused update the row through the Promotion CRUD service"},
	events.PromotionExpired:       {file: promotionsService, reach: "promotion status transitions to expired update the row through the Promotion CRUD service"},
	events.PromotionCancelled:     {file: promotionsService, reach: "promotion status transitions to cancelled update the row through the Promotion CRUD service"},
	events.SupportCaseCreated:     {file: supportModule, reach: entityAPICreates},
	events.SupportCaseResolved:    {file: supportModule, reach: "support case status transitions to resolved update the row through the SupportCase CRUD service"},
	events.SupportCaseClosed:      {file: supportModule, reach: "support case status transitions to closed update the row through the SupportCase CRUD service"},
	events.TicketCreated:          {file: ticketsModule, reach: entityAPICreates},
	events.TicketResolved:         {file: ticketsModule, reach: "ticket status transitions to resolved update the row through the Ticket CRUD service"},
	events.TicketClosed:           {file: ticketsModule, reach: "ticket status transitions to closed update the row through the Ticket CRUD service"},
	events.TicketSLABreached:      {file: "platform/jobs/erp_monitors_sla.go"},
	events.SupportCaseSLABreached: {file: "platform/jobs/erp_monitors_sla.go"},

	events.StockUpdated:           {file: "modules/inventory/service/service_stock_core_atomic.go"},
	events.StockAdjusted:          {file: "modules/inventory/service/stock_adjustment_approval.go"},
	events.StockLow:               {file: "modules/inventory/service/stock_low_events.go"},
	events.StockTransferShipped:   {file: inventoryCRUD, reach: transferActions},
	events.StockTransferReceived:  {file: inventoryCRUD, reach: transferActions},
	events.StockTransferCancelled: {file: inventoryCRUD, reach: transferActions},
	events.StockCountSubmitted:    {file: "modules/inventory/service/stock_count_approval.go"},
	events.StockCountApproved:     {file: "modules/inventory/service/service_stockcount_lifecycle.go"},

	events.PaymentReceived:   {file: "modules/finance/service/service_impl_accounting_payment.go"},
	events.PaymentSent:       {file: "modules/finance/service/service_impl_accounting_payment.go"},
	events.BillIssued:        {file: "modules/finance/service/invoice_bill_approval.go"},
	events.BillApproved:      {file: "modules/finance/service/invoice_bill_approval.go"},
	events.BillPaid:          {file: "modules/finance/service/invoice_bill_approval.go"},
	events.CreditNoteIssued:  {file: "modules/finance/service/invoice_bill_approval.go"},
	events.AccountReconciled: {file: "modules/finance/service/bank_match.go"},
	events.PaymentFailed: {
		file:  financeServices,
		reach: "an edit of an unposted payment through the entity API may set status failed (entitypolicy payment rule) and is updated by this service",
	},
	events.PaymentRefunded: {
		file:  financeServices,
		reach: "an edit of an unposted payment through the entity API may set status refunded (entitypolicy payment rule) and is updated by this service",
	},
	events.InvoiceCreated:       {file: "modules/finance/service/invoice_bill_approval.go"},
	events.InvoicePaid:          {file: "modules/finance/service/invoice_bill_approval.go"},
	events.InvoiceOverdue:       {file: erpMonitors},
	events.InvoiceBecameOverdue: {file: erpMonitors},
	events.InvoiceVoided: {
		file:  financeServices,
		reach: "the sale void voids the sale's invoices through the raw port and publishes the status move with crud.PublishStatusChange (sales/service/service_impl_void.go voidSaleInvoices)",
	},
	events.JournalCreated:       {file: financeServices, reach: entityAPICreates},
	events.ExpenseSubmitted:     {file: expenseApproval},
	events.ExpenseApproved:      {file: "modules/finance/service/expense_approval_decisions.go"},
	events.ExpenseRecorded:      {file: "modules/finance/service/expense_paid.go"},
	events.ExpenseRejected:      {file: "modules/finance/service/expense_approval_decisions.go"},
	events.BudgetWarning:        {file: budgetCheck},
	events.BudgetExceeded:       {file: budgetCheck},
	events.JournalPosted:        {file: "modules/finance/service/journal_reverse.go"},
	events.JournalReversed:      {file: "modules/finance/service/journal_reverse.go"},
	events.FiscalPeriodClosed:   {file: fiscalPeriods},
	events.FiscalPeriodReopened: {file: fiscalPeriods},
	events.FiscalPeriodLocked:   {file: fiscalPeriods},
	events.BudgetApproved:       {file: "modules/budgeting/service/budget_approval.go"},

	events.OrderCreated:           {file: purchaseOrders, reach: entityAPICreates},
	events.PurchaseOrderSubmitted: {file: purchaseOrders, reach: poActions},
	events.PurchaseOrderApproved:  {file: purchaseOrders, reach: poActions},
	events.PurchaseOrderRejected:  {file: purchaseOrders, reach: poActions},
	events.PurchaseOrderSent:      {file: purchaseOrders, reach: poActions},
	events.PurchaseOrderClosed:    {file: purchaseOrders, reach: poActions},
	events.PurchaseOrderCancelled: {file: purchaseOrders, reach: poActions},
	events.PurchaseOrderReceived: {
		file:  purchaseOrders,
		reach: "receivePurchaseOrder publishes the order's status move with crud.PublishStatusChange (receiving/receipt_events.go)",
	},
	events.GoodsReceiptPosted: {
		file:  inventoryCRUD,
		reach: "receivePurchaseOrder and quickReceive publish each posted receipt with crud.PublishCreated (receiving/receipt_events.go)",
	},
	events.RFQCreated:   {file: rfqServices, reach: entityAPICreates},
	events.RFQSent:      {file: rfqServices, reach: rfqStatus},
	events.RFQCancelled: {file: rfqServices, reach: rfqStatus},
	events.RFQAwarded: {
		file:  rfqServices,
		reach: "AwardRFQ persists the award through the raw CRUD port and publishes the status move with crud.PublishStatusChange (purchasing/service/rfq_award.go)",
	},
	events.VendorQuotationReceived: {
		file:  rfqServices,
		reach: "a quotation logged through the entity API (the RFQ page) is created by this service",
	},

	events.QuotationSent:       {file: salesDocuments, reach: quotationStatus},
	events.QuotationAccepted:   {file: salesDocuments, reach: quotationStatus},
	events.QuotationRejected:   {file: salesDocuments, reach: quotationStatus},
	events.QuotationConverted:  {file: salesDocuments, reach: "convertQuotation publishes the status move with crud.PublishStatusChange"},
	events.QuotationExpired:    {file: salesDocuments, reach: "the quotation-expiry job publishes the status move with crud.PublishStatusChange"},
	events.SalesOrderConfirmed: {file: salesDocuments, reach: quotationStatus},
	events.SalesOrderCancelled: {file: salesDocuments, reach: quotationStatus},

	events.ApprovalRequested: {file: approvalEvents},
	events.ApprovalDecided:   {file: approvalEvents},
	events.ApprovalEscalated: {file: approvalEvents},
	events.ApprovalReminded:  {file: "platform/approvalchain/reminders.go"},

	events.CustomerCreated:             {file: customerService, reach: entityAPICreates},
	events.CustomerUpdated:             {file: customerService, reach: entityAPIUpdates},
	events.CustomerCreditLimitChanged:  {file: "modules/customers/service/credit_terms.go"},
	events.CustomerCreditLimitExceeded: {file: "modules/finance/service/allocation_customer.go"},
	events.LoyaltyTierChanged:          {file: "modules/loyalty/service/service.go"},
	events.GiftCardIssued:              {file: "modules/giftcards/service/service_issue.go"},
	events.GiftCardRedeemed:            {file: "modules/giftcards/service/service_charge.go"},
	events.ProductCreated:              {file: catalogService, reach: entityAPICreates},
	events.ProductUpdated:              {file: catalogService, reach: entityAPIUpdates},
	events.ProductPriceChanged:         {file: "modules/catalog/service/price_history.go"},

	events.UserCreated:       {file: "modules/auth/users/create.go"},
	events.UserStatusChanged: {file: "modules/auth/users/announce.go"},
	events.EmployeeHired:     {file: employeeService, reach: entityAPICreates},
	events.EmployeeTerminated: {
		file:  employeeService,
		reach: "an employee edit through the entity API may set employment_status terminated or resigned and is updated by this service",
	},
	events.LeaveRequested:       {file: leaveService, reach: "SubmitLeaveRequest creates the row through the LeaveRequest service (hr/service/service_leave.go s.leaveRequests.Create)"},
	events.LeaveApproved:        {file: leaveService, reach: leaveDecisions},
	events.LeaveRejected:        {file: leaveService, reach: leaveDecisions},
	events.LeaveCancelled:       {file: leaveService, reach: leaveDecisions},
	events.PayrollRunCreated:    {file: payrollCalc},
	events.PayrollRunCalculated: {file: "modules/payroll/service/calc_run_execute.go"},
	events.PayrollRunSubmitted:  {file: "modules/payroll/service/run_approval.go"},
	events.PayrollRunApproved:   {file: payrollRunApprove},
	events.PayrollRunPaid:       {file: payrollRunPay},
	events.PayrollRunCancelled:  {file: "modules/payroll/service/run_port_cancel.go"},
	events.PayrollRunReversed:   {file: "modules/payroll/service/reverse.go"},
	events.PayslipFinalized:     {file: payrollRunApprove},
	events.PayslipPaid:          {file: payrollRunPay},

	events.POSessionOpened:           {file: "modules/pos/service/session_operations.go"},
	events.POSessionClosed:           {file: "modules/pos/service/session_close.go"},
	events.POSessionForceClosed:      {file: "modules/pos/service/session_close_effects.go"},
	events.POSessionVarianceExceeded: {file: "modules/pos/service/session_close_effects.go"},
	events.POSCashAdjusted:           {file: "modules/pos/service/service_register.go"},
	events.SessionOpened:             {file: authPublisher},
	events.SessionClosed:             {file: authPublisher},

	events.AuthLoginSucceeded: {file: authPublisher},
	events.AuthLoginFailed:    {file: authPublisher},
	events.AuthLogout:         {file: "modules/auth/session/logout.go"},
	events.AuthSessionTimeout: {file: "platform/jobs/cleanup_sessions.go"},
	events.AuthRefreshReuse:   {file: authPublisher},
	events.AuthMFARequired:    {file: authPublisher},

	events.EntityCreated:       {file: crudRecords},
	events.EntityUpdated:       {file: crudRecords},
	events.EntityStatusChanged: {file: crudRecords},
	events.EntityDeleted:       {file: crudRecords},
	events.EntityArchived:      {file: crudLifecycle},
	events.EntityRestored:      {file: crudLifecycle},
	events.EntityVoided:        {file: crudLifecycle},
	events.TransactionVoided:   {file: crudLifecycle},

	events.TaskCreated:   {file: taskService, reach: entityAPICreates},
	events.TaskCompleted: {file: taskService, reach: "a task is completed through the entity API (the task list, erp-record-action complete) and updated by this service"},
	events.TaskOverdue:   {file: erpMonitors},

	events.CompanyProvisioned: {file: "modules/system/service/service_company_provision.go"},

	// The workflow module publishes nothing about ERP records; its own run
	// events are the one exception.
	events.WorkflowRunCompleted: {file: runEvents},
	events.WorkflowRunFailed:    {file: runEvents},
}

// TestKnownEventsHaveReviewedEmitSites holds the catalog to the ERP source.
// Every catalog event has an emit site on record, the recorded file still
// references the event, and the record says truthfully whether that file
// publishes the event or only configures it on a CRUD service. For a
// configured event the test cannot prove a write reaches the service: it
// demands the reviewed write path instead, so such an event cannot enter the
// catalog on the strength of a config entry alone.
func TestKnownEventsHaveReviewedEmitSites(t *testing.T) {
	// nodes/erp → workflow → modules → backend/internal
	internalDir, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	constants := eventConstants(t, internalDir)

	for name := range KnownEvents {
		if _, ok := knownEventEmitSites[events.Type(name)]; !ok {
			t.Errorf("%s is offered as a trigger but has no reviewed emit site", name)
		}
	}
	for eventType, site := range knownEventEmitSites {
		name := string(eventType)
		if !KnownEvents[name] {
			t.Errorf("%s has an emit site on record but is not in the catalog", name)
			continue
		}
		constant, ok := constants[name]
		if !ok {
			t.Errorf("%s is not declared in domain/events", name)
			continue
		}
		if (strings.HasPrefix(site.file, "modules/workflow/") && site.file != runEvents) || strings.HasSuffix(site.file, "_test.go") {
			t.Errorf("%s: %s cannot be an emit site", name, site.file)
			continue
		}
		source, err := os.ReadFile(filepath.Join(internalDir, filepath.FromSlash(site.file)))
		if err != nil {
			t.Errorf("%s: the recorded emit site cannot be read: %v", name, err)
			continue
		}
		published, configured := eventReferences(string(source), "events."+constant)
		switch {
		case !published && !configured:
			t.Errorf("%s: %s no longer publishes or configures events.%s", name, site.file, constant)
		case published && site.reach != "":
			t.Errorf("%s: %s publishes the event itself; drop the reach note", name, site.file)
		case !published && site.reach == "":
			t.Errorf("%s: %s only configures the event on a CRUD service; record the write path that reaches that service", name, site.file)
		}
	}
}

// eventConstants maps each declared event name to its Go constant.
func eventConstants(t *testing.T, internalDir string) map[string]string {
	t.Helper()
	declarations, err := os.ReadFile(filepath.Join(internalDir, "domain", "events", "events.go"))
	if err != nil {
		t.Fatalf("the event declarations must be readable from the package directory: %v", err)
	}
	constants := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^\s*(\w+)\s+Type\s*=\s*"([^"]+)"`).FindAllStringSubmatch(string(declarations), -1) {
		constants[match[2]] = match[1]
	}
	return constants
}

// eventReferences reports how source uses an event constant: published when a
// line passes it to code (a publish call, an event literal), configured when
// a line sets it as a CRUD service's created, updated, deleted or status
// event. Comments and subscriptions are neither.
func eventReferences(source, reference string) (published, configured bool) {
	constant := regexp.QuoteMeta(reference) + `\b`
	mention := regexp.MustCompile(constant)
	config := regexp.MustCompile(`(Event(Created|Updated|Deleted)\s*[:=]|"[^"]*":)\s*` + constant)
	subscription := regexp.MustCompile(`Subscribe\(|^\s*case\b`)
	for _, line := range strings.Split(source, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "//") || !mention.MatchString(line) {
			continue
		}
		switch {
		case config.MatchString(line):
			configured = true
		case !subscription.MatchString(line):
			published = true
		}
	}
	return published, configured
}

func TestEventReferencesTellPublishingFromConfiguration(t *testing.T) {
	cases := []struct {
		name                  string
		source                string
		published, configured bool
	}{
		{"publish call", "\ts.PublishEventTx(txCtx, events.SaleVoided, tenantID, companyID, id, nil)", true, false},
		{"event literal", "\t\tType:      events.SaleVoided,", true, false},
		{"status event", "\t\t\"voided\":   events.SaleVoided,", false, true},
		{"created event field", "\t\tEventCreated:   events.SaleVoided,", false, true},
		{"created event assignment", "\tcfg.EventCreated = events.SaleVoided", false, true},
		{"comment", "\t// Fire events.SaleVoided when a sale is voided.", false, false},
		{"subscription", "\tbus.Subscribe(events.SaleVoided, \"commissions.void\", handler)", false, false},
		{"switch case", "\tcase events.SaleVoided:", false, false},
		{"longer constant", "\tpublish(events.SaleVoidedTwice)", false, false},
	}
	for _, tc := range cases {
		published, configured := eventReferences(tc.source, "events.SaleVoided")
		if published != tc.published || configured != tc.configured {
			t.Errorf("%s: published %v configured %v, want %v %v", tc.name, published, configured, tc.published, tc.configured)
		}
	}
}
