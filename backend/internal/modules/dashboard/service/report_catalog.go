package service

// The report datasets: the kinds of record an ad hoc report can be made
// from, and the fields of each a report may use.
//
// A dataset is one entity read through the generic repository, so a report
// has the tenant, company, soft-delete and archive rules of any entity read.
// Only fields that are real columns of the entity's table are listed (the
// repository refuses any other), and none that identify a person beyond a
// name: no e-mail addresses, phone numbers, or addresses.

const (
	reportText    = "text"
	reportNumber  = "number"
	reportMoney   = "money"
	reportDate    = "date"
	reportBoolean = "boolean"
)

type reportField struct {
	name, title, kind string
	// help tells what the field means where its title does not.
	help string
	// measure marks a number that can be summed and averaged.
	measure bool
	// refEntity and refLabel name the record an id field points to and the
	// field of it shown in the id's place.
	refEntity, refLabel string
	// unique marks a field with a value of its own on nearly every record (a
	// document number, a free description): its values are no list to choose
	// from.
	unique bool
}

// reportDefault is a filter a report gets unless it filters or groups by
// the same field itself, and the note that tells the reader so.
type reportDefault struct {
	field  string
	filter any
	note   string
}

type reportDataset struct {
	key, title, entity, description string
	// dateField is the date a report's period goes by; empty when the
	// records are a current state with no date of their own.
	dateField string
	// currencyField holds the currency of each record's amounts, where the
	// records can be in more than one.
	currencyField string
	// kindField tells apart records whose amounts must not be added together
	// (money in and money out, invoices and bills); kindNote is what the
	// reader is told when a report adds them anyway.
	kindField, kindNote string
	fields              []reportField
	defaults            []reportDefault
}

func (d reportDataset) field(name string) (reportField, bool) {
	for _, f := range d.fields {
		if f.name == name {
			return f, true
		}
	}
	return reportField{}, false
}

func text(name, title string, help ...string) reportField {
	return reportField{name: name, title: title, kind: reportText, help: first(help)}
}

// code is a text field with a value of its own on nearly every record.
func code(name, title string, help ...string) reportField {
	return reportField{name: name, title: title, kind: reportText, help: first(help), unique: true}
}

func day(name, title string, help ...string) reportField {
	return reportField{name: name, title: title, kind: reportDate, help: first(help)}
}

func flag(name, title string, help ...string) reportField {
	return reportField{name: name, title: title, kind: reportBoolean, help: first(help)}
}

func money(name, title string, help ...string) reportField {
	return reportField{name: name, title: title, kind: reportMoney, measure: true, help: first(help)}
}

func number(name, title string, help ...string) reportField {
	return reportField{name: name, title: title, kind: reportNumber, measure: true, help: first(help)}
}

func ref(name, title, entity, label string) reportField {
	return reportField{name: name, title: title, kind: reportText, refEntity: entity, refLabel: label}
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

var reportDatasets = []reportDataset{
	{
		key: "sales", title: "Sales", entity: "Sale", dateField: "sale_date", currencyField: "currency",
		description: "One record per sale rung up at a till or entered as a sale, with what was charged. Amounts are as charged at the time: later returns are not taken off.",
		fields: []reportField{
			day("sale_date", "Sale date"),
			code("sale_number", "Sale number"),
			text("customer_name", "Customer"),
			text("cashier_name", "Cashier"),
			text("payment_method", "Payment method"),
			text("status", "Status", "Where the sale stands, such as completed, partially_refunded, refunded or voided."),
			text("currency", "Currency"),
			money("total", "Total", "What the customer was charged, tax included."),
			money("subtotal", "Subtotal", "Before tax and after discounts."),
			money("tax", "Tax"),
			money("discount", "Discount"),
		},
		defaults: []reportDefault{{
			field: "status", filter: map[string]any{"$in": []any{"completed", "partially_refunded"}},
			note: "Completed sales only: voided and fully refunded sales are left out.",
		}},
	},
	{
		key: "invoices", title: "Invoices and bills", entity: "Invoice", dateField: "invoice_date", currencyField: "currency",
		kindField:   "invoice_type",
		kindNote:    "This adds customer invoices, credit notes and supplier bills together, and a credit note counts as a positive amount. Filter on the type, or add it as a column, to tell them apart.",
		description: "One record per invoice: customer invoices, credit notes and supplier bills together, told apart by the type. Filter on the type for receivables or payables alone.",
		fields: []reportField{
			day("invoice_date", "Invoice date"),
			day("due_at", "Due date"),
			day("paid_at", "Paid on"),
			code("invoice_number", "Invoice number"),
			text("invoice_type", "Type", "sales (a customer invoice), credit_note, purchase (a supplier bill) or purchase_credit_note."),
			text("status", "Status", "draft, sent, partially_paid, paid, cancelled or voided. An invoice past its due date keeps its status: to find overdue invoices, filter on the due date and a balance due above zero."),
			text("customer_name", "Customer", "Set on customer invoices and credit notes."),
			text("supplier_name", "Supplier", "Set on supplier bills."),
			text("payment_terms", "Payment terms"),
			text("currency", "Currency"),
			money("total", "Total"),
			money("subtotal", "Subtotal"),
			money("tax", "Tax"),
			money("discount", "Discount"),
			money("amount_paid", "Paid"),
			money("balance_due", "Balance due", "What is still owed on the invoice."),
		},
		defaults: []reportDefault{{
			field: "status", filter: map[string]any{"$in": []any{"sent", "partially_paid", "paid", "overdue"}},
			note: "Issued invoices only: drafts and cancelled invoices are left out.",
		}},
	},
	{
		key: "payments", title: "Payments", entity: "Payment", dateField: "paid_at", currencyField: "currency",
		kindField:   "direction",
		kindNote:    "This adds money in and money out together. Filter on the direction, or add it as a column, to tell them apart.",
		description: "One record per payment, told apart by the direction: money in (what customers paid) and money out (what was paid to suppliers, and refunds given back to customers).",
		fields: []reportField{
			day("paid_at", "Paid on"),
			code("payment_number", "Payment number"),
			text("direction", "Direction", "in (received) or out (paid out, refunds to customers included)."),
			text("payment_method", "Payment method"),
			text("payment_type", "Payment type"),
			text("status", "Status", "Such as pending, completed, failed, refunded, cancelled or voided."),
			text("customer_name", "Customer"),
			text("supplier_name", "Supplier"),
			text("currency", "Currency"),
			money("amount", "Amount"),
		},
		defaults: []reportDefault{{
			field: "status", filter: "completed",
			note: "Completed payments only.",
		}},
	},
	{
		key: "purchase_orders", title: "Purchase orders", entity: "PurchaseOrder", dateField: "created_at", currencyField: "currency",
		description: "One record per purchase order raised with a supplier, at any stage from draft to received.",
		fields: []reportField{
			day("created_at", "Raised on"),
			day("issued_at", "Issued on"),
			day("expected_at", "Expected on"),
			day("received_at", "Received on"),
			code("order_number", "Order number"),
			ref("supplier_id", "Supplier", "Vendor", "name"),
			text("status", "Status", "draft, submitted, approved, rejected, sent, partially_received, received, closed or cancelled."),
			text("payment_terms", "Payment terms"),
			text("currency", "Currency"),
			money("total", "Total"),
			money("subtotal", "Subtotal"),
			money("tax_total", "Tax"),
			money("discount_total", "Discount"),
		},
		defaults: []reportDefault{{
			field: "status", filter: map[string]any{"$in": []any{"approved", "sent", "partially_received", "received", "closed"}},
			note: "Orders that were placed only: drafts, orders waiting for approval, and rejected and cancelled ones are left out.",
		}},
	},
	{
		key: "expenses", title: "Expenses", entity: "Expense", dateField: "expense_date",
		description: "One record per expense claim or recorded expense.",
		fields: []reportField{
			day("expense_date", "Expense date"),
			day("paid_at", "Paid on"),
			text("category", "Category"),
			text("status", "Status", "draft, pending, approved, rejected, paid or cancelled."),
			code("description", "Description"),
			money("amount", "Amount"),
		},
		defaults: []reportDefault{{
			field: "status", filter: map[string]any{"$in": []any{"approved", "paid"}},
			note: "Approved and paid expenses only: drafts, expenses waiting for approval, and rejected and cancelled ones are left out.",
		}},
	},
	{
		key: "stock_movements", title: "Stock movements", entity: "StockMovement", dateField: "moved_at",
		description: "One record per movement of stock in or out of a warehouse: receipts, sales, adjustments and transfers. The movement type says which.",
		fields: []reportField{
			day("moved_at", "Moved on"),
			text("movement_type", "Movement type"),
			text("product_name", "Product"),
			text("warehouse_name", "Warehouse"),
			text("reason", "Reason"),
			text("reference_type", "Source", "The kind of document that moved the stock."),
			code("reference_number", "Source number"),
			number("quantity", "Quantity", "Positive for stock coming in, negative for stock going out."),
			money("total_value", "Value", "The movement's quantity at its unit cost, signed like the quantity; empty where the movement recorded no cost."),
			money("unit_cost", "Unit cost"),
		},
	},
	{
		key: "customers", title: "Customers", entity: "Customer", dateField: "created_at",
		description: "One record per customer, with the running figures kept on the customer record.",
		fields: []reportField{
			day("created_at", "Customer since"),
			day("last_purchase_date", "Last purchase"),
			text("full_name", "Customer"),
			code("customer_number", "Customer number"),
			text("customer_type", "Customer type"),
			text("status", "Status"),
			text("loyalty_tier", "Loyalty tier"),
			text("country", "Country"),
			text("shipping_city", "City"),
			flag("is_active", "Active"),
			money("total_purchases", "Lifetime purchases"),
			number("total_orders", "Orders"),
			money("average_order_value", "Average order"),
			money("account_balance", "Account balance", "What the customer owes on account."),
			money("credit_limit", "Credit limit"),
			number("loyalty_points", "Loyalty points"),
		},
	},
	{
		key: "products", title: "Products", entity: "Product", dateField: "created_at",
		description: "One record per product in the catalogue, with its list price and cost. For quantities in stock use stock levels.",
		fields: []reportField{
			day("created_at", "Added on"),
			text("name", "Product"),
			code("sku", "SKU"),
			ref("category_id", "Category", "Category", "name"),
			ref("brand_id", "Brand", "Brand", "name"),
			ref("supplier_id", "Supplier", "Vendor", "name"),
			text("product_type", "Product type"),
			text("unit_of_measure", "Unit"),
			flag("is_active", "Active"),
			flag("is_sellable", "Sold"),
			flag("track_inventory", "Stock tracked"),
			money("price", "Price"),
			money("cost_price", "Cost"),
			number("reorder_level", "Reorder level"),
		},
	},
	{
		key: "stock_levels", title: "Stock levels", entity: "StockLevel",
		description: "The stock held now: one record per product (or variant) and warehouse. It has no date; it is today's position. A product that was archived still counts while a warehouse holds some of it.",
		fields: []reportField{
			ref("product_id", "Product", "Product", "name"),
			ref("warehouse_id", "Warehouse", "Warehouse", "name"),
			text("bin_location", "Bin"),
			number("quantity_on_hand", "On hand"),
			number("quantity_available", "Available", "On hand less what is reserved."),
			number("quantity_reserved", "Reserved"),
		},
	},
}

func reportDatasetByKey(key string) (reportDataset, bool) {
	for _, d := range reportDatasets {
		if d.key == key {
			return d, true
		}
	}
	return reportDataset{}, false
}
