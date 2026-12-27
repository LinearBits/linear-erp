package catalog

import "encoding/json"

var pricingResolveInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["product_id", "quantity"],
  "properties": {
    "product_id": { "type": "string", "minLength": 1 },
    "variant_id": { "type": "string" },
    "quantity": { "type": "number", "exclusiveMinimum": 0 },
    "customer_id": { "type": "string" },
    "customer_group_id": { "type": "string" },
    "channel": { "type": "string", "enum": ["pos", "web", "wholesale", "api"] },
    "region": { "type": "string" },
    "price_list_id": { "type": "string" }
  }
}`)

var pricingResolveOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["product_id", "final_price", "price_source", "line_total"],
  "properties": {
    "product_id": { "type": "string" },
    "variant_id": { "type": "string" },
    "base_price": { "type": "number" },
    "final_price": { "type": "number", "minimum": 0 },
    "price_source": { "type": "string" },
    "quantity": { "type": "number" },
    "line_total": { "type": "number", "minimum": 0 }
  }
}`)

var promotionsStackPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["promo_count"],
  "properties": {
    "promo_count": { "type": "number", "minimum": 0 },
    "has_exclusive": { "type": "boolean" },
    "total_discount_pct": { "type": "number", "minimum": 0 }
  }
}`)

var promotionsStackPolicyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["allowed"],
  "properties": {
    "allowed": { "type": "boolean" },
    "rejection_reason": { "type": "string" }
  }
}`)

var loyaltyCalculateInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["amount", "customer_id"],
  "properties": {
    "customer_id": { "type": "string", "minLength": 1 },
    "amount": { "type": "number", "minimum": 0 },
    "customer_tier": { "type": "string" },
    "channel": { "type": "string", "enum": ["pos", "web", "wholesale", "api"] }
  }
}`)

var loyaltyCalculateOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["points_earned", "multiplier", "tier"],
  "properties": {
    "points_earned": { "type": "number", "minimum": 0 },
    "multiplier": { "type": "number", "minimum": 0 },
    "tier": { "type": "string" }
  }
}`)

var loyaltyValidateRedemptionInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["customer_id", "points_to_redeem", "points_balance"],
  "properties": {
    "customer_id": { "type": "string", "minLength": 1 },
    "points_to_redeem": { "type": "number", "exclusiveMinimum": 0 },
    "points_balance": { "type": "number", "minimum": 0 },
    "redemption_value": { "type": "number", "minimum": 0 },
    "customer_tier": { "type": "string" }
  }
}`)

var loyaltyValidateRedemptionOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["valid"],
  "properties": {
    "valid": { "type": "boolean" },
    "reason": { "type": "string" }
  }
}`)

var salesCreditCheckInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["customer_id", "order_total", "credit_limit", "open_balance"],
  "properties": {
    "customer_id": { "type": "string", "minLength": 1 },
    "order_total": { "type": "number", "minimum": 0 },
    "credit_limit": { "type": "number", "minimum": 0 },
    "open_balance": { "type": "number", "minimum": 0 },
    "available_credit": { "type": "number" },
    "risk_tier": { "type": "string", "enum": ["low", "medium", "high"] }
  }
}`)

var salesCreditCheckOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["approved", "limit_remaining"],
  "properties": {
    "approved": { "type": "boolean" },
    "limit_remaining": { "type": "number" },
    "rejection_reason": { "type": "string" }
  }
}`)

var promotionsApplyInputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "cart_total": { "type": "number", "minimum": 0 },
    "channel": { "type": "string", "enum": ["pos", "web", "wholesale", "api"] },
    "customer_group_id": { "type": "string" },
    "customer_id": { "type": "string" },
    "item_count": { "type": "number", "minimum": 0 },
    "items": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["product_id", "quantity", "unit_price"],
        "properties": {
          "product_id": { "type": "string" },
          "variant_id": { "type": "string" },
          "quantity": { "type": "number", "exclusiveMinimum": 0 },
          "unit_price": { "type": "number", "minimum": 0 }
        }
      }
    },
    "coupons": { "type": "array", "items": { "type": "string" } }
  }
}`)

var promotionsApplyOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["cart_total", "total_discount", "final_total"],
  "properties": {
    "items": { "type": "array" },
    "applied_promotions": { "type": "array" },
    "total_discount": { "type": "number", "minimum": 0 },
    "cart_total": { "type": "number", "minimum": 0 },
    "final_total": { "type": "number", "minimum": 0 },
    "max_total_discount_pct": { "type": "number", "minimum": 0 },
    "auto_apply": { "type": "boolean" }
  }
}`)

var posCheckoutValidateInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["item_count", "cart_total", "payment_method"],
  "properties": {
    "item_count": { "type": "number", "minimum": 0 },
    "cart_total": { "type": "number" },
    "payment_method": { "type": "string" },
    "amount_received": { "type": "number", "minimum": 0 },
    "customer_id": { "type": "string" },
    "channel": { "type": "string", "enum": ["pos", "web", "wholesale", "api"] }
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
    "reason": { "type": "string" },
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
    "variance_reason_threshold": { "type": "number", "minimum": 0, "description": "Settings → POS: a difference above this needs a note" },
    "variance_approval_threshold": { "type": "number", "minimum": 0, "description": "Settings → POS: a difference above this needs a supervisor" }
  }
}`)

var posSessionCloseOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["variance_action", "require_recount"],
  "properties": {
    "variance_action": { "type": "string", "enum": ["allow", "warn", "block"] },
    "require_recount": { "type": "boolean" },
    "rejection_reason": { "type": "string" }
  }
}`)

var posOverringPolicyInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["amount", "cashier_role", "operation"],
  "properties": {
    "amount": { "type": "number", "minimum": 0 },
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
    "requires_manager_pin": { "type": "boolean" },
    "rejection_reason": { "type": "string" }
  }
}`)

var salesDiscountApprovalInputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["discount_pct", "role", "sale_total"],
  "properties": {
    "discount_pct": { "type": "number", "minimum": 0 },
    "role": { "type": "string" },
    "sale_total": { "type": "number", "minimum": 0 }
  }
}`)

var salesDiscountApprovalOutputSchema = json.RawMessage(`{
  "type": "object",
  "required": ["requires_manager", "auto_approve"],
  "properties": {
    "requires_manager": { "type": "boolean" },
    "auto_approve": { "type": "boolean" },
    "rejection_reason": { "type": "string" }
  }
}`)
