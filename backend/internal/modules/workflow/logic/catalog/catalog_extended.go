package catalog

import "encoding/json"

// ExtendedLogicCatalog returns logic keys added after the original primary catalog.
func ExtendedLogicCatalog() []Entry {
	entries := []Entry{
		{
			Key:            "finance.payment_terms",
			Title:          "Finance payment terms",
			Description:    "When a sales invoice is due, by its total, currency and the customer's loyalty tier. Terms or a due date set on the invoice, and the customer's own terms, come first. Supplier bills follow the supplier's terms.",
			Hook:           &Hook{When: "When a sales invoice is written and neither it nor its customer has payment terms, and with your own version also for a sale on account and the renewal of a subscription"},
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["invoice_total"],
  "properties": {
    "customer_id": { "type": "string", "title": "Customer", "description": "Who the invoice is for" },
    "invoice_total": { "type": "number", "title": "Invoice total", "minimum": 0, "description": "What the invoice comes to, in the company's currency" },
    "amount": { "type": "number", "title": "Amount", "minimum": 0, "description": "The invoice total under another name, for rules written with it" },
    "customer_tier": { "type": "string", "title": "Loyalty tier", "description": "The customer's loyalty tier, in lower case: silver. Empty without one" },
    "currency": { "type": "string", "title": "Currency", "description": "The invoice's own currency, in capitals: EUR" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["due_days"],
  "properties": {
    "due_days": { "type": "number", "title": "Days to pay", "minimum": 0, "description": "Days from the invoice date until it is due. 0 is due on receipt" },
    "payment_terms_label": { "type": "string", "title": "Terms text", "description": "The terms as they read on the invoice. Empty: Net and the days" }
  }
}`),
		},
		{
			Key:            "pricing.min_price_guard",
			Title:          "Minimum price guard",
			Description:    "The lowest price a product may go for. A sale or an order below it waits for somebody else to approve it. Without your own version that is the product's minimum price.",
			Hook:           &Hook{When: "When a sale is completed or an order confirmed, for each line, and with your own version when a quotation is sent, goods are set aside or an invoice is issued"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "product_id": { "type": "string", "title": "Product", "description": "The product on the line" },
    "min_price": { "type": "number", "title": "Minimum price", "minimum": 0, "description": "The minimum price of the product, 0 without one" },
    "final_price": { "type": "number", "title": "Price", "minimum": 0, "description": "What one unit sells for after every discount, in the company's currency" },
    "quantity": { "type": "number", "title": "Quantity", "minimum": 0, "description": "How many units the line has" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False when nobody may sell at this price alone: a sale or an order waits for somebody else to approve it, a quotation cannot be sent. True without a lowest price lifts the product's own minimum" },
    "floor_price": { "type": "number", "title": "Lowest price", "minimum": 0, "description": "The lowest price you accept. It counts even when the price is allowed, and in place of the product's minimum price" },
    "min_price": { "type": "number", "title": "Lowest price too", "minimum": 0, "description": "The lowest price under another name, for rules written with it" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to whoever sells and to whoever approves it" }
  }
}`),
		},
		{
			Key:            "promotions.gift_card.rules",
			Title:          "Gift card redemption rules",
			Description:    "Whether a gift card may pay for a sale, by how much is taken from it and what the sale comes to.",
			Hook:           &Hook{When: "When a sale is paid with a gift card, once for each card"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["card_value"],
  "properties": {
    "card_value": { "type": "number", "title": "From the card", "minimum": 0, "description": "What is taken from the gift card" },
    "order_total": { "type": "number", "title": "Sale total", "minimum": 0, "description": "What the sale comes to" },
    "customer_tier": { "type": "string", "title": "Loyalty tier", "description": "The customer's loyalty tier, in lower case. Empty without one", "examples": ["bronze", "silver", "gold", "platinum"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the sale as long as this card pays for it" },
    "reason": { "type": "string", "title": "Reason", "description": "Why the card is refused, for the cashier" }
  }
}`),
		},
		{
			Key:            "commissions.calculate",
			Title:          "Commission calculation",
			Description:    "What a salesperson earns on a sale or an invoice. Your own version comes before your commission rules. The built-in one counts for sales while you have no commission rule, and for tiered commission rules.",
			Hook:           &Hook{When: "When a sale is completed, and when an invoice that earns commission is issued or paid"},
			Module:         "commissions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["sale_total"],
  "properties": {
    "employee_id": { "type": "string", "title": "Salesperson", "description": "Who earns it: the salesperson named on the sale or invoice, else the cashier" },
    "sale_id": { "type": "string", "title": "Sale", "description": "The till sale; empty for an invoice" },
    "invoice_id": { "type": "string", "title": "Invoice", "description": "The invoice; empty for a till sale" },
    "sale_total": { "type": "number", "title": "Amount sold", "minimum": 0, "description": "What was sold: before tax, after discounts, without gift cards, in the company's currency" },
    "sales_channel": { "type": "string", "title": "Channel", "description": "pos for a sale rung on a register, invoice for an invoice, empty for any other sale", "examples": ["pos", "invoice"] },
    "commission_type": { "type": "string", "title": "Commission type", "description": "The type of the commission rule that covers the salesperson; empty when none does", "examples": ["percentage", "fixed_amount", "tiered"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "commission_amount": { "type": "number", "title": "Commission", "description": "What the salesperson earns, in the company's currency. An invoice still earns only when a commission rule counts invoices" },
    "tier": { "type": "string", "title": "Tier", "description": "Shown on the commission entry" },
    "rule_id": { "type": "string", "title": "Rule name", "description": "A name of your own for the row that decided, shown on the commission entry" }
  }
}`),
		},
		{
			Key:            "hr.leave.policy",
			Title:          "Leave request policy",
			Description:    "Whether leave may be taken: the notice a leave type needs, the balance it may draw on, a cap on consecutive days, and whether approved days deduct pay. Asked when a request is sent; your own version is asked again when it is approved, with the balance of that day.",
			Hook:           &Hook{When: "When a leave request is sent, and with your own version again when it is approved"},
			Module:         "hr",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["leave_type", "is_paid", "requested_days", "notice_days"],
  "properties": {
    "employee_id": { "type": "string", "title": "Employee", "description": "Who takes the leave" },
    "leave_type_id": { "type": "string", "title": "Leave type record", "description": "The record of the leave type. The leave type is its name, which is easier to compare" },
    "leave_type": { "type": "string", "title": "Leave type", "description": "The name of the leave type, as you wrote it" },
    "is_paid": { "type": "boolean", "title": "Paid leave", "description": "True when the leave type is paid" },
    "requested_days": { "type": "number", "title": "Days asked for", "minimum": 0, "description": "Working days asked for, without days off and public holidays" },
    "notice_days": { "type": "number", "title": "Notice given", "description": "Days from the day the request was sent to the first day of leave" },
    "min_notice_days": { "type": "number", "title": "Notice needed", "minimum": 0, "description": "Notice the leave type asks for (0: none)" },
    "balance_available": { "type": "number", "title": "Days left", "description": "Days the employee can still draw by the end of the leave" },
    "balance_capped": { "type": "boolean", "title": "Has a balance", "description": "True when the leave type draws on a balance. Unpaid leave without one does not" },
    "requested_by_hr": { "type": "boolean", "title": "Booked by HR", "description": "True when HR books the leave for the employee" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the request. At approval it stays waiting" },
    "reason": { "type": "string", "title": "Reason", "description": "short_notice, over_balance, over_max_days or your own words. Shown to whoever sends or approves the request" },
    "max_days": { "type": "number", "title": "Longest leave", "description": "The most working days in a row one request may cover: a longer one is refused. 0 sets no limit" },
    "deduct_pay": { "type": "boolean", "title": "Deduct pay", "description": "True takes the approved days off the pay, false pays them. Empty: unpaid leave is taken off" }
  }
}`),
		},
		{
			Key:            "inventory.reorder.policy",
			Title:          "Reorder policy",
			Description:    "When an item counts as low on stock and what to order: the level, whether to order it at all, how much and how urgently. It decides in the low stock list, the reorder plan and the orders drafted from it, the replenishment plan of your forecasts, and when a workflow hears that stock is low.",
			Hook:           &Hook{When: "When stock of an item goes down, and with your own version in the low stock list, the reorder plan and the replenishment plan"},
			Module:         "inventory",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["on_hand", "reorder_point"],
  "properties": {
    "product_id": { "type": "string", "title": "Product", "description": "The product whose stock is looked at" },
    "variant_id": { "type": "string", "title": "Variant", "description": "Empty for a product without variants" },
    "sku": { "type": "string", "title": "SKU", "description": "The SKU of the variant, or of the product without one" },
    "warehouse_id": { "type": "string", "title": "Warehouse", "description": "The warehouse with a level of its own for the item, the only one that holds it, or the one the stock just left. Empty when several hold it" },
    "on_hand": { "type": "number", "title": "In stock", "description": "Units in all warehouses together, or in the one with a level of its own" },
    "reorder_point": { "type": "number", "title": "Reorder level", "minimum": 0, "description": "The level set for the item, else the company's; for a warehouse with a level of its own, that (0: none set)" },
    "reorder_quantity": { "type": "number", "title": "Reorder quantity", "minimum": 0, "description": "The item's reorder quantity (0: none set)" },
    "max_stock_level": { "type": "number", "title": "Maximum stock", "minimum": 0, "description": "The item's maximum stock level (0: none set)" },
    "warehouse_max_stock": { "type": "number", "title": "Warehouse maximum", "minimum": 0, "description": "The maximum of the warehouse with a level of its own (0: none set)" },
    "lead_time_days": { "type": "number", "title": "Lead time", "minimum": 0, "description": "Days until an order of the item arrives (0: none set)" },
    "unit_cost": { "type": "number", "title": "Unit cost", "minimum": 0, "description": "What one unit costs you: the item's cost price" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["reorder"],
  "properties": {
    "low_stock_level": { "type": "number", "title": "Low stock level", "description": "The item is low at this many units or fewer. 0 or empty: at its reorder level" },
    "reorder": { "type": "boolean", "title": "Reorder", "description": "False: the item is never listed as low, is not ordered, and no workflow hears of it" },
    "suggested_quantity": { "type": "number", "title": "Quantity to order", "description": "How many to order. What is on order already is taken off, and a warehouse is not filled past its own maximum (0 or empty: the item's reorder quantity or maximum)" },
    "priority": { "type": "string", "title": "Priority", "description": "normal, urgent or a word of your own, shown beside the item. Urgent items come first in the reorder plan", "examples": ["normal", "urgent"] }
  }
}`),
		},
		{
			Key:            "finance.payment_allocation",
			Title:          "Payment allocation",
			Description:    "How a payment, a credit note or the credit of a return is put against the party's open invoices or bills: which it settles first and whether it may part-pay one. The invoice or bill it names comes before the others. Allocating by hand picks the invoices yourself.",
			Hook:           &Hook{When: "When the ERP puts a payment against open invoices or bills, and with your own version a credit note or a return too"},
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["party_type", "payment_amount"],
  "properties": {
    "party_type": { "type": "string", "title": "Whose items", "description": "Whose invoices it settles: a customer's, or a supplier's bills (vendor)", "examples": ["customer", "vendor"] },
    "source": { "type": "string", "title": "What is applied", "description": "What there is to apply: a payment, a credit note, or a return put on the customer's account", "examples": ["payment", "credit_note", "return"] },
    "payment_amount": { "type": "number", "title": "Amount", "minimum": 0, "description": "How much there is to apply, in its own currency. Of a credit, what is left after the invoice it is for" },
    "currency": { "type": "string", "title": "Currency", "description": "Its own currency, in capitals: EUR" },
    "payment_method": { "type": "string", "title": "Payment method", "description": "How it was paid. Empty for a credit", "examples": ["cash", "card", "bank_transfer", "check"] },
    "open_items": { "type": "number", "title": "Open items", "minimum": 0, "description": "Open invoices or bills of the party" },
    "open_total": { "type": "number", "title": "Open total", "minimum": 0, "description": "Their balance due, summed" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["strategy"],
  "properties": {
    "strategy": { "type": "string", "title": "Settle first", "description": "Which open item is settled first: oldest_due_first, newest_first, largest_first or smallest_first" },
    "allow_partial": { "type": "boolean", "title": "Part-pay", "description": "True lets a payment that cannot settle an item in full part-pay it. False leaves that item open and keeps the money on the account. What a return gives back still part-pays the last ones, as it cannot be kept for later" }
  }
}`),
		},
		{
			Key:            "budgeting.overage_policy",
			Title:          "Budget overage policy",
			Description:    "What happens to a purchase order, a supplier bill or an expense by how much of a budget it uses: it goes on, goes on with a warning, needs somebody who may approve budgets, or is refused. Payroll and journals count as spent, but are not held back.",
			Hook:           &Hook{When: "When a purchase order is approved, a supplier bill is issued or an expense is submitted, approved or entered as paid, for each budget it counts against"},
			Module:         "budgeting",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["utilization_pct"],
  "properties": {
    "document_type": { "type": "string", "title": "Document", "examples": ["purchase_order", "purchase_invoice", "expense"], "description": "What is held against the budget: a purchase order, a supplier bill or an expense" },
    "budget_amount": { "type": "number", "title": "Budget", "minimum": 0, "description": "What the budget line allows in its period, in the company's currency" },
    "committed_amount": { "type": "number", "title": "Used already", "minimum": 0, "description": "What it has used already: posted, or ordered and not yet received" },
    "document_amount": { "type": "number", "title": "This document", "minimum": 0, "description": "What this document adds, before tax" },
    "utilization_pct": { "type": "number", "title": "Budget used", "minimum": 0, "description": "How much of the budget is used with this document, as a percentage: 110 is a tenth over" },
    "hard_stop": { "type": "boolean", "title": "Settings refuse", "description": "True when Settings refuse what goes over budget" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["action"],
  "properties": {
    "action": { "type": "string", "title": "What happens", "description": "allow, warn (it goes on and says so), require_approval (it goes on once somebody who may approve budgets, such as a company administrator, does it or approves it), or block. Left empty, what Settings say about going over budget" },
    "warning_ratio": { "type": "number", "title": "Alert at", "minimum": 0, "description": "The share of the budget at which the budget alert is sent: 0.8" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person with the warning or the refusal, and to the approvers" }
  }
}`),
		},
		{
			Key:            "inventory.adjustment_policy",
			Title:          "Stock adjustment policy",
			Description:    "Whether a stock adjustment, a write-off, a counted difference or a loss in transfer goes through, waits for approval, or is refused, by its quantity, cost value, reason and who asks.",
			Hook:           &Hook{When: "When stock is adjusted, when a stock count is handed in or approved, and with your own version when a transfer arrives short"},
			Module:         "inventory",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["quantity_delta"],
  "properties": {
    "quantity_delta": { "type": "number", "title": "Quantity", "minimum": 0, "description": "Size of the change, without its sign" },
    "quantity_change": { "type": "number", "title": "Change", "description": "The change itself: below zero when stock goes down" },
    "adjustment_type": { "type": "string", "title": "Kind of change", "description": "add, opening, receive, return or found, or going down: remove, damaged, lost, stolen, expired, write_off, internal_use or supplier_return. stock_count for a counted difference, transfer_loss for what a transfer arrived short of", "examples": ["add", "remove", "damaged", "lost", "stolen", "expired", "write_off", "internal_use", "opening", "receive", "return", "found", "supplier_return", "stock_count", "transfer_loss"] },
    "value_at_cost": { "type": "number", "title": "Value", "minimum": 0, "description": "What the change is worth at average cost" },
    "reason": { "type": "string", "title": "Reason", "description": "The reason typed with an adjustment, stock_count, or transfer_loss" },
    "requester_role": { "type": "string", "title": "Role", "description": "Role of the person adjusting, counting, approving the count, or receiving the transfer" },
    "role_limit": { "type": "number", "title": "Role limit", "minimum": 0, "description": "What that role may change without approval (0: no limit, or a count that is handed in)" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the change: the stock stays as it is" },
    "requires_approval": { "type": "boolean", "title": "Ask for approval", "description": "True: the change waits for an approver in the Approvals inbox. What a transfer arrived short of is received only by somebody who may approve stock adjustments" },
    "max_qty": { "type": "number", "title": "Most without approval", "minimum": 0, "description": "Most that goes through without approval (0: nothing does, empty: the role's own limit)" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person who asked, and to the approvers" }
  }
}`),
		},
		{
			Key:            "scheduling.roster_policy",
			Title:          "Roster labor policy",
			Description:    "The rest, hours and days in a row that one kind of employee is rostered for. A limit your own rule gives binds: a shift past it is not saved and its schedule not published. The built-in limits are only reported by the roster check.",
			Hook:           &Hook{When: "When a shift is saved, when a schedule is published, and in the roster check"},
			Module:         "scheduling",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "employee_role": { "type": "string", "title": "Role", "description": "The role on the shift, else the employee's job title, in lower case", "examples": ["cashier", "barista"] },
    "department": { "type": "string", "title": "Department", "description": "The name of the employee's department, in lower case" },
    "employment_type": { "type": "string", "title": "Employment type", "description": "As on the employee's record", "examples": ["full_time", "part_time"] },
    "is_night_shift": { "type": "boolean", "title": "Night shift", "description": "True when one of the shifts has at least three hours between 22:00 and 06:00" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["max_weekly_hours"],
  "properties": {
    "min_rest_hours": { "type": "number", "title": "Rest between days", "minimum": 0, "description": "Hours of rest between two working days, up to 24. With your own version a shift that leaves less is not saved. 0 sets no limit, here and below" },
    "max_daily_hours": { "type": "number", "title": "Hours a day", "minimum": 0, "description": "The most hours in one day, up to 24" },
    "max_weekly_hours": { "type": "number", "title": "Hours a week", "minimum": 0, "description": "The most hours in a week from Monday to Sunday" },
    "max_consecutive_days": { "type": "number", "title": "Days in a row", "minimum": 0, "description": "The most working days in a row, up to 31" }
  }
}`),
		},
		{
			Key:            "finance.expense_policy",
			Title:          "Expense policy",
			Description:    "What an expense has to meet, by category, amount, receipt and the role of who enters it: a claim that is submitted, an expense entered as already paid, and one paid from petty cash. Who approves a claim that is not approved by itself is the approval rule's to say.",
			Hook:           &Hook{When: "When an expense is submitted, and with your own version when one is entered as paid or paid from petty cash"},
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["amount"],
  "properties": {
    "category": { "type": "string", "title": "Category", "examples": ["rent", "utilities", "supplies", "transport", "other"], "description": "The category of the expense" },
    "amount": { "type": "number", "title": "Amount", "minimum": 0, "description": "What it comes to, in the company's currency" },
    "has_receipt": { "type": "boolean", "title": "Has a receipt", "description": "True when a receipt is attached. A receipt number counts for an expense entered as paid or paid from petty cash" },
    "requester_role": { "type": "string", "title": "Role", "description": "The role of whoever submits or enters it" },
    "currency": { "type": "string", "title": "Currency", "description": "The company's currency, in capitals: EUR" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the expense" },
    "requires_receipt": { "type": "boolean", "title": "Receipt needed", "description": "True: your own version refuses the expense until its receipt is attached, and the built-in one only stops it from being approved by itself" },
    "auto_approve": { "type": "boolean", "title": "No approval needed", "description": "True approves a submitted claim without an approver, within its budget. Otherwise the approval rule decides who approves it" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person who asked, and to the approvers" }
  }
}`),
		},
		{
			Key:            "purchasing.po_policy",
			Title:          "Purchase order policy",
			Description:    "Whether a purchase order may go on, needs a request for quotation first, or is approved by itself, by its total, the supplier and who submits it. One that is not approved by itself goes to its approval chain or the approval rule.",
			Hook:           &Hook{When: "When a purchase order is submitted, and with your own version when somebody approves one directly"},
			Module:         "purchasing",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["total_amount"],
  "properties": {
    "total_amount": { "type": "number", "title": "Order total", "description": "What the order comes to, in the company's currency" },
    "order_total": { "type": "number", "title": "Total in its currency", "description": "What the order comes to, in its own currency" },
    "contract_shortfall": { "type": "number", "title": "Below contract minimum", "minimum": 0, "description": "How far the goods of the order, before tax, are below the minimum order of the supplier's contract, in the order's own currency. 0 when they reach it, or no contract running today names one" },
    "line_count": { "type": "number", "title": "Lines", "minimum": 0, "description": "The number of lines on the order" },
    "vendor_id": { "type": "string", "title": "Supplier", "description": "Supplier of the order" },
    "requester_role": { "type": "string", "title": "Role", "description": "Role of the person who submits or approves the order" },
    "currency": { "type": "string", "title": "Currency", "description": "The order's own currency" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the order: it stays a draft, or is not approved" },
    "requires_rfq": { "type": "boolean", "title": "Quotation needed", "description": "True, in your own version: only an order made by awarding a request for quotation goes on" },
    "auto_approve": { "type": "boolean", "title": "No approval needed", "description": "True approves the order as it is submitted, without asking anybody" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person who submits the order, and to its approvers" }
  }
}`),
		},
		{
			Key:            "timesheets.overtime_policy",
			Title:          "Timesheet overtime policy",
			Description:    "Where overtime starts, what it pays, and which hours need approval. Payroll pays what your own version decides when HR settings let the overtime policy rule decide. The built-in version is an example: it changes neither pay nor approval.",
			Hook:           &Hook{When: "When a timesheet is sent, for each of its days"},
			Example:        true,
			Module:         "timesheets",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["daily_hours", "weekly_hours"],
  "properties": {
    "daily_hours": { "type": "number", "title": "Hours that day", "minimum": 0, "description": "Hours worked on the day" },
    "weekly_hours": { "type": "number", "title": "Hours on timesheet", "minimum": 0, "description": "All hours of the timesheet, however many weeks it covers" },
    "hours_in_week": { "type": "number", "title": "Hours that week", "minimum": 0, "description": "Hours of the employee in the week the day is in, from every timesheet" },
    "is_weekend": { "type": "boolean", "title": "Day off", "description": "True when the day is one of the company's weekly days off (HR settings)" },
    "is_holiday": { "type": "boolean", "title": "Public holiday", "description": "True when the day is a public holiday of the company" },
    "employee_role": { "type": "string", "title": "Sender's role", "description": "Role of the person who sends the timesheet, HR's when HR sends it", "examples": ["cashier", "supervisor", "company_admin"] },
    "worker_role": { "type": "string", "title": "Worker's role", "description": "Role of the employee whose hours they are. Empty without one", "examples": ["cashier", "warehouse_staff"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False: the timesheet cannot be sent with these hours" },
    "overtime_threshold_hours": { "type": "number", "title": "Overtime after", "minimum": 0, "description": "Overtime starts after this many hours: of the day up to 24, above 24 of the week. 0 or empty: every hour is overtime. With the multiplier empty too, HR settings say what is paid" },
    "overtime_multiplier": { "type": "number", "title": "Overtime rate", "minimum": 0, "description": "What an overtime hour pays, times the hourly rate. Empty: the rate of HR settings. A rate for holidays or days off in HR settings comes first" },
    "requires_approval": { "type": "boolean", "title": "Ask for approval", "description": "True, in your own version: the timesheet waits for an approver in the Approvals inbox" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person who sends the timesheet, and to its approvers" }
  }
}`),
		},
		{
			Key:            "rma.eligibility_policy",
			Title:          "RMA eligibility policy",
			Description:    "Whether goods may be sent back, the restocking fee, and how the return should end, by age, condition and reason. The built-in version only suggests a fee and an outcome, and does not know how old the purchase is. Goods of a till sale keep to the POS return policy as well.",
			Hook:           &Hook{When: "When a return request is submitted, and with your own version again when it is approved and when it is settled, for what arrived"},
			Module:         "rma",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["days_since_purchase"],
  "properties": {
    "days_since_purchase": { "type": "number", "title": "Age of purchase", "minimum": 0, "description": "Days from the sale or invoice to the day the customer asked. 0 for a request that names neither" },
    "purchase_known": { "type": "boolean", "title": "Purchase known", "description": "False for a request that names no sale or invoice" },
    "item_count": { "type": "number", "title": "Goods", "minimum": 0, "description": "How many different goods" },
    "total_amount": { "type": "number", "title": "Value", "minimum": 0, "description": "What the goods were sold for" },
    "reason": { "type": "string", "title": "Reason", "description": "The reason as it was typed" },
    "reason_code": { "type": "string", "title": "Reason code", "description": "defective when the reason names a defect or the goods are defective, else empty. For other reasons, look for a word in the reason" },
    "item_condition": { "type": "string", "title": "Condition", "description": "new, opened, damaged or defective. When goods differ: damaged, then opened, then defective", "examples": ["new", "opened", "damaged", "defective"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the request. Once the goods are here, a supervisor or a manager can still settle it" },
    "restocking_fee_pct": { "type": "number", "title": "Restocking fee", "minimum": 0, "description": "Kept from what is given back, in percent. Under your own version only a supervisor or a manager can lower it" },
    "auto_approve": { "type": "boolean", "title": "No approval needed", "description": "True approves the request as it is submitted" },
    "resolution": { "type": "string", "title": "How it ends", "description": "How the return should end: refund, store_credit, credit_note or replacement. Under your own version only a supervisor or a manager can pay money back instead, and deny refuses the request", "examples": ["refund", "store_credit", "credit_note", "replacement", "deny"] },
    "reason": { "type": "string", "title": "Reason", "description": "Shown on the request, and to whoever is refused" }
  }
}`),
		},
		{
			Key:            "support.sla_policy",
			Title:          "Support SLA policy",
			Description:    "When a ticket or a case has to be answered and solved, and which role hears of one that is late. The built-in version counts until you write your own. Under your own, a change to an open request moves its times, and escalating one tells the role you name.",
			Hook:           &Hook{When: "When a ticket or a support case is opened or escalated, and with your own version when an open one changes"},
			Module:         "support",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["priority"],
  "properties": {
    "priority": { "type": "string", "title": "Priority", "description": "low, normal, high or urgent. A request without one counts as normal", "examples": ["low", "normal", "high", "urgent"] },
    "category": { "type": "string", "title": "Category", "description": "The category you gave the ticket or case, in lower case. Empty without one", "examples": ["billing", "delivery", "outage", "general"] },
    "customer_tier": { "type": "string", "title": "Loyalty tier", "description": "The customer's loyalty tier, in lower case: silver. Empty without one" },
    "customer_status": { "type": "string", "title": "Customer status", "description": "The status you gave the customer, in lower case: active, inactive, vip or blocked. Empty without a customer", "examples": ["active", "inactive", "vip", "blocked"] },
    "channel": { "type": "string", "title": "Channel", "description": "How the request came in, in lower case: email, phone", "examples": ["email", "phone", "walk_in", "chat", "web", "whatsapp", "help desk"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["resolution_hours"],
  "properties": {
    "first_response_hours": { "type": "number", "title": "First reply", "minimum": 0, "description": "Hours from opening to the first reply. A support case keeps no replies, so nobody is told of a late one there" },
    "resolution_hours": { "type": "number", "title": "Solved within", "minimum": 0, "description": "Hours from opening until the request is due" },
    "escalation_role": { "type": "string", "title": "Tell this role", "description": "The role that is told when the request is escalated or late, such as supervisor. Only your own version tells anybody" }
  }
}`),
		},
		{
			Key:            "bookings.cancellation_policy",
			Title:          "Booking cancellation policy",
			Description:    "What it costs to give up a booked time: a fee, the part that goes back, or a refusal. What a customer's own late move costs is owed once they call it off. The built-in version is an example: only your own charges, keeps money back or refuses.",
			Hook:           &Hook{When: "When a booking is called off, moved to another start or archived, and for a no-show if your rule speaks of one"},
			Example:        true,
			Module:         "bookings",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["hours_before_start"],
  "properties": {
    "hours_before_start": { "type": "number", "title": "Hours before start", "description": "Hours left until the start that is given up; below 0 once it has passed" },
    "booking_amount": { "type": "number", "title": "Price", "minimum": 0, "description": "The booking's own price, or its service's" },
    "customer_tier": { "type": "string", "title": "Loyalty tier", "description": "The customer's loyalty tier, in lower case" },
    "customer_status": { "type": "string", "title": "Customer status", "description": "The customer's status: active, inactive, vip or blocked", "examples": ["active", "inactive", "vip", "blocked"] },
    "cancelled_by_staff": { "type": "boolean", "title": "Called off by you", "description": "False when the customer gives the booking up, true when the company does: staff, or a workflow" },
    "action": { "type": "string", "title": "What happens", "description": "cancel, move (to another start), archive or no_show. A no-show is asked about only when your rule names no_show; otherwise the no-show fee in Settings, Bookings counts", "examples": ["cancel", "move", "archive", "no_show"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the change and shows the reason" },
    "refund_percent": { "type": "number", "title": "Goes back", "minimum": 0, "description": "The part of what was billed that goes back, in percent. Without a fee, a booking nobody billed owes the rest of its price" },
    "cancellation_fee": { "type": "number", "title": "Fee", "minimum": 0, "description": "What a booking nobody billed owes; at least this much is kept of one that was billed" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown beside the fee, and to whoever is refused" }
  }
}`),
		},
		{
			Key:            "subscriptions.dunning_policy",
			Title:          "Subscription dunning policy",
			Description:    "What happens to a subscription with an unpaid invoice: ask the customer again, wait, pause or cancel. The built-in version is an example: only your own writes to the customer, pauses or cancels. Without one the subscription turns overdue after the grace days in Settings, Finance, and is not billed again until it is paid.",
			Hook:           &Hook{When: "Every night while an invoice of a subscription is overdue, and when a paused one is resumed with unpaid invoices"},
			Example:        true,
			Module:         "subscriptions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["failed_attempts", "days_overdue"],
  "properties": {
    "failed_attempts": { "type": "number", "title": "Unpaid invoices", "minimum": 0, "description": "How many invoices of the subscription are unpaid past their due date" },
    "days_overdue": { "type": "number", "title": "Days overdue", "minimum": 0, "description": "Days since the oldest of them fell due. Your own rule is asked every day from the first" },
    "retries_made": { "type": "number", "title": "Reminders sent", "minimum": 0, "description": "How often the customer was asked to pay again since that day. An email counts once its week is over, so 1 comes a week after the first" },
    "plan_amount": { "type": "number", "title": "Price", "minimum": 0, "description": "What the subscription bills each time" },
    "billing_cycle": { "type": "string", "title": "Billing cycle", "description": "How often the subscription bills: monthly, quarterly or annually" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["action"],
  "properties": {
    "action": { "type": "string", "title": "What happens", "description": "retry emails the customer to pay again: at once, every week while this stays the answer, and when the reason changes. grace keeps the subscription active. suspend pauses it, cancel ends it" },
    "grace_days": { "type": "number", "title": "Grace days", "minimum": 0, "description": "Days after the due date that the subscription stays active, whatever the action. Blank: suspend and cancel count at once, retry after the grace days in Settings, Finance" },
    "notify_customer": { "type": "boolean", "title": "Tell the customer", "description": "True emails the customer what becomes of the subscription, with your reason, once for each new answer" },
    "resume_when_paid": { "type": "boolean", "title": "Resume when paid", "description": "With suspend: true starts the subscription again the night after its invoices are paid, and bills from that day. Blank or false: somebody resumes it" },
    "reason": { "type": "string", "title": "Reason", "description": "A sentence for that email. It also stands on the subscription, and is shown to whoever tries to resume it" }
  }
}`),
		},
		{
			Key:            "receiving.variance_policy",
			Title:          "Receiving variance policy",
			Description:    "Whether a delivery that differs from its purchase order is taken, taken with a warning, taken only by somebody who may approve purchase orders, or refused. Your own version also decides on a delivery above the over-receipt setting, up to twice the order.",
			Hook:           &Hook{When: "When goods of a purchase order are received, for each line, before stock changes"},
			Module:         "receiving",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["ordered_qty", "received_qty", "variance_pct"],
  "properties": {
    "ordered_qty": { "type": "number", "title": "Ordered", "minimum": 0, "description": "How many units the line of the order asks for" },
    "received_qty": { "type": "number", "title": "Received", "minimum": 0, "description": "What the line has received with this delivery, earlier ones included" },
    "variance_pct": { "type": "number", "title": "Difference", "minimum": 0, "description": "Difference in percent of the order, without its sign" },
    "signed_variance_pct": { "type": "number", "title": "Over or short", "description": "The same difference in percent, below zero for a short delivery" },
    "unit_cost": { "type": "number", "title": "Unit cost", "minimum": 0, "description": "Net cost of a unit in the order's currency" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the delivery: nothing of it is booked" },
    "action": { "type": "string", "title": "What happens", "description": "accept, warn, require_approval (someone who may approve purchase orders has to receive it), or reject", "examples": ["accept", "warn", "require_approval", "reject"] },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person who receives the goods" }
  }
}`),
		},
	}
	return append(entries, CommercePolicyLogicCatalog()...)
}
