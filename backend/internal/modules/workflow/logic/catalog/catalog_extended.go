package catalog

import "encoding/json"

// ExtendedLogicCatalog returns logic keys added after the original primary catalog.
func ExtendedLogicCatalog() []Entry {
	return []Entry{
		{
			Key:            "finance.payment_terms",
			Title:          "Finance Payment Terms",
			Description:    "Configurable rules for finance payment terms.",
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
		},
		{
			Key:            "pricing.min_price_guard",
			Title:          "Pricing Min Price Guard",
			Description:    "Configurable rules for pricing min price guard.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
		},
		{
			Key:            "promotions.gift_card.rules",
			Title:          "Promotions Gift Card Rules",
			Description:    "Configurable rules for promotions gift card rules.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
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
	}
}
