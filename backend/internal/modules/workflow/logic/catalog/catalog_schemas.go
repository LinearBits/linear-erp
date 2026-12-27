package catalog

import "encoding/json"

var pricingResolveInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["product_id", "quantity"],
  "properties": {
    "product_id": { "type": "string", "minLength": 1 },
    "variant_id": { "type": "string" },
    "quantity": { "type": "number", "exclusiveMinimum": 0 },
    "customer_id": { "type": "string", "description": "Empty for a walk-in customer" },
    "customer_group_id": { "type": "string", "description": "The record of the customer's group. customer_group is its name" },
    "customer_group": { "type": "string", "description": "The name of the customer's group as you wrote it. Empty without one", "examples": ["Wholesale"] },
    "channel": { "type": "string", "enum": ["pos", "sales", "web", "wholesale", "api"], "description": "pos for a sale at the till and an order from the online page, sales for a quotation, a sales order or an invoice. The others come from integrations of your own" },
    "region": { "type": "string", "description": "The customer's country as it is written on the customer, or your company's when the customer has none", "examples": ["Egypt"] },
    "price_list_id": { "type": "string", "description": "The price list chosen for the sale, or the customer's own" },
    "member_discount_pct": { "type": "number", "minimum": 0, "maximum": 100, "description": "What the customer's membership takes off, 0 without one. It still comes off the price of this rule, unless the table also answers customer_discount = false" }
  }
}`)

var pricingResolveOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["product_id", "final_price", "price_source", "line_total"],
  "properties": {
    "product_id": { "type": "string" },
    "variant_id": { "type": "string" },
    "base_price": { "type": "number" },
    "final_price": { "type": "number", "minimum": 0, "description": "The price of one unit" },
    "price_source": { "type": "string", "description": "Where the price comes from, in one word, such as quantity_break. Shown in the price simulator" },
    "quantity": { "type": "number" },
    "line_total": { "type": "number", "minimum": 0, "description": "What the whole line costs, for a price such as three for 10. Leave it empty to charge the unit price times the quantity" }
  }
}`)

var promotionsStackPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["promo_count"],
  "properties": {
    "promo_count": { "type": "number", "minimum": 0, "description": "How many promotions the cart qualifies for. The rule is asked from two on" },
    "combination": { "type": "string", "enum": ["combinable", "not_combinable"], "description": "not_combinable when one of them is not marked to combine with other promotions. A cart like that is put to this rule only when a row names it, and otherwise gets the promotion that takes off the most" },
    "has_exclusive": { "type": "boolean", "description": "True when one of them is a buy X, get Y promotion" },
    "total_discount_pct": { "type": "number", "minimum": 0, "description": "What they take off together, in percent of the cart" }
  }
}`)

var promotionsStackPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "description": "False leaves the cart the promotion that takes off the most" },
    "rejection_reason": { "type": "string", "description": "Shown at the till with the promotions that are left out" }
  }
}`)

var loyaltyCalculateInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["amount", "customer_id"],
  "properties": {
    "customer_id": { "type": "string", "minLength": 1 },
    "amount": { "type": "number", "minimum": 0, "description": "What earns points: before tax, after discounts, without what was paid with points, gift cards or store credit" },
    "customer_tier": { "type": "string", "description": "The customer's loyalty tier, in lower case", "examples": ["bronze", "silver", "gold", "platinum"] },
    "channel": { "type": "string", "description": "Where the customer bought: the channel of the sale, or invoice for a paid invoice", "examples": ["pos", "web", "wholesale", "api", "invoice"] },
    "points_rate": { "type": "number", "minimum": 0, "description": "The points your loyalty program gives per unit of money" }
  }
}`)

var loyaltyCalculateOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["points_earned", "multiplier", "tier"],
  "properties": {
    "points_earned": { "type": "number", "minimum": 0, "description": "A fixed number of points for this purchase. Leave it empty to earn the amount times the rate of your program times the multiplier" },
    "multiplier": { "type": "number", "minimum": 0, "description": "Multiplies the points of your program. 0 earns nothing" },
    "tier": { "type": "string", "description": "The loyalty tier the customer is on after this purchase. Leave it empty to keep theirs. A tier your rule does not name was given by hand: only a higher one replaces it" }
  }
}`)

var loyaltyValidateRedemptionInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["customer_id", "points_to_redeem", "points_balance"],
  "properties": {
    "customer_id": { "type": "string", "minLength": 1 },
    "points_to_redeem": { "type": "number", "exclusiveMinimum": 0 },
    "points_balance": { "type": "number", "minimum": 0 },
    "redemption_value": { "type": "number", "minimum": 0, "description": "What the points are worth in money: 0 when your loyalty program gives a point no value" },
    "customer_tier": { "type": "string", "description": "The customer's loyalty tier, in lower case", "examples": ["bronze", "silver", "gold", "platinum"] }
  }
}`)

var loyaltyValidateRedemptionOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["valid"],
  "properties": {
    "valid": { "type": "boolean", "description": "False refuses the redemption and shows the reason" },
    "reason": { "type": "string" }
  }
}`)

var salesCreditCheckInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["customer_id", "order_total", "credit_limit", "open_balance"],
  "properties": {
    "customer_id": { "type": "string", "minLength": 1 },
    "order_total": { "type": "number", "minimum": 0, "description": "What the order or the invoice comes to, or what a sale puts on the customer's account, in the company's currency" },
    "credit_limit": { "type": "number", "minimum": 0, "description": "0 for a customer without a limit" },
    "has_credit_limit": { "type": "boolean", "description": "False for a customer without a limit. Without a rule their orders pass and the till sells them nothing on account" },
    "open_balance": { "type": "number", "minimum": 0, "description": "What the customer owes. For an order, with their confirmed orders that are not invoiced yet" },
    "available_credit": { "type": "number", "description": "The limit less what they owe. Without a limit it is 0 less what they owe at the till, and as good as endless for an order" },
    "risk_tier": { "type": "string", "enum": ["low", "medium", "high"], "description": "high when they owe 85% of their limit or more, or are of the type high_risk or delinquent. low for the types wholesale and preferred. Else medium" },
    "overdue_days": { "type": "number", "minimum": 0, "description": "How many days their longest unpaid invoice is past its due date. 0 when none is late" }
  }
}`)

var salesCreditCheckOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["approved", "limit_remaining"],
  "properties": {
    "approved": { "type": "boolean", "description": "False refuses the charge at the till. An order waits for approval and an invoice for a supervisor, or they are refused if Settings, Sales & CRM says so" },
    "limit_remaining": { "type": "number", "description": "What the customer can still have. It is shown when the answer is no. 0 shows the limit less what they owe" },
    "rejection_reason": { "type": "string", "description": "Why not. The cashier reads it, and so does whoever approves the order" }
  }
}`)

var promotionsApplyInputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "cart_total": { "type": "number", "minimum": 0, "description": "What the goods cost, before discounts and without gift cards" },
    "channel": { "type": "string", "enum": ["pos", "web", "wholesale", "api"], "description": "pos for a sale at the till, web for an order from the online page. The others come from the promotion test and from integrations of your own" },
    "customer_group": { "type": "string", "description": "The name of the customer's group as you wrote it. Empty without one", "examples": ["VIP"] },
    "customer_group_id": { "type": "string", "description": "The record of the customer's group. customer_group is its name" },
    "customer_id": { "type": "string", "description": "Empty for a walk-in customer" },
    "item_count": { "type": "number", "minimum": 0, "description": "The number of lines in the cart" },
    "items": {
      "type": "array",
      "description": "The lines of the cart, for a cell such as some($, #.sku == \"LAMP\")",
      "items": {
        "type": "object",
        "required": ["product_id", "quantity", "unit_price"],
        "properties": {
          "product_id": { "type": "string" },
          "variant_id": { "type": "string" },
          "sku": { "type": "string" },
          "name": { "type": "string" },
          "quantity": { "type": "number", "exclusiveMinimum": 0 },
          "unit_price": { "type": "number", "minimum": 0 }
        }
      }
    },
    "coupons": { "type": "array", "items": { "type": "string" }, "description": "The coupon codes that were entered, in capital letters" }
  }
}`)

var promotionsApplyOutputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "max_total_discount_pct": { "type": "number", "minimum": 0, "description": "The most the promotions may take off together, in percent of the cart. Leave it empty for 50" },
    "auto_apply": { "type": "boolean", "description": "False gives only the promotions whose own coupon code was entered. Leave it empty to give every promotion that fits" }
  }
}`)

var posCheckoutValidateInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["item_count", "cart_total", "payment_method"],
  "properties": {
    "item_count": { "type": "number", "minimum": 0 },
    "cart_total": { "type": "number", "description": "What is left to pay after gift cards and loyalty points" },
    "payment_method": { "type": "string", "description": "How the sale is paid: split when it is paid in more than one way. payment_methods and payment_amounts say which", "examples": ["cash", "card", "account_credit", "split"] },
    "payment_methods": { "type": "array", "items": { "type": "string" }, "description": "Every way the sale is paid, gift cards and points included, such as cash and card" },
    "payment_amounts": {
      "type": "object",
      "description": "What each way pays, 0 for one that is not used, such as payment_amounts.cash",
      "properties": {
        "cash": { "type": "number" },
        "card": { "type": "number" },
        "mobile_payment": { "type": "number" },
        "bank_transfer": { "type": "number" },
        "check": { "type": "number" },
        "account_credit": { "type": "number" },
        "store_credit": { "type": "number" },
        "gift_card": { "type": "number" },
        "loyalty_points": { "type": "number" },
        "exchange_credit": { "type": "number" },
        "prepaid_order": { "type": "number" }
      }
    },
    "amount_received": { "type": "number", "minimum": 0, "description": "The cash handed over. For any other way to pay it is the same as cart_total" },
    "customer_id": { "type": "string", "description": "Empty for a walk-in customer" },
    "channel": { "type": "string", "enum": ["pos", "web", "wholesale", "api"], "description": "pos for a sale at the till, web for an order from the online page. Orders of the order desk are paid by deposits and invoices, not by this rule" }
  }
}`)

var posCheckoutValidateOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["valid"],
  "properties": {
    "valid": { "type": "boolean" },
    "rejection_reason": { "type": "string" }
  }
}`)

var posReturnPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["sale_age_days", "reason"],
  "properties": {
    "sale_age_days": { "type": "number", "minimum": 0 },
    "reason": { "type": "string", "description": "The reason as it was chosen or typed, such as Damaged in transit; change_of_mind for a changed mind. reason_code is easier to compare" },
    "reason_code": { "type": "string", "description": "The reason in one word; other for a text somebody typed", "examples": ["change_of_mind", "wrong_item", "defective", "damaged", "not_as_described", "other"] },
    "item_count": { "type": "number", "minimum": 0 },
    "return_value": { "type": "number", "minimum": 0 },
    "return_window_days": { "type": "number", "minimum": 1, "description": "Settings → POS: a sale older than this cannot be returned" },
    "return_fee_free_days": { "type": "number", "minimum": 0, "description": "Settings → POS: change-of-mind returns within these days pay no fee" },
    "return_change_of_mind_fee_pct": { "type": "number", "minimum": 0, "maximum": 100, "description": "Settings → POS: restocking fee for a later change-of-mind return" }
  }
}`)

var posReturnPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "restocking_fee_pct"],
  "properties": {
    "allowed": { "type": "boolean" },
    "restocking_fee_pct": { "type": "number", "minimum": 0 },
    "rejection_reason": { "type": "string" }
  }
}`)

var approvalRouteInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["entity_type", "amount", "requester_role"],
  "properties": {
    "entity_type": {
      "type": "string",
      "description": "What is submitted for approval",
      "examples": [
        "purchase_order", "expense", "leave_request", "payroll_run", "stock_count", "stock_adjustment", "timesheet", "sales_order",
        "customer_credit_limit", "journal_entry", "budget", "supplier_bill", "supplier_payment", "customer_refund"
      ]
    },
    "entity_id": { "type": "string" },
    "amount": {
      "type": "number",
      "minimum": 0,
      "description": "Its value in the company's currency: the total of an order, a bill or a budget, the hours of a timesheet, the working days of a leave request"
    },
    "requester_role": { "type": "string", "description": "The role of whoever submits it" }
  }
}`)

var approvalRouteOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["auto_approve", "primary_approver_role"],
  "properties": {
    "auto_approve": { "type": "boolean", "description": "True when nobody needs to approve it" },
    "primary_approver_role": { "type": "string", "description": "The role that approves it: a built-in role or one of the company's own" },
    "secondary_approver_role": { "type": "string", "description": "Another role that may approve it instead" }
  }
}`)

var posSessionOpenInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["opening_float", "cashier_role"],
  "properties": {
    "register_id": { "type": "string" },
    "cashier_id": { "type": "string" },
    "opening_float": { "type": "number" },
    "cashier_role": { "type": "string" },
    "opening_float_approval_above": { "type": "number", "minimum": 0, "description": "Settings → POS: a cashier opening with more needs a supervisor (0: never)" }
  }
}`)

var posSessionOpenOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "require_manager"],
  "properties": {
    "allowed": { "type": "boolean" },
    "require_manager": { "type": "boolean" },
    "rejection_reason": { "type": "string" }
  }
}`)

var posSessionCloseInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["counted_cash", "expected_cash"],
  "properties": {
    "session_id": { "type": "string" },
    "counted_cash": { "type": "number" },
    "expected_cash": { "type": "number" },
    "variance": { "type": "number" },
    "shortage": { "type": "number", "minimum": 0, "description": "Cash missing from the drawer (0 when it is over)" },
    "cashier_role": { "type": "string", "description": "The role of the person who closes the till" },
    "recount_confirmed": { "type": "boolean", "description": "True once the drawer was counted a second time" },
    "forced": { "type": "boolean", "description": "True when a manager or supervisor closes somebody else's till" },
    "drawer_counted": { "type": "boolean", "description": "False when a till is closed without a count: the counted cash then equals the expected cash" },
    "variance_reason_threshold": { "type": "number", "minimum": 0, "description": "Settings → POS: a difference above this needs a note" },
    "variance_approval_threshold": { "type": "number", "minimum": 0, "description": "Settings → POS: a difference above this needs a supervisor" }
  }
}`)

var posSessionCloseOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["variance_action", "require_recount"],
  "properties": {
    "variance_action": { "type": "string", "enum": ["allow", "warn", "block"], "description": "warn: the till closes, and the reason is shown and kept with the session. block: another person who may approve till sessions has to approve" },
    "require_recount": { "type": "boolean", "description": "Refuse the close until the drawer was counted a second time" },
    "rejection_reason": { "type": "string" }
  }
}`)

var posOverringPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["amount", "cashier_role", "operation"],
  "properties": {
    "amount": { "type": "number", "minimum": 0, "description": "void: what the voided sale or the removed line comes to. price_override: what new prices typed at the till take off. discount: every other discount given by hand" },
    "cashier_role": { "type": "string" },
    "operation": { "type": "string", "enum": ["void", "price_override", "discount"] },
    "void_pin_above_cashier": { "type": "number", "minimum": 0, "description": "Settings → POS: a cashier's void above this needs a manager PIN" },
    "void_pin_above_supervisor": { "type": "number", "minimum": 0, "description": "Settings → POS: a supervisor's void above this needs a manager PIN" },
    "price_override_pin_above": { "type": "number", "minimum": 0, "description": "Settings → POS: a cashier's price cut above this needs a manager PIN" }
  }
}`)

var posOverringPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["requires_manager_pin"],
  "properties": {
    "requires_manager_pin": { "type": "boolean", "description": "True when somebody else has to approve it with their PIN" },
    "rejection_reason": { "type": "string", "description": "Shown to the cashier and to whoever approves it" }
  }
}`)

var salesDiscountApprovalInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["discount_pct", "role", "sale_total"],
  "properties": {
    "discount_pct": { "type": "number", "minimum": 0, "description": "The discount given by hand in percent, or the largest one on a line when that is more. Promotions do not count" },
    "role": { "type": "string", "description": "The role of whoever gives the discount", "examples": ["cashier", "supervisor", "manager"] },
    "role_limit_pct": { "type": "number", "minimum": 0, "maximum": 100, "description": "The largest discount this person may give alone: their role's, or the one in Settings → POS. 100 for an administrator" },
    "sale_total": { "type": "number", "minimum": 0, "description": "What the sale, order or invoice comes to after the discount, in the company's currency" }
  }
}`)

var salesDiscountApprovalOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["requires_manager", "auto_approve"],
  "properties": {
    "requires_manager": { "type": "boolean", "description": "True when somebody else has to approve the discount, within this person's limit too" },
    "auto_approve": { "type": "boolean", "description": "True when nobody has to approve it, over this person's limit too" },
    "rejection_reason": { "type": "string", "description": "Shown to whoever gives the discount and to whoever approves it" }
  }
}`)
