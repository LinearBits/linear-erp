package sales

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are what a customer bought, ordered and gave back. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "sales", Label: "Sales"},
	{Table: "sales_orders", Label: "Sales orders"},
	{Table: "quotations", Label: "Quotations"},
	{Table: "returns", Label: "Returns"},
	{Table: "receipts", Label: "Receipts"},
	{Table: "sales_deliveries", Label: "Deliveries"},
	{Table: "recurring_invoices", Label: "Recurring invoices"},
	{Table: "coupon_redemptions"},
	{
		// A statement's link names the customer twice.
		Table: "document_share_links",
		Where: "t.customer_id = @joined",
		Set:   "customer_id = @keep, entity_id = CASE WHEN t.document = 'statement' THEN @keep ELSE t.entity_id END",
	},
	{Table: "sale_promotion_claims"},
	{
		Table: "parked_orders", Label: "Saved carts",
		Where: "t.customer ->> 'id' = @joined",
		Set:   "customer = jsonb_set(t.customer, '{id}', to_jsonb(@keep::text))",
	},
}
