package catalog

import "encoding/json"

// CommercePolicyLogicCatalog defines native decision tables covering tax
// determination, tips guards, commission clawbacks, reservation seating,
// membership tier qualification, and finance credit-note approvals.
func CommercePolicyLogicCatalog() []Entry {
	return []Entry{
		{
			Key:            "tax.determine_rate",
			Title:          "Tax determination policy",
			Description:    "The tax rate of a product category, or none, by channel and place: at the till, and on quotations, orders, invoices, purchase orders and supplier bills. An exempt customer or product stays untaxed, and a product keeps a tax rate of its own.",
			Module:         "tax",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "country_code": { "type": "string", "description": "Country of your default tax zone, in capitals: US" },
    "state_code": { "type": "string", "description": "State of your default tax zone, in capitals: CA. Empty without one" },
    "channel": { "type": "string", "description": "pos at the till, sales on quotations, orders and invoices, purchase on purchase orders and supplier bills", "examples": ["pos", "sales", "purchase"] },
    "customer_tax_exempt": { "type": "boolean", "description": "Only a workflow that taxes a document sends true. Everywhere else an exempt customer pays no tax and this rule is not asked" },
    "product_category": { "type": "string", "description": "The product's tax category. Empty without one" },
    "is_shipping": { "type": "boolean", "description": "True for the delivery charge of a document that a workflow taxes" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["apply_zero_tax", "taxable_shipping"],
  "properties": {
    "apply_zero_tax": { "type": "boolean", "description": "True takes the tax off the line" },
    "taxable_shipping": { "type": "boolean", "description": "False takes the tax off a delivery charge" },
    "rate_override_pct": { "type": "number", "description": "The tax rate in percent, 0 to 100, in place of the tax zone's. -1 keeps the zone's rates" },
    "reason": { "type": "string", "description": "Kept on the sale or invoice it decided on" }
  }
}`),
		},
		{
			Key:            "tips.guard_policy",
			Title:          "Tips guard & payout policy",
			Description:    "Which tips are taken at checkout and paid out to employees, and which need a manager. The built-in version is an example: only your own holds a tip back or asks for a manager.",
			Module:         "tips",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["operation"],
  "properties": {
    "operation": { "type": "string", "description": "checkout when a tip is added to a sale, payout when tips are paid to an employee", "examples": ["checkout", "payout"] },
    "tip_amount": { "type": "number", "minimum": 0, "description": "The tip; at a payout, all the tips paid by it" },
    "sale_total": { "type": "number", "minimum": 0, "description": "The sale the tip is on; at a payout, the sales its tips are on" },
    "tip_pct": { "type": "number", "minimum": 0, "description": "The tip in percent of the sale" },
    "payout_amount": { "type": "number", "minimum": 0, "description": "What the payout pays; 0 at checkout" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "requires_approval"],
  "properties": {
    "allowed": { "type": "boolean", "description": "False: the tip is not taken, or not paid out" },
    "requires_approval": { "type": "boolean", "description": "Only a supervisor or a manager completes the sale, and only a manager pays the tips out, to somebody else" },
    "max_tip_pct": { "type": "number", "minimum": 0, "description": "At checkout: the highest tip that is taken, in percent of the sale" },
    "reason": { "type": "string", "description": "Shown to the person at the till, or to whoever pays the tips out" }
  }
}`),
		},
		{
			Key:            "commissions.clawback_policy",
			Title:          "Commission clawback policy",
			Description:    "How much of a commission a return, a credit note, or a voided sale or invoice takes back, by what happened, its age, payout status and reason.",
			Module:         "commissions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["days_since_sale", "already_paid"],
  "properties": {
    "cause": { "type": "string", "description": "What takes the commission back: a return at the till, a credit note, a voided sale, a cancelled invoice, or an invoice that is no longer paid", "examples": ["return", "credit_note", "sale_voided", "invoice_cancelled", "invoice_unpaid"] },
    "days_since_sale": { "type": "number", "minimum": 0, "description": "Days from the sale or invoice to the return, credit note or void" },
    "already_paid": { "type": "boolean", "description": "The commission was paid out, or a payslip is paying it" },
    "return_reason": { "type": "string", "description": "The reason given, in lower case; for a credit note, its notes", "examples": ["change_of_mind", "defective", "wrong size or variant", "damaged in transit", "not as described", "other"] },
    "return_amount": { "type": "number", "minimum": 0, "description": "The commission to take back, before your percentage" },
    "returned_value": { "type": "number", "minimum": 0, "description": "The goods that came back: before tax, without gift cards. All of them for a voided sale or invoice" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["clawback_allowed", "clawback_pct"],
  "properties": {
    "clawback_allowed": { "type": "boolean", "description": "False leaves the salesperson the commission" },
    "clawback_pct": { "type": "number", "minimum": 0, "maximum": 100, "description": "The part of return_amount to take back" },
    "reason": { "type": "string", "description": "Shown on the commission entry" }
  }
}`),
		},
		{
			Key:            "reservations.seating_policy",
			Title:          "Reservation seating policy",
			Description:    "How long a party keeps its table, when it may be marked a no-show, and which parties pay a deposit. The built-in version is an example: without your own, a table is kept two hours and nobody pays a deposit.",
			Module:         "reservations",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["party_size"],
  "properties": {
    "party_size": { "type": "number", "minimum": 1 },
    "is_weekend": { "type": "boolean", "description": "True on Friday, Saturday and Sunday" },
    "weekday": { "type": "string", "description": "The day of the visit, in lower case: monday to sunday", "examples": ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"] },
    "hour": { "type": "number", "minimum": 0, "maximum": 23, "description": "The hour the visit starts, 0 to 23 on the company's clock" },
    "area": { "type": "string", "description": "The area of the chosen table in lower case: patio. Empty until a table is chosen" },
    "area_name": { "type": "string", "description": "The same area as you wrote it on the table: Patio" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["turn_time_minutes", "no_show_grace_minutes"],
  "properties": {
    "turn_time_minutes": { "type": "number", "minimum": 15, "description": "How long the party keeps its table" },
    "no_show_grace_minutes": { "type": "number", "minimum": 0, "description": "Minutes after the start before the party can be marked a no-show" },
    "require_deposit": { "type": "boolean", "description": "The reservation is confirmed only once its deposit is taken" },
    "deposit_per_guest": { "type": "number", "minimum": 0 }
  }
}`),
		},
		{
			Key:            "memberships.tier_policy",
			Title:          "Membership tier policy",
			Description:    "Which tier a customer belongs on by points and spending, the discount it gives, and whether and how late a membership may be renewed. The built-in version is an example: without your own, the tiers themselves decide.",
			Module:         "memberships",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["points_balance"],
  "properties": {
    "points_balance": { "type": "number", "minimum": 0, "description": "Loyalty points the customer can spend now. It falls when they are spent, and a tier that goes by it falls too" },
    "points_earned": { "type": "number", "minimum": 0, "description": "All loyalty points the customer ever earned, spent ones too" },
    "lifetime_spend": { "type": "number", "minimum": 0, "description": "What the customer bought so far, less returns, in the company's currency" },
    "current_tier": { "type": "string", "description": "The tier held now, in lower case: its code when it has one, else its name. Empty without a tier" },
    "current_tier_name": { "type": "string", "description": "The name of that tier as you wrote it: Gold" },
    "days_expired": { "type": "number", "minimum": 0, "description": "Days since the membership ended; 0 while it runs" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "qualified_tier": { "type": "string", "description": "Code or name of the tier the customer belongs on. Members move to it, up or down; a tier they paid for stays until that period ends. Empty leaves the tier alone" },
    "discount_pct": { "type": "number", "minimum": 0, "maximum": 100, "description": "The discount on this tier, in place of the tier's own" },
    "renewal_allowed": { "type": "boolean", "description": "False refuses a renewal, also one by a later end date" },
    "grace_days": { "type": "number", "minimum": 0, "description": "Days after its end that a membership still counts, and that a renewal goes on from the old end" }
  }
}`),
		},
		{
			Key:            "finance.credit_note_policy",
			Title:          "Credit note policy",
			Description:    "Whether a customer may be given a credit note and who may issue it, by its amount, the age of the invoice, the reason and the role of who asks. One it neither approves by itself nor sends to a supervisor keeps to the credit note window in Settings. A supplier's credit notes are asked about only when the rule names vendor.",
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["credit_amount", "days_since_invoice"],
  "properties": {
    "party_type": { "type": "string", "description": "Who gives or gets the credit: customer, or vendor for a supplier's credit note", "examples": ["customer", "vendor"] },
    "credit_amount": { "type": "number", "minimum": 0, "description": "What the credit note comes to, with tax, in its own currency" },
    "currency": { "type": "string", "description": "Its own currency, in capitals: EUR" },
    "base_amount": { "type": "number", "minimum": 0, "description": "What it comes to in the company's currency. Empty when there is no exchange rate for it yet" },
    "names_invoice": { "type": "boolean", "description": "It says which invoice it is for. One that does not has no age to go by" },
    "days_since_invoice": { "type": "number", "minimum": 0, "description": "Days since the date of the invoice it is for, 0 when it names none" },
    "requester_role": { "type": "string" },
    "reason": { "type": "string", "description": "The reason written on the credit note, in small letters", "examples": ["damaged goods", "wrong price"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "requires_approval"],
  "properties": {
    "allowed": { "type": "boolean", "description": "False refuses the credit note, a draft too" },
    "requires_approval": { "type": "boolean", "description": "True when only a supervisor or above may issue it. Others save it as a draft" },
    "auto_approve": { "type": "boolean", "description": "True when anybody who may issue credit notes issues it, also past the credit note window in Settings" },
    "reason": { "type": "string", "description": "Shown to the person who asked" }
  }
}`),
		},
	}
}
