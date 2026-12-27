package workflow

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const businessRuleType = "business-rule"

// businessRule invokes a published ERP decision table (or its inherited
// platform default) so a workflow branches on live company rules instead of
// hardcoded thresholds.
func businessRule(id, name, ruleKey string, input map[string]any, x, y float64) builtinNodeSpec {
	set := map[string]any{"ruleKey": ruleKey}
	if len(input) > 0 {
		set["input"] = input
	}
	return builtinNodeSpec{ID: id, Name: name, Type: businessRuleType, X: x, Y: y, Set: set}
}

// erpRuleDrivenTemplateSpecs ships ready-to-run commerce, POS, online-order,
// return-triage, payment-dunning, and VIP-customer workflows powered by native
// business-rule decision tables where the trigger payload supplies the facts.
func erpRuleDrivenTemplateSpecs() []builtinTemplateSpec {
	return []builtinTemplateSpec{
		// The reorder rule decided before the event was sent: it is asked nothing
		// again here, its answer comes with the event.
		erpEventFlow("erp-low-stock-auto-po", "Low stock: follow the reorder rule",
			"The company's reorder rule says when stock is low, how much to order and how urgently. Open a task to order that quantity; when the rule calls it urgent, alert the supervisors first.",
			"shopping-cart", "inventory",
			[]builtinNodeSpec{
				eventTrigger("When stock is low", "stock.low"),
				condition("is_urgent", "Does the rule call it urgent?", `has(input.priority) && input.priority == "urgent"`, col(1), rowMain),
				alertRole("alert_purchasing", "Alert supervisors", roleSupervisor,
					"Order {{entity.name}} today",
					"{{entity.name}} ({{entity.sku}}) is down to {{entity.quantity}}, and the reorder rule calls it urgent. Quantity to order: {{entity.suggested_quantity}}.",
					col(2), rowTop),
				task("urgent_po_task", "Order it today",
					"Order {{entity.name}} today",
					"SKU {{entity.sku}} is at {{entity.quantity}}, with a reorder point of {{entity.min_level}}. Quantity to order: {{entity.suggested_quantity}}.",
					"urgent", col(3), rowTop),
				task("draft_po_task", "Order task",
					"Order {{entity.name}}",
					"SKU {{entity.sku}} is at {{entity.quantity}}, with a reorder point of {{entity.min_level}}. Quantity to order: {{entity.suggested_quantity}}.",
					"normal", col(2), rowBottom),
				notifyRole("notify_purchasing", "Notify supervisors", roleSupervisor,
					"{{entity.name}} is due for an order",
					"A task was opened to order {{entity.name}} ({{entity.sku}}). Quantity to order: {{entity.suggested_quantity}}.",
					col(3), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "is_urgent"),
				branch("is_urgent", "true", "alert_purchasing"),
				wire("alert_purchasing", "urgent_po_task"),
				branch("is_urgent", "false", "draft_po_task"),
				wire("draft_po_task", "notify_purchasing"),
			}),
		erpEventFlow("erp-high-value-sale-alert", "High-value sale check",
			"When a sale totals 1,000 or more, alert the supervisors and open a verification task for payment and fulfillment review.",
			"dollar-sign", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a sale is completed", "sale.created"),
				condition("is_high_value", "Sale total at least 1,000?", "total != null && total >= 1000", col(1), rowMain),
				alertRole("alert_high_value", "Alert supervisors", roleSupervisor,
					"High-value sale {{entity.invoice_number}}: {{entity.total}}",
					"Sale {{entity.invoice_number}} for {{entity.total}} {{entity.currency}} completed on {{entity.payment_method}}.",
					col(2), rowTop),
				task("verify_sale_task", "Review high-value sale",
					"Verify payment & fulfillment for {{entity.invoice_number}}",
					"Confirm tender settlement and dispatch readiness for high-value sale {{entity.invoice_number}} ({{entity.total}} {{entity.currency}}).",
					"high", col(3), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "is_high_value"),
				branch("is_high_value", "true", "alert_high_value"),
				wire("alert_high_value", "verify_sale_task"),
			}),
		erpEventFlow("erp-online-order-fulfillment", "Online order fulfillment handoff",
			"When a sales order is confirmed, create a pick-and-pack fulfillment task and notify supervisors so online and wholesale orders ship promptly.",
			"package", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a sales order is confirmed", "sales_order.confirmed"),
				condition("has_order_total", "Order ready to fulfill?", "total != null && total > 0", col(1), rowMain),
				task("fulfill_task", "Pick and pack order",
					"Fulfill order {{entity.order_number}} for {{entity.customer_name}}",
					"Order {{entity.order_number}} ({{entity.total}}) is confirmed. Pick, pack, and dispatch items.",
					"high", col(2), rowTop),
				notifyRole("notify_fulfillment", "Notify supervisors", roleSupervisor,
					"Confirmed order ready: {{entity.order_number}}",
					"A pick-and-pack fulfillment task was created for {{entity.customer_name}} ({{entity.order_number}}).",
					col(3), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "has_order_total"),
				branch("has_order_total", "true", "fulfill_task"),
				wire("fulfill_task", "notify_fulfillment"),
			}),
		erpEventFlow("erp-rma-eligibility-triage", "RMA eligibility triage",
			"When a return request (RMA) is submitted, evaluate the company's RMA eligibility decision table and either notify reviewers or flag the request for rejection review.",
			"rotate-ccw", "rma",
			[]builtinNodeSpec{
				eventTrigger("When an RMA is submitted", "rma.submitted"),
				businessRule("rma_rule", "Evaluate RMA eligibility", "rma.eligibility_policy",
					map[string]any{
						"days_since_purchase": 14,
						"total_amount":        "{{entity.total_amount}}",
						"reason_code":         "{{entity.reason}}",
					}, col(1), rowMain),
				conditionOn("rma_allowed", "Eligible under policy?", "output.allowed == true", "{{node.rma_rule.outputs}}", col(2), rowMain),
				task("rma_approve_task", "Process eligible RMA",
					"Review eligible RMA {{entity.request_number}}",
					"Eligibility policy approved intake (resolution: {{node.rma_rule.outputs.output.resolution}}, restocking fee: {{node.rma_rule.outputs.output.restocking_fee_pct}}%).",
					"normal", col(3), rowTop),
				alertRole("rma_flag_alert", "Flag ineligible RMA", roleSupervisor,
					"Ineligible RMA submitted: {{entity.request_number}}",
					"RMA eligibility policy flagged {{entity.request_number}} ({{node.rma_rule.outputs.output.reason}}). Review before approving.",
					col(3), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "rma_rule"),
				wire("rma_rule", "rma_allowed"),
				branch("rma_allowed", "true", "rma_approve_task"),
				branch("rma_allowed", "false", "rma_flag_alert"),
			}),
		erpEventFlow("erp-payment-failed-dunning", "Payment failed: dunning follow-up",
			"When a payment fails, evaluate the subscription dunning decision table, alert admins, and open a recovery task.",
			"alert-triangle", "subscriptions",
			[]builtinNodeSpec{
				eventTrigger("When a payment fails", "payment.failed"),
				businessRule("dunning_rule", "Evaluate dunning policy", "subscriptions.dunning_policy",
					map[string]any{
						"failed_attempts": 1,
						"days_overdue":    1,
						"plan_amount":     "{{entity.amount}}",
					}, col(1), rowMain),
				conditionOn("dunning_escalate", "Action needed?", `output.action != ""`, "{{node.dunning_rule.outputs}}", col(2), rowMain),
				alertRole("alert_payment_failed", "Alert admins", roleCompanyAdmin,
					"Payment failed: {{entity.amount}} {{entity.currency}}",
					"Dunning policy recommends action '{{node.dunning_rule.outputs.output.action}}' (reason: {{node.dunning_rule.outputs.output.reason}}).",
					col(3), rowTop),
				task("dunning_task", "Follow up failed payment",
					"Recover failed payment ({{entity.amount}} {{entity.currency}})",
					"Dunning policy suggested '{{node.dunning_rule.outputs.output.action}}'. Contact the customer to retry payment.",
					"high", col(4), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "dunning_rule"),
				wire("dunning_rule", "dunning_escalate"),
				branch("dunning_escalate", "true", "alert_payment_failed"),
				wire("alert_payment_failed", "dunning_task"),
			}),
		erpEventFlow("erp-vip-customer-welcome", "VIP & wholesale customer onboarding",
			"When a VIP or wholesale customer is created, open a dedicated onboarding task and notify admins; other customers receive a standard supervisor notice.",
			"award", "customers",
			[]builtinNodeSpec{
				eventTrigger("When a customer is created", "customer.created"),
				condition("is_vip", "VIP or wholesale customer?", `has(input.customer_type) && (input.customer_type == "vip" || input.customer_type == "wholesale" || input.customer_type == "preferred")`, col(1), rowMain),
				task("vip_task", "Assign VIP onboarding",
					"Onboard {{entity.customer_type}} customer {{entity.name}}",
					"Verify tax exemption, price list, payment terms, and credit limit for {{entity.name}} ({{entity.customer_number}}).",
					"high", col(2), rowTop),
				notifyRole("notify_vip_admins", "Notify company admins", roleCompanyAdmin,
					"New {{entity.customer_type}} customer: {{entity.name}}",
					"Dedicated onboarding task opened for {{entity.name}} ({{entity.customer_number}}).",
					col(3), rowTop),
				notifyRole("notify_std_customer", "Notify supervisors", roleSupervisor,
					"New customer: {{entity.name}}",
					"Customer {{entity.customer_number}} was created.",
					col(2), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "is_vip"),
				branch("is_vip", "true", "vip_task"),
				wire("vip_task", "notify_vip_admins"),
				branch("is_vip", "false", "notify_std_customer"),
			}),
	}
}
