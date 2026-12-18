package catalog

import "encoding/json"

// ExtendedLogicCatalog returns logic keys added after the original primary catalog.
func ExtendedLogicCatalog() []Entry {
	entries := []Entry{
		{
			Key:            "finance.payment_terms",
			Title:          "Finance payment terms",
			Description:    "Resolve invoice payment due days and terms label by invoice total, customer tier, and currency.",
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["invoice_total"],
  "properties": {
    "customer_id": { "type": "string" },
    "invoice_total": { "type": "number", "minimum": 0 },
    "amount": { "type": "number", "minimum": 0 },
    "customer_tier": { "type": "string" },
    "currency": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["due_days"],
  "properties": {
    "due_days": { "type": "number", "minimum": 0 },
    "payment_terms_label": { "type": "string" }
  }
}`),
		},
		{
			Key:            "pricing.min_price_guard",
			Title:          "Minimum price guard",
			Description:    "Enforce product minimum floor prices and detect below-floor sales or quotations.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "product_id": { "type": "string" },
    "min_price": { "type": "number", "minimum": 0 },
    "final_price": { "type": "number", "minimum": 0 },
    "quantity": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "floor_price": { "type": "number", "minimum": 0 },
    "min_price": { "type": "number", "minimum": 0 },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "promotions.gift_card.rules",
			Title:          "Gift card redemption rules",
			Description:    "Allow or block gift card redemptions during checkout by card redemption value and order total.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["card_value"],
  "properties": {
    "card_value": { "type": "number", "minimum": 0 },
    "order_total": { "type": "number", "minimum": 0 },
    "customer_tier": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "commissions.calculate",
			Title:          "Commissions Calculate",
			Description:    "Configurable rules for sales commission calculation.",
			Module:         "commissions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["sale_total"],
  "properties": {
    "employee_id": { "type": "string" },
    "sale_id": { "type": "string" },
    "sale_total": { "type": "number", "minimum": 0 },
    "commission_type": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "commission_amount": { "type": "number" },
    "tier": { "type": "string" },
    "rule_id": { "type": "string" },
    "used_logic": { "type": "boolean" }
  }
}`),
		},
		{
			Key:            "hr.leave.policy",
			Title:          "Leave request policy",
			Description:    "Whether a leave request may be sent: the notice a leave type needs, the balance it may draw on, a cap on consecutive days, and whether approved days deduct pay.",
			Module:         "hr",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["leave_type", "is_paid", "requested_days", "notice_days"],
  "properties": {
    "employee_id": { "type": "string" },
    "leave_type_id": { "type": "string" },
    "leave_type": { "type": "string" },
    "is_paid": { "type": "boolean" },
    "requested_days": { "type": "number", "minimum": 0 },
    "notice_days": { "type": "number" },
    "min_notice_days": { "type": "number", "minimum": 0, "description": "Notice the leave type asks for (0: none)" },
    "balance_available": { "type": "number", "description": "Days the employee can still draw by the end of the leave" },
    "balance_capped": { "type": "boolean", "description": "The leave type draws on a balance (unpaid leave without one is uncapped)" },
    "requested_by_hr": { "type": "boolean", "description": "HR is booking the leave for the employee" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "reason": { "type": "string", "description": "short_notice, over_balance, over_max_days or your own code" },
    "max_days": { "type": "number", "description": "Most consecutive working days one request may cover (0: no cap)" },
    "deduct_pay": { "type": "boolean", "description": "Approved days are deducted from pay (pro-rata)" }
  }
}`),
		},
		{
			Key:            "inventory.reorder.policy",
			Title:          "Reorder policy",
			Description:    "When an item counts as low on stock and what to reorder: the low-stock level, the suggested quantity and the priority a stock.low workflow receives.",
			Module:         "inventory",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["on_hand", "reorder_point"],
  "properties": {
    "product_id": { "type": "string" },
    "variant_id": { "type": "string" },
    "sku": { "type": "string" },
    "warehouse_id": { "type": "string", "description": "Warehouse the stock left" },
    "on_hand": { "type": "number" },
    "reorder_point": { "type": "number", "minimum": 0 },
    "reorder_quantity": { "type": "number", "minimum": 0, "description": "The item's reorder quantity (0: none set)" },
    "max_stock_level": { "type": "number", "minimum": 0, "description": "The item's maximum stock level (0: none set)" },
    "lead_time_days": { "type": "number", "minimum": 0 },
    "unit_cost": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["reorder"],
  "properties": {
    "low_stock_level": { "type": "number", "description": "Level at or below which the item is low (0: the reorder_point input)" },
    "reorder": { "type": "boolean", "description": "Raise stock.low when the item crosses the level" },
    "suggested_quantity": { "type": "number", "description": "Quantity to reorder" },
    "priority": { "type": "string", "description": "normal or urgent" }
  }
}`),
		},
		{
			Key:            "finance.payment_allocation",
			Title:          "Payment allocation",
			Description:    "How a posted payment is applied to the party's open invoices or bills: which it settles first and whether it may part-pay one. Allocating by hand picks the invoices yourself.",
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["party_type", "payment_amount"],
  "properties": {
    "party_type": { "type": "string" },
    "payment_amount": { "type": "number", "minimum": 0 },
    "currency": { "type": "string" },
    "payment_method": { "type": "string" },
    "open_items": { "type": "number", "minimum": 0, "description": "Open invoices or bills of the party" },
    "open_total": { "type": "number", "minimum": 0, "description": "Their balance due, summed" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["strategy"],
  "properties": {
    "strategy": { "type": "string", "description": "oldest_due_first, newest_first, largest_first or smallest_first" },
    "allow_partial": { "type": "boolean", "description": "A payment that cannot settle an item in full may part-pay it" }
  }
}`),
		},
		{
			Key:            "budgeting.overage_policy",
			Title:          "Budget overage policy",
			Description:    "Decide whether a purchase order, bill, or expense crossing a budget warning or limit is allowed, warned, requires approval, or blocked.",
			Module:         "budgeting",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["utilization_pct"],
  "properties": {
    "document_type": { "type": "string" },
    "budget_amount": { "type": "number", "minimum": 0 },
    "committed_amount": { "type": "number", "minimum": 0 },
    "document_amount": { "type": "number", "minimum": 0 },
    "utilization_pct": { "type": "number", "minimum": 0 },
    "hard_stop": { "type": "boolean" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["action"],
  "properties": {
    "action": { "type": "string", "description": "allow, warn, require_approval, or block" },
    "warning_ratio": { "type": "number", "minimum": 0 },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "inventory.adjustment_policy",
			Title:          "Stock adjustment policy",
			Description:    "Decide whether a stock adjustment applies directly, requires supervisor approval, or is blocked by quantity, cost value, reason, or requester role.",
			Module:         "inventory",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["quantity_delta"],
  "properties": {
    "quantity_delta": { "type": "number", "minimum": 0 },
    "value_at_cost": { "type": "number", "minimum": 0 },
    "reason": { "type": "string" },
    "requester_role": { "type": "string" },
    "role_limit": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "requires_approval": { "type": "boolean" },
    "max_qty": { "type": "number", "minimum": 0 },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "scheduling.roster_policy",
			Title:          "Roster labor policy",
			Description:    "Resolve minimum rest hours, max daily/weekly hours, and max consecutive work days for shift scheduling compliance.",
			Module:         "scheduling",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "employee_role": { "type": "string" },
    "department": { "type": "string" },
    "employment_type": { "type": "string" },
    "is_night_shift": { "type": "boolean" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["max_weekly_hours"],
  "properties": {
    "min_rest_hours": { "type": "number", "minimum": 0 },
    "max_daily_hours": { "type": "number", "minimum": 0 },
    "max_weekly_hours": { "type": "number", "minimum": 0 },
    "max_consecutive_days": { "type": "number", "minimum": 0 }
  }
}`),
		},
		{
			Key:            "finance.expense_policy",
			Title:          "Expense policy",
			Description:    "Validate submitted expenses against category caps, receipt requirements, and auto-approval rules.",
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["amount"],
  "properties": {
    "category": { "type": "string" },
    "amount": { "type": "number", "minimum": 0 },
    "has_receipt": { "type": "boolean" },
    "requester_role": { "type": "string" },
    "currency": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "requires_receipt": { "type": "boolean" },
    "auto_approve": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "purchasing.po_policy",
			Title:          "Purchase order policy",
			Description:    "Enforce purchase order spending thresholds, RFQ requirements, and auto-approval rules by order total and requester role.",
			Module:         "purchasing",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["total_amount"],
  "properties": {
    "total_amount": { "type": "number" },
    "line_count": { "type": "number", "minimum": 0 },
    "vendor_id": { "type": "string" },
    "requester_role": { "type": "string" },
    "currency": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "requires_rfq": { "type": "boolean" },
    "auto_approve": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "timesheets.overtime_policy",
			Title:          "Timesheet overtime policy",
			Description:    "Resolve overtime thresholds, pay multipliers, and approval requirements for daily, weekly, weekend, and holiday hours.",
			Module:         "timesheets",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["daily_hours", "weekly_hours"],
  "properties": {
    "daily_hours": { "type": "number", "minimum": 0 },
    "weekly_hours": { "type": "number", "minimum": 0 },
    "is_weekend": { "type": "boolean" },
    "is_holiday": { "type": "boolean" },
    "employee_role": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "overtime_threshold_hours": { "type": "number", "minimum": 0 },
    "overtime_multiplier": { "type": "number", "minimum": 0 },
    "requires_approval": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "rma.eligibility_policy",
			Title:          "RMA eligibility policy",
			Description:    "Determine whether an RMA request is eligible, its restocking fee percent, and preferred resolution by age, condition, and reason.",
			Module:         "rma",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["days_since_purchase"],
  "properties": {
    "days_since_purchase": { "type": "number", "minimum": 0 },
    "item_count": { "type": "number", "minimum": 0 },
    "total_amount": { "type": "number", "minimum": 0 },
    "reason_code": { "type": "string" },
    "item_condition": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "restocking_fee_pct": { "type": "number", "minimum": 0 },
    "auto_approve": { "type": "boolean" },
    "resolution": { "type": "string" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "support.sla_policy",
			Title:          "Support SLA policy",
			Description:    "Assign first-response and resolution SLA hours and escalation roles for support cases and tickets.",
			Module:         "support",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["priority"],
  "properties": {
    "priority": { "type": "string" },
    "category": { "type": "string" },
    "customer_tier": { "type": "string" },
    "channel": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["resolution_hours"],
  "properties": {
    "first_response_hours": { "type": "number", "minimum": 0 },
    "resolution_hours": { "type": "number", "minimum": 0 },
    "escalation_role": { "type": "string" }
  }
}`),
		},
		{
			Key:            "bookings.cancellation_policy",
			Title:          "Booking cancellation policy",
			Description:    "Resolve cancellation eligibility, refund percentage, and fee based on notice hours before appointment start.",
			Module:         "bookings",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["hours_before_start"],
  "properties": {
    "hours_before_start": { "type": "number" },
    "booking_amount": { "type": "number", "minimum": 0 },
    "customer_tier": { "type": "string" },
    "cancelled_by_staff": { "type": "boolean" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "refund_percent": { "type": "number", "minimum": 0 },
    "cancellation_fee": { "type": "number", "minimum": 0 },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "subscriptions.dunning_policy",
			Title:          "Subscription dunning policy",
			Description:    "Decide whether an overdue or failed subscription renewal should retry, enter grace period, suspend, or cancel.",
			Module:         "subscriptions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["failed_attempts", "days_overdue"],
  "properties": {
    "failed_attempts": { "type": "number", "minimum": 0 },
    "days_overdue": { "type": "number", "minimum": 0 },
    "plan_amount": { "type": "number", "minimum": 0 },
    "billing_cycle": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["action"],
  "properties": {
    "action": { "type": "string", "description": "retry, grace, suspend, or cancel" },
    "grace_days": { "type": "number", "minimum": 0 },
    "notify_customer": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "receiving.variance_policy",
			Title:          "Receiving variance policy",
			Description:    "Decide whether a goods receipt quantity variance against a purchase order is accepted, warned, requires approval, or rejected.",
			Module:         "receiving",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["ordered_qty", "received_qty", "variance_pct"],
  "properties": {
    "ordered_qty": { "type": "number", "minimum": 0 },
    "received_qty": { "type": "number", "minimum": 0 },
    "variance_pct": { "type": "number", "minimum": 0 },
    "unit_cost": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "action": { "type": "string", "description": "accept, warn, require_approval, or reject" },
    "reason": { "type": "string" }
  }
}`),
		},
	}
	return append(entries, CommercePolicyLogicCatalog()...)
}
