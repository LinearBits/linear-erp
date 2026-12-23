package entitypolicy

import (
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// protectedFieldRule lists fields a generic (non-domain) update may not
// change. When unlessStatus is non-empty the fields stay editable while the
// stored status is one of those values (e.g. a draft invoice).
type protectedFieldRule struct {
	fields       []string
	unlessStatus map[string]struct{}
	createStrip  bool // also strip the fields from generic creates
}

var protectedFieldRules = map[string][]protectedFieldRule{
	// Balances move only through the loyalty / gift-card services. A
	// customer's receivable is recomputed by finance from their open invoices,
	// credit notes and payments, and store credit moves only through the
	// customers store-credit service. The points fields are the read copy of the
	// customer's loyalty account, written by the loyalty module.
	"customer": {{
		fields:      []string{"account_balance", "store_credit_balance", "loyalty_points", "total_points_earned", "total_points_redeemed"},
		createStrip: true,
	}},
	"loyaltyaccount": {{fields: []string{"total_points", "total_earned", "total_redeemed"}, createStrip: true}},
	"giftcard":       {{fields: []string{"current_balance", "balance", "initial_balance"}}},
	// The payable balance is recomputed by finance from the supplier's open
	// bills, credit notes and payments; a direct write would misstate it.
	"vendor": {{fields: []string{"current_balance"}, createStrip: true}},
	"payment": {
		{
			fields:       []string{"amount", "currency", "payment_method", "reference_id", "reference_type", "direction", "paid_at", "customer_id", "supplier_id"},
			unlessStatus: statusSet("pending", "draft"),
		},
		// The rate a payment was posted at is recorded by the posting.
		{fields: []string{"exchange_rate"}, createStrip: true},
	},
	// A purchase order's goods are valued at receipt in base currency at its
	// currency's rate (recorded in exchange_rate by the receipt).
	"purchaseorder": {
		{
			fields:       []string{"currency"},
			unlessStatus: statusSet("draft", "submitted", "pending", "pending_approval", "approved", "sent", "rejected", "cancelled"),
		},
		{fields: []string{"exchange_rate"}, createStrip: true},
	},
	// A closed or locked period's dates bound what may still be posted.
	"fiscalperiod": {
		{fields: []string{"start_date", "end_date", "fiscal_year", "company_id"}, unlessStatus: statusSet("open")},
		{fields: []string{"closed_at", "closed_by"}, createStrip: true},
	},
	"invoice": {
		// The server prices an invoice from its lines (subtotal, tax, total),
		// numbers it when it is issued, records the rate it was posted at, and
		// payments set what is paid; a sale's invoice is written by the sale,
		// and an opening one by postOpeningBalances.
		{fields: []string{"subtotal", "tax", "total", "amount_paid", "balance_due", "payment_status", "paid_at",
			"invoice_number", "sale_id", "exchange_rate", "voided_at", "voided_by_id", "void_reason", "voided",
			"is_opening", "opening_balance_id"}, createStrip: true},
		// An issued invoice is journaled: what it posted (lines, party, kind,
		// date) changes only by cancelling it or issuing a credit note.
		{fields: []string{"discount", "items", "currency", "invoice_type", "invoice_date", "customer_id", "supplier_id", "warehouse_id"},
			unlessStatus: statusSet("draft")},
	},
	"commissionentry": {{fields: []string{"commission_amount"}, unlessStatus: statusSet("pending")}},
	"timesheet":       {{fields: []string{"rejection_reason", "reopened_at", "reopened_by_id", "reopen_reason"}, createStrip: true}},
	// The attendance write itself finds the locked timesheet of the day.
	"attendance": {{fields: []string{"timesheet_locked_id"}, createStrip: true}},
	// Attendance sync writes attendance entries; payroll records the run that
	// paid an entry.
	"timesheetentry": {{fields: []string{"source", "paid_in_run_id"}, createStrip: true}},
	// Payroll records who approved a pay item, the payslip it is on and the
	// record it came from.
	"payrollpayitem": {{
		fields: []string{"approved_by", "approved_at", "paid_in_run_id", "payslip_id", "source_type", "source_id", "source_line",
			"split_from_id", "correction_date", "correction_hours", "created_by_id"},
		createStrip: true,
	}},
	// Payroll keeps what is owed on a loan and how it was decided and paid out.
	"employeeloan": {{
		fields: []string{"outstanding", "approved_by", "approved_at", "decision_note", "paid_out_on", "payment_account_id", "payment_method",
			"payment_reference", "journal_id", "created_by_id"},
		createStrip: true,
	}},
	// Written only by approveExpense / rejectExpense / reimburseExpense. What
	// the approver saw and the ledger booked (the amount and the tax in it, who
	// is reimbursed, the supplier, the category that picks the expense account,
	// the day, and the payload that records a till payout) changes only on a
	// draft or a rejected expense.
	"expense": {
		{fields: []string{"approved_by", "rejection_reason", "paid_at", "reimbursed_by_id"}, createStrip: true},
		{fields: []string{"amount", "tax_amount", "supplier_id", "supplier_name", "paid_by", "category", "expense_date", "raw_payload"}, unlessStatus: statusSet("draft", "rejected")},
	},
	// Approved/locked budget lines and activated depreciation schedules are
	// fixed; a draft is the only editable state. (Depreciation entries are
	// read-only: postDepreciationEntry writes them with their journal.)
	"budgetline": {{
		fields:       []string{"amount", "currency", "period_start", "period_end", "account_id", "budget_id"},
		unlessStatus: statusSet("draft"),
	}},
	"depreciationschedule": {{
		fields:       []string{"asset_id", "method", "useful_life_months", "salvage_value", "start_date", "currency"},
		unlessStatus: statusSet("draft"),
	}},
	// acquireAsset capitalises an asset at its cost and date, depreciation
	// posts its book value and disposeAsset takes it off the books: once
	// capitalised, what was journaled is fixed.
	"fixedasset": {
		{fields: []string{"current_value", "acquired_at", "disposed_at", "disposal_proceeds", "dispose_reason", "source_invoice_id", "source_invoice_line"}, createStrip: true},
		{fields: []string{"purchase_cost", "purchase_date"}, unlessStatus: statusSet("draft", "pending")},
	},
	// Usage counters move only through the sale claim / coupon redemption / void
	// paths; a direct write would reset a limited-use promotion or coupon.
	"promotion": {{fields: []string{"current_uses"}, createStrip: true}},
	// Who approved a stock count, and when, is recorded by approveStockCount
	// with the variance journal.
	"stockcount": {{fields: []string{"approved_by", "approved_at", "completed_at", "part"}, createStrip: true}},
	// Which document's returned goods an adjustment took out of stock.
	"stockadjustment": {{fields: []string{"source_type", "source_id"}, createStrip: true}},
	"coupon":          {{fields: []string{"current_uses"}, createStrip: true}},
	// Only a platform connector may report sync health; none exists yet.
	// The billing schedule is set before activation; afterwards only the
	// lifecycle functions and the renewal job move it.
	"customersubscription": {
		{fields: []string{"customer_id", "billing_cycle", "currency", "next_billing_date"}, unlessStatus: statusSet("pending")},
		{
			fields:      []string{"current_period_start", "current_period_end", "last_invoice_id", "started_at", "cancelled_at", "cancel_reason"},
			createStrip: true,
		},
	},
}

// StripProtectedCreateFields removes balance fields a generic create may not
// seed (they start at zero and move only through their domain services).
func StripProtectedCreateFields(entity string, payload map[string]any) {
	for _, rule := range protectedFieldRules[NormalizeEntity(entity)] {
		if !rule.createStrip {
			continue
		}
		for _, f := range rule.fields {
			delete(payload, f)
		}
	}
}

// CheckProtectedFieldChange rejects a generic update that changes a protected
// money/balance field. Unchanged values (forms echo the whole record) pass.
func CheckProtectedFieldChange(entity string, existing, patch map[string]any) error {
	rules := protectedFieldRules[NormalizeEntity(entity)]
	if len(rules) == 0 || patch == nil {
		return nil
	}
	status := ""
	if existing != nil {
		status = strings.ToLower(strings.TrimSpace(asString(existing["status"])))
	}
	for _, rule := range rules {
		if _, editable := rule.unlessStatus[status]; editable {
			continue
		}
		for _, f := range rule.fields {
			next, present := patch[f]
			if !present {
				continue
			}
			var current any
			if existing != nil {
				current = existing[f]
			}
			if sameFieldValue(current, next) {
				continue
			}
			return apperr.Forbidden(f + " cannot be changed by a direct update")
		}
	}
	return nil
}

// ChangedFields lists the fields of fields whose value in patch differs from
// existing (same comparison as the protected-field check, see sameFieldValue).
// Fields absent from patch are unchanged.
func ChangedFields(existing, patch map[string]any, fields []string) []string {
	var out []string
	for _, f := range fields {
		next, present := patch[f]
		if !present {
			continue
		}
		var current any
		if existing != nil {
			current = existing[f]
		}
		if !sameFieldValue(current, next) {
			out = append(out, f)
		}
	}
	return out
}
