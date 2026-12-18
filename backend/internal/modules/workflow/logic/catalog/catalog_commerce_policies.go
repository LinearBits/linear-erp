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
			Description:    "Resolve zero-tax exemptions, shipping taxability, and regional rate overrides by country, state, channel, and category.",
			Module:         "tax",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "country_code": { "type": "string" },
    "state_code": { "type": "string" },
    "channel": { "type": "string" },
    "customer_tax_exempt": { "type": "boolean" },
    "product_category": { "type": "string" },
    "is_shipping": { "type": "boolean" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["apply_zero_tax", "taxable_shipping"],
  "properties": {
    "apply_zero_tax": { "type": "boolean" },
    "taxable_shipping": { "type": "boolean" },
    "rate_override_pct": { "type": "number" },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "tips.guard_policy",
			Title:          "Tips guard & payout policy",
			Description:    "Guard against fat-finger tips at checkout and require approval on unusually high tips or large cash tip payouts.",
			Module:         "tips",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["operation"],
  "properties": {
    "operation": { "type": "string" },
    "tip_amount": { "type": "number", "minimum": 0 },
    "sale_total": { "type": "number", "minimum": 0 },
    "tip_pct": { "type": "number", "minimum": 0 },
    "payout_amount": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "requires_approval"],
  "properties": {
    "allowed": { "type": "boolean" },
    "requires_approval": { "type": "boolean" },
    "max_tip_pct": { "type": "number", "minimum": 0 },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "commissions.clawback_policy",
			Title:          "Commission clawback policy",
			Description:    "Determine whether a returned sale claws back commission and at what percentage by age, payout status, and return reason.",
			Module:         "commissions",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["days_since_sale", "already_paid"],
  "properties": {
    "days_since_sale": { "type": "number", "minimum": 0 },
    "already_paid": { "type": "boolean" },
    "return_reason": { "type": "string" },
    "return_amount": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["clawback_allowed", "clawback_pct"],
  "properties": {
    "clawback_allowed": { "type": "boolean" },
    "clawback_pct": { "type": "number", "minimum": 0, "maximum": 100 },
    "reason": { "type": "string" }
  }
}`),
		},
		{
			Key:            "reservations.seating_policy",
			Title:          "Reservation seating policy",
			Description:    "Resolve table turn time, no-show grace period, and deposit rules by party size, weekend flag, and dining area.",
			Module:         "reservations",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["party_size"],
  "properties": {
    "party_size": { "type": "number", "minimum": 1 },
    "is_weekend": { "type": "boolean" },
    "area": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["turn_time_minutes", "no_show_grace_minutes"],
  "properties": {
    "turn_time_minutes": { "type": "number", "minimum": 15 },
    "no_show_grace_minutes": { "type": "number", "minimum": 0 },
    "require_deposit": { "type": "boolean" },
    "deposit_per_guest": { "type": "number", "minimum": 0 }
  }
}`),
		},
		{
			Key:            "memberships.tier_policy",
			Title:          "Membership tier policy",
			Description:    "Qualify customers into membership tiers, resolve discounts, renewal eligibility, and grace days from points and spend.",
			Module:         "memberships",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["points_balance"],
  "properties": {
    "points_balance": { "type": "number", "minimum": 0 },
    "lifetime_spend": { "type": "number", "minimum": 0 },
    "current_tier": { "type": "string" },
    "days_expired": { "type": "number", "minimum": 0 }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["qualified_tier", "discount_pct", "renewal_allowed"],
  "properties": {
    "qualified_tier": { "type": "string" },
    "discount_pct": { "type": "number", "minimum": 0, "maximum": 100 },
    "renewal_allowed": { "type": "boolean" },
    "grace_days": { "type": "number", "minimum": 0 }
  }
}`),
		},
		{
			Key:            "finance.credit_note_policy",
			Title:          "Credit note policy",
			Description:    "Enforce credit-note window limits, high-value approvals, and auto-approval rules by credit amount, invoice age, and role.",
			Module:         "finance",
			Kind:           "logic",
			Representation: "table",
			InputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["credit_amount", "days_since_invoice"],
  "properties": {
    "credit_amount": { "type": "number", "minimum": 0 },
    "days_since_invoice": { "type": "number", "minimum": 0 },
    "requester_role": { "type": "string" },
    "reason": { "type": "string" }
  }
}`),
			OutputSchema: json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "requires_approval"],
  "properties": {
    "allowed": { "type": "boolean" },
    "requires_approval": { "type": "boolean" },
    "auto_approve": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`),
		},
	}
}
