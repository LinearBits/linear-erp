package types

import "strings"

// The record type an ERP event is about. It decides which record pages show a
// workflow that starts on the event and which record a run of it belongs to.
// The frontend reads the same table (domains/workflow/lib/workflowTriggerEntity.ts);
// TestEventEntityTypesMatchFrontend keeps the two in line.

// eventEntityTypes are the events whose record type their name does not tell.
var eventEntityTypes = map[string]string{
	// order.created is published for purchase orders only.
	"order.created":                 "PurchaseOrder",
	"stock.low":                     "Product",
	"stock.updated":                 "Product",
	"stock.adjusted":                "StockAdjustment",
	"pos.session.opened":            "CashierSession",
	"pos.session.closed":            "CashierSession",
	"pos.session.force_closed":      "CashierSession",
	"pos.session.variance_exceeded": "CashierSession",
	"pos.cash.adjusted":             "CashMovement",
	"account.reconciled":            "Account",
}

// eventPrefixEntityTypes map the first part of an event name to its record type.
var eventPrefixEntityTypes = map[string]string{
	"customer":         "Customer",
	"sale":             "Sale",
	"sales_order":      "SalesOrder",
	"quotation":        "Quotation",
	"invoice":          "Invoice",
	"bill":             "Invoice",
	"credit_note":      "Invoice",
	"payment":          "Payment",
	"expense":          "Expense",
	"product":          "Product",
	"employee":         "Employee",
	"leave":            "LeaveRequest",
	"payroll_run":      "PayrollRun",
	"payslip":          "Payslip",
	"purchase_order":   "PurchaseOrder",
	"rfq":              "RFQ",
	"rma":              "RmaRequest",
	"task":             "Task",
	"journal":          "JournalEntry",
	"fiscal_period":    "FiscalPeriod",
	"budget":           "Budget",
	"user":             "User",
	"stock_adjustment": "StockAdjustment",
	"stock_transfer":   "StockTransfer",
	"stock_count":      "StockCount",
	"goods_receipt":    "GoodsReceipt",
	"return":           "Return",
	"vendor":           "Vendor",
	"vendor_quotation": "VendorQuotation",
	"company":          "Company",
	"gift_card":        "GiftCard",
	"loyalty":          "LoyaltyAccount",
	"promotion":        "Promotion",
	"support_case":     "SupportCase",
	"ticket":           "Ticket",
}

// EventEntityType returns the record type an ERP event is about
// (customer.created → Customer), or "" for an event about no one kind of
// record and for a trigger that is not an event (manual, schedule).
func EventEntityType(event string) string {
	event = strings.ToLower(strings.TrimSpace(event))
	if !strings.Contains(event, ".") {
		return ""
	}
	if entityType, ok := eventEntityTypes[event]; ok {
		return entityType
	}
	prefix, _, _ := strings.Cut(event, ".")
	return eventPrefixEntityTypes[prefix]
}

// EntityEventMatch is how SQL tells whether a trigger event is about one
// record type: the event is one of Events, or its first part is one of
// Prefixes and it is not one of Excluded (events named in the exceptions
// table that are about another record type).
type EntityEventMatch struct {
	Events   []string
	Prefixes []string
	Excluded []string
}

// EntityEventMatchFor returns the event match of a record type. Every list is
// non-nil, so each binds as an array.
func EntityEventMatchFor(entityType string) EntityEventMatch {
	m := EntityEventMatch{Events: []string{}, Prefixes: []string{}, Excluded: []string{}}
	for event, t := range eventEntityTypes {
		if t == entityType {
			m.Events = append(m.Events, event)
		} else {
			m.Excluded = append(m.Excluded, event)
		}
	}
	for prefix, t := range eventPrefixEntityTypes {
		if t == entityType {
			m.Prefixes = append(m.Prefixes, prefix)
		}
	}
	return m
}
