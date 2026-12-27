package approvalchain

import (
	"context"
	"strings"
)

// recordEntities are the types of the records a chain can route.
var recordEntities = map[string]string{
	RecordPurchaseOrder:       "PurchaseOrder",
	RecordExpense:             "Expense",
	RecordLeaveRequest:        "LeaveRequest",
	RecordPayrollRun:          "PayrollRun",
	RecordStockCount:          "StockCount",
	RecordStockAdjustment:     "StockAdjustment",
	RecordTimesheet:           "Timesheet",
	RecordSalesOrder:          "SalesOrder",
	RecordCustomerCreditLimit: "Customer",
	RecordJournalEntry:        "JournalEntry",
	RecordBudget:              "Budget",
	RecordSupplierBill:        "Invoice",
	RecordSupplierPayment:     "Payment",
	RecordCustomerRefund:      "Payment",
}

// EntityOf is the type of the records recordType stands for ("Invoice" for
// supplier_bill), "" for a name that is none of RecordTypes.
func EntityOf(recordType string) string {
	return recordEntities[strings.ToLower(strings.TrimSpace(recordType))]
}

type recordIDKey struct{}

// ForRecord says which record the approvers are looked for, so that what the
// company's approval rule decides is found in the history of that record. A
// caller that only wants to know whether approval is needed leaves it out.
func ForRecord(ctx context.Context, recordID string) context.Context {
	return context.WithValue(ctx, recordIDKey{}, strings.TrimSpace(recordID))
}

// RecordID is the record named by ForRecord, "" without one.
func RecordID(ctx context.Context) string {
	id, _ := ctx.Value(recordIDKey{}).(string)
	return id
}
