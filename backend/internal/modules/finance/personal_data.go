package finance

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what invoices, payments and the ledger keep about the customer and the cashier. An invoice and its payment stay as they were issued until the time the law asks for is over.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "invoices", Of: pluginkit.PersonCustomer, Label: "Invoices",
		Document:      "invoice_date",
		Names:         []string{"customer_name"},
		Clear:         []string{"customer_email", "customer_phone"},
		ClearWithName: []string{"customer_address", "notes", "custom_fields"},
		Internal:      []string{"sales_rep_id"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.deleted_at IS NULL AND t.balance_due > 0 AND t.status IN ('sent', 'partially_paid', 'overdue')", Reason: "Invoices not paid yet: %d. Settle or cancel them first."},
		},
	},
	{
		Table: "einvoice_documents", Of: pluginkit.PersonCustomer, Label: "Electronic invoices",
		Document:      "document_date",
		ClearWithName: []string{"content"},
	},
	{
		Table: "payments", Of: pluginkit.PersonCustomer, Label: "Payments",
		Document:      "paid_at",
		Names:         []string{"customer_name"},
		ClearWithName: []string{"bank_account", "custom_fields"},
		Blockers: []pluginkit.PersonalBlocker{
			{
				Where: `t.deleted_at IS NULL AND t.payment_type = 'customer_deposit' AND t.status = 'completed' AND t.amount > (
					SELECT COALESCE(SUM(u.amount), 0) FROM deposit_uses u
					WHERE u.tenant_id = t.tenant_id AND u.company_id = t.company_id AND u.deposit_id = t.id AND u.voided_at IS NULL)`,
				Reason: "Deposits still held: %d. Use, refund or keep them first.",
			},
		},
	},
	{
		Table: "deposit_uses", Of: pluginkit.PersonCustomer, Label: "What became of deposits",
		Record: "Payment", RecordColumn: "deposit_id",
		// Money kept is never without a reason.
		Set: map[string]string{"reason": "CASE WHEN t.kind = 'kept' THEN 'This person was erased.' END"},
	},
	{
		Table: "transaction_ledgers", Of: pluginkit.PersonEmployee, Label: "Ledger lines from the till",
		OnlyNamed: true,
		Where:     "(t.cashier_id = $2 OR t.cashier_id = ANY ($3))",
		Names:     []string{"cashier_name"},
	},
	{
		Table: "collection_notices", Of: pluginkit.PersonCustomer, Label: "Payment reminders",
		Clear: []string{"to_email", "subject", "message"},
	},
}
