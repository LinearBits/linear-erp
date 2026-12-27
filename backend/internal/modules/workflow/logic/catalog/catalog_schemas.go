package catalog

import "encoding/json"

// pricingInputs are what the rule is told about the line, which its table reads
// too (table_schemas.go).
const pricingInputs = `
    "product_id": { "type": "string", "title": "Product", "minLength": 1, "description": "The product that is priced" },
    "variant_id": { "type": "string", "title": "Variant", "description": "The variant that is priced. Empty for a product without variants" },
    "quantity": { "type": "number", "title": "Quantity", "exclusiveMinimum": 0, "description": "How many units the line has" },
    "customer_id": { "type": "string", "title": "Customer", "description": "Who buys. Empty for a walk-in customer" },
    "customer_group_id": { "type": "string", "title": "Group record", "description": "The record of the customer's group. The customer group is its name, which is easier to compare" },
    "customer_group": { "type": "string", "title": "Customer group", "description": "The name of the customer's group as you wrote it. Empty without one", "examples": ["Wholesale"] },
    "channel": { "type": "string", "title": "Channel", "enum": ["pos", "sales", "web", "wholesale", "api"], "description": "pos for a sale at the till and an order from the online page, sales for a quotation, a sales order or an invoice. The others come from integrations of your own" },
    "region": { "type": "string", "title": "Country", "description": "The customer's country as it is written on the customer, or your company's when the customer has none", "examples": ["Egypt"] },
    "price_list_id": { "type": "string", "title": "Price list", "description": "The record of the price list chosen for the sale, or of the customer's own. Empty without one" },
    "member_discount_pct": { "type": "number", "title": "Membership discount", "minimum": 0, "maximum": 100, "description": "What the customer's membership takes off, in percent. 0 without one. It still comes off the price of this rule, unless your table says that its price is final" }`

var pricingResolveInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["product_id", "quantity"],
  "properties": {` + pricingInputs + `
  }
}`)

var pricingResolveOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["product_id", "final_price", "price_source", "line_total"],
  "properties": {
    "product_id": { "type": "string", "title": "Product", "description": "The product the price is for" },
    "variant_id": { "type": "string", "title": "Variant", "description": "The variant the price is for. Empty for a product without variants" },
    "base_price": { "type": "number", "title": "Price before", "description": "What one unit costs before your table and the customer's discount: the product's price, or that of its variant or price list. Shown in the price simulator" },
    "final_price": { "type": "number", "title": "Unit price", "minimum": 0, "description": "What one unit costs. The line is sold at it, and a price below the product's minimum price is raised to that" },
    "price_source": { "type": "string", "title": "Price source", "description": "Where the price comes from, in one word, such as quantity_break. Shown in the price simulator" },
    "quantity": { "type": "number", "title": "Quantity", "description": "How many units the price is for" },
    "line_total": { "type": "number", "title": "Line total", "minimum": 0, "description": "What the whole line costs. When it is not the unit price times the quantity, as for three for 10, the unit price is set to match it" }
  }
}`)

var promotionsStackPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["promo_count"],
  "properties": {
    "promo_count": { "type": "number", "title": "Promotions", "minimum": 0, "description": "How many promotions the cart qualifies for. The rule is asked from two on" },
    "combination": { "type": "string", "title": "Can combine", "enum": ["combinable", "not_combinable"], "description": "combinable when all of them are marked to combine with other promotions, else not_combinable. A cart like that is put to this rule only when a row names it, and otherwise gets the promotion that takes off the most" },
    "has_exclusive": { "type": "boolean", "title": "Buy X, get Y", "description": "True when one of them is a buy X, get Y promotion" },
    "total_discount_pct": { "type": "number", "title": "Total discount", "minimum": 0, "description": "What they take off together, in percent of the cart" }
  }
}`)

var promotionsStackPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "True gives the cart all of them. False leaves it the promotion that takes off the most" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Shown at the till with the promotions that are left out" }
  }
}`)

var loyaltyCalculateInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["amount", "customer_id"],
  "properties": {
    "customer_id": { "type": "string", "title": "Customer", "minLength": 1, "description": "Who earns the points" },
    "amount": { "type": "number", "title": "Amount", "minimum": 0, "description": "The money that earns points: before tax, after discounts, without what was paid with points, gift cards or store credit" },
    "customer_tier": { "type": "string", "title": "Loyalty tier", "description": "The customer's loyalty tier, in lower case", "examples": ["bronze", "silver", "gold", "platinum"] },
    "channel": { "type": "string", "title": "Channel", "description": "Where the customer bought: the channel of the sale, or invoice for a paid invoice", "examples": ["pos", "web", "wholesale", "api", "invoice"] },
    "points_rate": { "type": "number", "title": "Points rate", "minimum": 0, "description": "The points your loyalty program gives per unit of money" }
  }
}`)

var loyaltyCalculateOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["points_earned", "multiplier", "tier"],
  "properties": {
    "points_earned": { "type": "number", "title": "Points earned", "minimum": 0, "description": "The points that go to the customer's account: the fixed number your table gives, or else the amount times the rate of your program times the multiplier" },
    "multiplier": { "type": "number", "title": "Multiplier", "minimum": 0, "description": "What the points of your program were multiplied by. 0 earns nothing" },
    "tier": { "type": "string", "title": "Tier", "description": "The loyalty tier the customer is on after this purchase. Your own version moves them to it. A tier your rule does not name was given by hand: only a higher one replaces it" }
  }
}`)

var loyaltyValidateRedemptionInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["customer_id", "points_to_redeem", "points_balance"],
  "properties": {
    "customer_id": { "type": "string", "title": "Customer", "minLength": 1, "description": "Whose points are spent" },
    "points_to_redeem": { "type": "number", "title": "Points to spend", "exclusiveMinimum": 0, "description": "How many points the customer wants to spend" },
    "points_balance": { "type": "number", "title": "Points balance", "minimum": 0, "description": "How many points the customer has" },
    "redemption_value": { "type": "number", "title": "Value", "minimum": 0, "description": "What the points are worth in money: 0 when your loyalty program gives a point no value" },
    "customer_tier": { "type": "string", "title": "Loyalty tier", "description": "The customer's loyalty tier, in lower case", "examples": ["bronze", "silver", "gold", "platinum"] }
  }
}`)

var loyaltyValidateRedemptionOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["valid"],
  "properties": {
    "valid": { "type": "boolean", "title": "Allowed", "description": "False refuses to take the points and shows the reason" },
    "reason": { "type": "string", "title": "Reason", "description": "Why not. The cashier reads it, or whoever takes the points off" }
  }
}`)

var salesCreditCheckInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["customer_id", "order_total", "credit_limit", "open_balance"],
  "properties": {
    "customer_id": { "type": "string", "title": "Customer", "minLength": 1, "description": "Who would owe the money" },
    "order_total": { "type": "number", "title": "Amount", "minimum": 0, "description": "What the order or the invoice comes to, or what a sale puts on the customer's account, in the company's currency" },
    "credit_limit": { "type": "number", "title": "Credit limit", "minimum": 0, "description": "The most the customer may owe, in the company's currency. 0 for a customer without a limit" },
    "has_credit_limit": { "type": "boolean", "title": "Has a limit", "description": "False for a customer without a limit. Without a rule their orders and invoices pass, and the till sells them nothing on account" },
    "open_balance": { "type": "number", "title": "Owes now", "minimum": 0, "description": "What the customer owes. For an order, with their confirmed orders that are not invoiced yet" },
    "available_credit": { "type": "number", "title": "Credit left", "description": "The limit less what they owe. Without a limit it is 0 less what they owe at the till, and as good as endless for an order or an invoice" },
    "risk_tier": { "type": "string", "title": "Risk", "enum": ["low", "medium", "high"], "description": "high when they owe 85% of their limit or more, or are of the type high_risk or delinquent. low for the types wholesale and preferred. Else medium" },
    "overdue_days": { "type": "number", "title": "Days overdue", "minimum": 0, "description": "How many days their longest unpaid invoice is past its due date. 0 when none is late" }
  }
}`)

var salesCreditCheckOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["approved", "limit_remaining"],
  "properties": {
    "approved": { "type": "boolean", "title": "Approved", "description": "False refuses the charge at the till. An order waits for approval and an invoice for a supervisor, or they are refused if Settings, Sales & CRM says so" },
    "limit_remaining": { "type": "number", "title": "Credit left", "description": "What the customer can still have. It is shown when the answer is no. 0 shows the limit less what they owe" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Why not. The cashier reads it, and so does whoever approves the order" }
  }
}`)

var promotionsApplyInputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "cart_total": { "type": "number", "title": "Cart total", "minimum": 0, "description": "What the goods cost, before discounts and without gift cards" },
    "channel": { "type": "string", "title": "Channel", "enum": ["pos", "web", "wholesale", "api"], "description": "pos for a sale at the till, web for an order from the online page. The others come from the promotion test and from integrations of your own" },
    "customer_group": { "type": "string", "title": "Customer group", "description": "The name of the customer's group as you wrote it. Empty without one", "examples": ["VIP"] },
    "customer_group_id": { "type": "string", "title": "Group record", "description": "The record of the customer's group. The customer group is its name, which is easier to compare" },
    "customer_id": { "type": "string", "title": "Customer", "description": "Who buys. Empty for a walk-in customer" },
    "item_count": { "type": "number", "title": "Lines", "minimum": 0, "description": "The number of lines in the cart" },
    "items": {
      "type": "array",
      "title": "Cart lines",
      "description": "The lines of the cart. A cell can look for a product among them",
      "items": {
        "type": "object",
        "required": ["product_id", "quantity", "unit_price"],
        "properties": {
          "product_id": { "type": "string", "title": "Product", "description": "The product on the line" },
          "variant_id": { "type": "string", "title": "Variant", "description": "The variant on the line. Empty for a product without variants" },
          "sku": { "type": "string", "title": "SKU", "description": "The SKU of the product" },
          "name": { "type": "string", "title": "Name", "description": "The name of the product" },
          "quantity": { "type": "number", "title": "Quantity", "exclusiveMinimum": 0, "description": "How many units the line has" },
          "unit_price": { "type": "number", "title": "Unit price", "minimum": 0, "description": "What one unit costs before discounts" }
        }
      }
    },
    "coupons": { "type": "array", "title": "Coupon codes", "items": { "type": "string" }, "description": "The coupon codes that were entered, in capital letters" }
  }
}`)

var promotionsApplyOutputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "max_total_discount_pct": { "type": "number", "title": "Highest discount", "minimum": 0, "description": "The most the promotions may take off together, in percent of the cart. Leave it empty for 50" },
    "auto_apply": { "type": "boolean", "title": "Without a code", "description": "False gives only the promotions whose own coupon code was entered. Leave it empty to give every promotion that fits" }
  }
}`)

var posCheckoutValidateInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["item_count", "cart_total", "payment_method"],
  "properties": {
    "item_count": { "type": "number", "title": "Lines", "minimum": 0, "description": "The number of lines in the cart" },
    "cart_total": { "type": "number", "title": "Left to pay", "description": "What is left to pay after gift cards, points, store credit and what was paid before" },
    "payment_method": { "type": "string", "title": "Payment method", "description": "How the sale is paid: split when it is paid in more than one way", "examples": ["cash", "card", "account_credit", "split"] },
    "payment_methods": { "type": "array", "title": "All payment methods", "items": { "type": "string" }, "description": "Every way the sale is paid, gift cards and points included, such as cash and card" },
    "payment_amounts": {
      "type": "object",
      "title": "Paid by method",
      "description": "What each way to pay brings in, 0 for one that is not used",
      "properties": {
        "cash": { "type": "number", "title": "Cash", "description": "What is paid in cash, without the change" },
        "card": { "type": "number", "title": "Card", "description": "What is paid by card" },
        "mobile_payment": { "type": "number", "title": "Mobile payment", "description": "What is paid by phone" },
        "bank_transfer": { "type": "number", "title": "Bank transfer", "description": "What is paid by bank transfer" },
        "check": { "type": "number", "title": "Check", "description": "What is paid by check" },
        "account_credit": { "type": "number", "title": "On account", "description": "What goes on the customer's account" },
        "store_credit": { "type": "number", "title": "Store credit", "description": "What is taken from the customer's store credit" },
        "gift_card": { "type": "number", "title": "Gift card", "description": "What is taken from gift cards" },
        "loyalty_points": { "type": "number", "title": "Loyalty points", "description": "What the points that are spent are worth in money" },
        "exchange_credit": { "type": "number", "title": "Exchange credit", "description": "What goods brought back in the same visit are worth" },
        "prepaid_order": { "type": "number", "title": "Paid before", "description": "What was paid for the order before it came to the till" }
      }
    },
    "amount_received": { "type": "number", "title": "Cash received", "minimum": 0, "description": "The cash handed over. For any other way to pay, what the sale comes to" },
    "customer_id": { "type": "string", "title": "Customer", "description": "Who buys. Empty for a walk-in customer" },
    "channel": { "type": "string", "title": "Channel", "enum": ["pos", "web", "wholesale", "api"], "description": "pos for a sale at the till, web for an order from the online page. Orders of the order desk are paid by deposits and invoices, not by this rule" }
  }
}`)

var posCheckoutValidateOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["valid"],
  "properties": {
    "valid": { "type": "boolean", "title": "Allowed", "description": "False refuses the sale, and the cashier reads the reason. A sale the till made offline is kept, and the people who approve at the till are told" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Why the sale is refused, for the cashier" }
  }
}`)

var posReturnPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["sale_age_days", "reason"],
  "properties": {
    "sale_age_days": { "type": "number", "title": "Age of sale", "minimum": 0, "description": "Days from the day of the sale to the day of the return" },
    "reason": { "type": "string", "title": "Reason", "description": "The reason as it was chosen or typed, such as Damaged in transit; change_of_mind for a changed mind. The reason code is easier to compare" },
    "reason_code": { "type": "string", "title": "Reason code", "description": "The reason in one word; other for a text somebody typed", "examples": ["change_of_mind", "wrong_item", "defective", "damaged", "not_as_described", "other"] },
    "item_count": { "type": "number", "title": "Lines", "minimum": 0, "description": "How many lines of the sale come back" },
    "return_value": { "type": "number", "title": "Value", "minimum": 0, "description": "What the goods that come back were sold for, before tax, in the currency of the sale" },
    "return_window_days": { "type": "number", "title": "Return window", "minimum": 1, "description": "Settings → POS: a sale older than this cannot be returned" },
    "return_fee_free_days": { "type": "number", "title": "Fee-free days", "minimum": 0, "description": "Settings → POS: change-of-mind returns within these days pay no fee" },
    "return_change_of_mind_fee_pct": { "type": "number", "title": "Changed-mind fee", "minimum": 0, "maximum": 100, "description": "Settings → POS: restocking fee for a later change-of-mind return, in percent" }
  }
}`)

var posReturnPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "restocking_fee_pct"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False refuses the return. When it would be allowed for a newer sale, a supervisor can still let it through" },
    "restocking_fee_pct": { "type": "number", "title": "Restocking fee", "minimum": 0, "description": "Kept from what is given back, in percent. Only a manager can lower it" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Why not, for whoever takes the goods back" }
  }
}`)

var approvalRouteInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["entity_type", "amount", "requester_role"],
  "properties": {
    "entity_type": {
      "type": "string",
      "title": "Kind of record",
      "description": "What is sent for approval",
      "examples": [
        "purchase_order", "expense", "leave_request", "payroll_run", "stock_count", "stock_adjustment", "timesheet", "sales_order",
        "customer_credit_limit", "journal_entry", "budget", "supplier_bill", "supplier_payment", "customer_refund"
      ]
    },
    "entity_id": { "type": "string", "title": "Record", "description": "The record that is sent. Its page shows what this rule decided. Empty for goods set aside at the till" },
    "amount": {
      "type": "number",
      "title": "Amount",
      "minimum": 0,
      "description": "Its value in the company's currency: the total of an order, a bill or a budget, the hours of a timesheet, the working days of a leave request"
    },
    "requester_role": { "type": "string", "title": "Role", "description": "The role of whoever sends it" }
  }
}`)

var approvalRouteOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["auto_approve", "primary_approver_role"],
  "properties": {
    "auto_approve": { "type": "boolean", "title": "No approval needed", "description": "True lets the record go on at once, and nobody is asked" },
    "primary_approver_role": { "type": "string", "title": "Approver role", "description": "Everybody with this role finds the record in the Approvals inbox, and one of them decides. A built-in role or one of your own" },
    "secondary_approver_role": { "type": "string", "title": "Second role", "description": "Another role that may decide instead" }
  }
}`)

var posSessionOpenInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["opening_float", "cashier_role"],
  "properties": {
    "register_id": { "type": "string", "title": "Register", "description": "The register that is opened" },
    "cashier_id": { "type": "string", "title": "Cashier", "description": "The employee who opens it" },
    "opening_float": { "type": "number", "title": "Opening float", "description": "The cash that is in the drawer at the start" },
    "cashier_role": { "type": "string", "title": "Role", "description": "The role of whoever opens it" },
    "opening_float_approval_above": { "type": "number", "title": "Float limit", "minimum": 0, "description": "Settings → POS: a cashier opening with more needs a supervisor (0: never)" }
  }
}`)

var posSessionOpenOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed", "require_manager"],
  "properties": {
    "allowed": { "type": "boolean", "title": "Allowed", "description": "False keeps the register closed and shows the reason" },
    "require_manager": { "type": "boolean", "title": "Ask a manager", "description": "True opens the register only once a manager has approved it at the till" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Why, for the cashier: when the register stays closed and when a manager is asked for" }
  }
}`)

var posSessionCloseInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["counted_cash", "expected_cash"],
  "properties": {
    "session_id": { "type": "string", "title": "Session", "description": "The till session that is closed. Its page shows what this rule decided" },
    "counted_cash": { "type": "number", "title": "Counted cash", "description": "The cash somebody counted in the drawer" },
    "expected_cash": { "type": "number", "title": "Expected cash", "description": "The cash that should be in the drawer: the opening float, cash sales and refunds, and what was put in or taken out" },
    "variance": { "type": "number", "title": "Difference", "description": "Counted cash less expected cash: below 0 when some is missing" },
    "shortage": { "type": "number", "title": "Missing cash", "minimum": 0, "description": "Cash missing from the drawer (0 when it is over)" },
    "cashier_role": { "type": "string", "title": "Role", "description": "The role of the person who closes the till" },
    "recount_confirmed": { "type": "boolean", "title": "Counted twice", "description": "True once the drawer was counted a second time" },
    "forced": { "type": "boolean", "title": "Closed by force", "description": "True when a manager or supervisor closes somebody else's till" },
    "drawer_counted": { "type": "boolean", "title": "Drawer counted", "description": "False when a till is closed without a count: the counted cash then equals the expected cash" },
    "variance_reason_threshold": { "type": "number", "title": "Note limit", "minimum": 0, "description": "Settings → POS: a difference above this needs a note" },
    "variance_approval_threshold": { "type": "number", "title": "Approval limit", "minimum": 0, "description": "Settings → POS: a difference above this needs a supervisor" }
  }
}`)

var posSessionCloseOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["variance_action", "require_recount"],
  "properties": {
    "variance_action": { "type": "string", "title": "What happens", "enum": ["allow", "warn", "block"], "description": "allow closes the till. warn closes it too, and in your own version the reason is shown and kept with the session. block: another person who may approve till sessions has to approve" },
    "require_recount": { "type": "boolean", "title": "Count again", "description": "True keeps the till open until the drawer was counted a second time" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Why, for whoever closes the till" }
  }
}`)

var posOverringPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["amount", "cashier_role", "operation"],
  "properties": {
    "amount": { "type": "number", "title": "Amount", "minimum": 0, "description": "What a voided sale or a removed line comes to, what new prices typed at the till take off, or what every other discount given by hand takes off" },
    "cashier_role": { "type": "string", "title": "Role", "description": "The role of whoever does it" },
    "operation": { "type": "string", "title": "What is done", "enum": ["void", "price_override", "discount"], "description": "void for a voided sale or a removed line, price_override for a new price typed at the till, discount for every other discount given by hand" },
    "void_pin_above_cashier": { "type": "number", "title": "Cashier void limit", "minimum": 0, "description": "Settings → POS: a cashier's void above this needs a manager PIN" },
    "void_pin_above_supervisor": { "type": "number", "title": "Supervisor void limit", "minimum": 0, "description": "Settings → POS: a supervisor's void above this needs a manager PIN" },
    "price_override_pin_above": { "type": "number", "title": "Price cut limit", "minimum": 0, "description": "Settings → POS: a cashier's price cut above this needs a manager PIN, once the limit is saved there" }
  }
}`)

var posOverringPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["requires_manager_pin"],
  "properties": {
    "requires_manager_pin": { "type": "boolean", "title": "Ask a manager", "description": "True when somebody else has to approve it with their PIN" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Shown to the cashier and to whoever approves it" }
  }
}`)

var salesDiscountApprovalInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["discount_pct", "role", "sale_total"],
  "properties": {
    "discount_pct": { "type": "number", "title": "Discount", "minimum": 0, "description": "The discount given by hand in percent, or the largest one on a line when that is more. Promotions do not count" },
    "role": { "type": "string", "title": "Role", "description": "The role of whoever gives the discount", "examples": ["cashier", "supervisor", "manager"] },
    "role_limit_pct": { "type": "number", "title": "Own limit", "minimum": 0, "maximum": 100, "description": "The largest discount this person may give alone: their role's, or the one in Settings → POS. 100 for an administrator" },
    "sale_total": { "type": "number", "title": "Total", "minimum": 0, "description": "What the sale, order or invoice comes to after the discount, in the company's currency" }
  }
}`)

var salesDiscountApprovalOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["requires_manager", "auto_approve"],
  "properties": {
    "requires_manager": { "type": "boolean", "title": "Ask a manager", "description": "True when somebody else has to approve the discount, within this person's limit too: a sale and an order wait for them, and an invoice is issued by a manager who did not write it" },
    "auto_approve": { "type": "boolean", "title": "No approval needed", "description": "True when nobody has to approve it, over this person's limit too" },
    "rejection_reason": { "type": "string", "title": "Reason", "description": "Shown to whoever gives the discount and to whoever approves it" }
  }
}`)
