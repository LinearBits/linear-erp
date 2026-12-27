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
			Description:    "The tax rate of a product category, or none, by channel and place. An exempt customer or product stays untaxed, and a product keeps a tax rate of its own. The built-in version decides only where a workflow taxes a document.",
			Hook:           &Hook{When: "When a line is taxed: at the till, and on quotations, orders, invoices, purchase orders and supplier bills"},
			Module:         "tax",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "country_code": { "type": "string", "title": "Country", "description": "Country of your default tax zone, in capitals: US" },
    "state_code": { "type": "string", "title": "State", "description": "State of your default tax zone, in capitals: CA. Empty without one" },
    "channel": { "type": "string", "title": "Channel", "description": "pos at the till, sales on quotations, orders and invoices, purchase on purchase orders and supplier bills", "examples": ["pos", "sales", "purchase"] },
    "customer_tax_exempt": { "type": "boolean", "title": "Exempt customer", "description": "Only a workflow that taxes a document sends true. Everywhere else an exempt customer pays no tax and this rule is not asked" },
    "product_category": { "type": "string", "title": "Tax category", "description": "The product's tax category. Empty without one" },
    "is_shipping": { "type": "boolean", "title": "Delivery charge", "description": "True for the delivery charge of a document that a workflow taxes" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "apply_zero_tax": { "type": "boolean", "title": "No tax", "description": "True takes the tax off the line" },
    "taxable_shipping": { "type": "boolean", "title": "Tax on delivery", "description": "False takes the tax off a delivery charge" },
    "rate_override_pct": { "type": "number", "title": "Tax rate", "description": "The tax rate in percent, 0 to 100, in place of the tax zone's. The zone's rates stay when you leave it out, or say -1" },
    "reason": { "type": "string", "title": "Reason", "description": "Kept on the sale or invoice it decided on" }
  }
}`),
		},
		{
			Key:            "tips.guard_policy",
			Title:          "Tips guard & payout policy",
			Description:    "Which tips are taken at checkout and paid out to employees, and which need a manager. The built-in version is an example: only your own holds a tip back or asks for a manager.",
			Hook:           &Hook{When: "When a tip is added to a sale, and when tips are paid out to an employee"},
			Example:        true,
			Module:         "tips",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["operation"],
  "properties": {
    "operation": { "type": "string", "title": "What is done", "description": "checkout when a tip is added to a sale, payout when tips are paid to an employee", "examples": ["checkout", "payout"] },
    "tip_amount": { "type": "number", "title": "Tip", "minimum": 0, "description": "The tip in money; at a payout, all the tips it pays" },
    "sale_total": { "type": "number", "title": "Sale total", "minimum": 0, "description": "What the sale the tip is on comes to; at a payout, the sales its tips are on" },
    "tip_pct": { "type": "number", "title": "Tip share", "minimum": 0, "description": "The tip in percent of the sale" },
    "payout_amount": { "type": "number", "title": "Paid out", "minimum": 0, "description": "What the payout pays; 0 at checkout" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False: the tip is not taken, or not paid out" },
    "requires_approval": { "type": "boolean", "title": "Ask a manager", "description": "True: only a supervisor or a manager completes the sale, and only a manager pays the tips out, to somebody else" },
    "max_tip_pct": { "type": "number", "title": "Highest tip", "minimum": 0, "description": "At checkout: the highest tip that is taken, in percent of the sale" },
    "reason": { "type": "string", "title": "Reason", "description": "Shown to the person at the till, or to whoever pays the tips out" }
  }
}`),
		},
		{
			Key:            "commissions.clawback_policy",
			Title:          "Commission clawback policy",
			Description:    "How much of a commission a return, a credit note, or a voided sale or invoice takes back, by what happened, its age, payout status and reason.",
			Hook:           &Hook{When: "When a return, a credit note or a void undoes what earned commission, and when an invoice that earned it is no longer paid"},
			Module:         "commissions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["days_since_sale", "already_paid"],
  "properties": {
    "cause": { "type": "string", "title": "What happened", "description": "What takes the commission back: a return at the till, a credit note, a voided sale, a cancelled invoice, or an invoice that is no longer paid", "examples": ["return", "credit_note", "sale_voided", "invoice_cancelled", "invoice_unpaid"] },
    "days_since_sale": { "type": "number", "title": "Age of sale", "minimum": 0, "description": "Days from the sale or invoice to the return, credit note or void" },
    "already_paid": { "type": "boolean", "title": "Paid out", "description": "True when the commission was paid out, or a payslip is paying it" },
    "return_reason": { "type": "string", "title": "Reason", "description": "The reason given, in lower case; for a credit note, its notes", "examples": ["change_of_mind", "defective", "wrong size or variant", "damaged in transit", "not as described", "other"] },
    "return_amount": { "type": "number", "title": "Commission", "minimum": 0, "description": "The commission to take back, before your percentage" },
    "returned_value": { "type": "number", "title": "Goods returned", "minimum": 0, "description": "The goods that came back: before tax, without gift cards. All of them for a voided sale or invoice" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "clawback_allowed": { "type": "boolean", "title": "Take back", "description": "False leaves the salesperson the commission" },
    "clawback_pct": { "type": "number", "title": "Share taken back", "minimum": 0, "maximum": 100, "description": "How much of the commission is taken back, in percent. What was paid out already comes off the salesperson's next pay" },
    "reason": { "type": "string", "title": "Note", "description": "Shown on the commission entry" }
  }
}`),
		},
		{
			Key:            "reservations.seating_policy",
			Title:          "Reservation seating policy",
			Description:    "How long a party keeps its table, when it may be marked a no-show, and which parties pay a deposit. Without your own version a table is kept two hours and nobody pays a deposit; when a party counts as a no-show is what the built-in one says.",
			Hook:           &Hook{When: "When a table is reserved, when the time, the table or the party of a reservation changes, and when a party is marked a no-show"},
			Module:         "reservations",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["party_size"],
  "properties": {
    "party_size": { "type": "number", "title": "Guests", "minimum": 1, "description": "How many people come" },
    "is_weekend": { "type": "boolean", "title": "Weekend", "description": "True on Friday, Saturday and Sunday" },
    "weekday": { "type": "string", "title": "Weekday", "description": "The day of the visit, in lower case: monday to sunday", "examples": ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"] },
    "hour": { "type": "number", "title": "Hour", "minimum": 0, "maximum": 23, "description": "The hour the visit starts, 0 to 23 on the company's clock" },
    "area": { "type": "string", "title": "Area", "description": "The area of the chosen table in lower case: patio. Empty until a table is chosen" },
    "area_name": { "type": "string", "title": "Area as written", "description": "The same area as you wrote it on the table: Patio" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "turn_time_minutes": { "type": "number", "title": "Minutes at table", "minimum": 0, "description": "How long the party keeps its table, in minutes, from 15 up to 720: nobody else can reserve it for that time. Two hours when you leave it out" },
    "no_show_grace_minutes": { "type": "number", "title": "Wait for guests", "minimum": 0, "description": "Minutes after the start before the party can be marked a no-show. None when you leave it out" },
    "require_deposit": { "type": "boolean", "title": "Deposit needed", "description": "True confirms the reservation only once its deposit is taken" },
    "deposit_per_guest": { "type": "number", "title": "Deposit per guest", "minimum": 0, "description": "What each guest pays before the visit, when a deposit is needed" }
  }
}`),
		},
		{
			Key:            "memberships.tier_policy",
			Title:          "Membership tier policy",
			Description:    "Which tier a customer belongs on by points and spending, the discount it gives, and whether and how late a membership may be renewed. The built-in version is an example: without your own, the tiers themselves decide.",
			Hook:           &Hook{When: "When a member buys, and when a membership is added, sold, changed, renewed or runs out"},
			Example:        true,
			Module:         "memberships",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["points_balance"],
  "properties": {
    "points_balance": { "type": "number", "title": "Points balance", "minimum": 0, "description": "Loyalty points the customer can spend now. It falls when they are spent, and a tier that goes by it falls too" },
    "points_earned": { "type": "number", "title": "Points earned", "minimum": 0, "description": "All loyalty points the customer ever earned, spent ones too" },
    "lifetime_spend": { "type": "number", "title": "Total spending", "minimum": 0, "description": "What the customer bought so far, less returns, in the company's currency" },
    "current_tier": { "type": "string", "title": "Tier", "description": "The tier held now, in lower case: its code when it has one, else its name. Empty without a tier" },
    "current_tier_name": { "type": "string", "title": "Tier name", "description": "The name of that tier as you wrote it: Gold" },
    "days_expired": { "type": "number", "title": "Days since end", "minimum": 0, "description": "Days since the membership ended; 0 while it runs" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "qualified_tier": { "type": "string", "title": "Belongs on", "description": "Code or name of the tier the customer belongs on. Members move to it, up or down; a tier they paid for stays until that period ends. Empty leaves the tier alone" },
    "discount_pct": { "type": "number", "title": "Discount", "minimum": 0, "maximum": 100, "description": "The discount on this tier in percent, in place of the tier's own" },
    "renewal_allowed": { "type": "boolean", "title": "May renew", "description": "False refuses a renewal, also one by a later end date" },
    "grace_days": { "type": "number", "title": "Grace days", "minimum": 0, "description": "Days after its end that a membership still counts, and that a renewal goes on from the old end" }
  }
}`),
		},
		{
			Key:            "finance.credit_note_policy",
			Title:          "Credit note policy",
			Description:    "Whether a customer may be given a credit note and who may issue it, by its amount, the age of the invoice, the reason and the role of who asks. One it neither approves by itself nor sends to a supervisor keeps to the credit note window in Settings. A supplier's credit notes are asked about only when the rule names vendor.",
			Hook:           &Hook{When: "When a credit note for a customer is written or issued, and one from a supplier when your own version names suppliers"},
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["credit_amount", "days_since_invoice"],
  "properties": {
    "party_type": { "type": "string", "title": "Whose credit note", "description": "Who gives or gets the credit: customer, or vendor for a supplier's credit note", "examples": ["customer", "vendor"] },
    "credit_amount": { "type": "number", "title": "Amount", "minimum": 0, "description": "What the credit note comes to, with tax, in its own currency" },
    "currency": { "type": "string", "title": "Currency", "description": "Its own currency, in capitals: EUR" },
    "base_amount": { "type": "number", "title": "Amount in your currency", "minimum": 0, "description": "What it comes to in the company's currency. Empty when there is no exchange rate for it yet" },
    "names_invoice": { "type": "boolean", "title": "Names an invoice", "description": "True when it says which invoice it is for. One that does not has no age to go by" },
    "days_since_invoice": { "type": "number", "title": "Age of invoice", "minimum": 0, "description": "Days since the date of the invoice it is for, 0 when it names none" },
    "requester_role": { "type": "string", "title": "Role", "description": "The role of whoever writes or issues it" },
    "reason": { "type": "string", "title": "Reason", "description": "The reason written on the credit note, in small letters", "examples": ["damaged goods", "wrong price"] }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the credit note, a draft too" },
    "requires_approval": { "type": "boolean", "title": "Ask a supervisor", "description": "True when only a supervisor or above may issue it. Others save it as a draft" },
    "auto_approve": { "type": "boolean", "title": "No approval needed", "description": "True when anybody who may issue credit notes issues it, also past the credit note window in Settings" },
    "reason": { "type": "string", "title": "Note", "description": "Shown to the person who asked" }
  }
}`),
		},
	}
}
