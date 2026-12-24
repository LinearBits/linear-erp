package sales

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what quotations, orders, sales and returns keep about the customer and the cashier.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "sales", Of: pluginkit.PersonCustomer, Label: "Sales",
		Names:    []string{"customer_name"},
		Clear:    []string{"notes"},
		Internal: []string{"cashier_name", "cashier_id", "sales_rep_id"},
	},
	{
		Table: "sales", Of: pluginkit.PersonEmployee, Label: "Sales the employee rang up",
		OnlyNamed: true,
		Where:     "(t.cashier_id = $2 OR t.cashier_id = ANY ($3))",
		Names:     []string{"cashier_name"},
	},
	{
		Table: "sales_orders", Of: pluginkit.PersonCustomer, Label: "Sales orders",
		Names:    []string{"customer_name"},
		Clear:    []string{"notes", "internal_notes", "custom_fields"},
		Internal: []string{"internal_notes", "sales_rep_id"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.deleted_at IS NULL AND t.status IN ('pending', 'pending_approval', 'confirmed', 'processing')", Reason: "Sales orders still open: %d. Finish or cancel them first."},
		},
	},
	{
		Table: "layaways", Of: pluginkit.PersonCustomer, Label: "Goods set aside",
		Record: "SalesOrder", RecordColumn: "sales_order_id",
		Clear: []string{"cancel_reason"},
	},
	{
		Table: "quotations", Of: pluginkit.PersonCustomer, Label: "Quotations",
		Names:    []string{"customer_name"},
		Clear:    []string{"notes", "custom_fields"},
		Internal: []string{"sales_rep_id"},
	},
	{
		Table: "returns", Of: pluginkit.PersonCustomer, Label: "Returns",
		Names:    []string{"customer_name"},
		Clear:    []string{"notes", "custom_fields"},
		Internal: []string{"cashier_name", "cashier_id"},
	},
	{
		Table: "returns", Of: pluginkit.PersonEmployee, Label: "Returns the employee took",
		OnlyNamed: true,
		Where:     "(t.cashier_id = $2 OR t.cashier_id = ANY ($3))",
		Names:     []string{"cashier_name"},
	},
	{
		Table: "receipts", Of: pluginkit.PersonCustomer, Label: "Receipts",
		Clear:    []string{"customer_email", "customer_phone"},
		Internal: []string{"printed_by", "reprint_authorized_by", "reprint_reason"},
	},
	{
		Table: "parked_orders", Of: pluginkit.PersonCustomer, Label: "Saved carts",
		Where: "t.customer ->> 'id' = $2",
		Names: []string{"name"},
		Clear: []string{"customer", "notes"},
	},
	{
		Table: "sales_deliveries", Of: pluginkit.PersonCustomer, Label: "Deliveries",
		Names: []string{"customer_name"},
		Clear: []string{"ship_to", "notes", "received_by", "cancel_reason", "custom_fields"},
	},
	{
		Table: "invoice_emails", Of: pluginkit.PersonCustomer, Label: "Invoices sent by email",
		Record: "Invoice", RecordColumn: "invoice_id",
		Set: map[string]string{"sent_to": "CASE WHEN t.state = 'sent' THEN '' END"},
	},
	{
		Table: "document_share_links", Of: pluginkit.PersonCustomer, Label: "Links to documents",
		Names:    []string{"decided_name"},
		Clear:    []string{"decided_ip", "decision_note"},
		Set:      map[string]string{"sent_to": "''", "revoked_at": "COALESCE(t.revoked_at, now())"},
		Internal: []string{"token_hash", "revoked_by_id"},
	},
	{
		Table: "document_share_opens", Of: pluginkit.PersonCustomer, Label: "Who opened links to documents",
		Where: "t.link_id IN (SELECT l.id FROM document_share_links l WHERE l.tenant_id = t.tenant_id AND l.customer_id = $2)",
		Clear: []string{"ip_address", "device"},
	},
	{
		Table: "recurring_invoices", Of: pluginkit.PersonCustomer, Label: "Recurring invoices",
		Names:    []string{"customer_name", "name"},
		Clear:    []string{"notes", "reference"},
		Set:      map[string]string{"auto_email": "false"},
		Internal: []string{"sales_rep_id"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.deleted_at IS NULL AND t.status IN ('active', 'paused')", Reason: "Recurring invoices still running: %d. End them first."},
		},
	},
}
