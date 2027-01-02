package workflow

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const businessRuleType = "business-rule"

// isVipOrBusinessExpr: VIP is a customer's status, not a type. The customer
// form offers the types individual and business; an import or the API may
// write wholesale or preferred, which the credit check knows as well.
const isVipOrBusinessExpr = `(has(input.status) && input.status == "vip") || (has(input.customer_type) && input.customer_type in ["business", "wholesale", "preferred"])`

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
	const entityTotal = "{{entity.total}}"
	const entityCurrency = "{{entity.currency}}"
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
			"When a sale totals [[limit]] or more, alert the supervisors and open a verification task for payment and fulfillment review.",
			"dollar-sign", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a sale is completed", "sale.created"),
				condition("is_high_value", "Sale total at least [[limit]]?", "total != null && total >= [[limit]]", col(1), rowMain),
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
			}).with(amountSetting("limit", "High value from", "A sale of this amount or more is checked.", 1000)),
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
		erpEventFlow("erp-price-under-minimum", "Price under your minimum: stop and check",
			"When a product's price changes, ask the company's minimum price rule about it. If it may not be sold at that price, alert the supervisors and open a task to correct it before the till has to stop a sale.",
			"tag", "catalog",
			[]builtinNodeSpec{
				eventTrigger("When a product's price changes", "product.price_changed"),
				businessRule("price_rule", "Ask the minimum price rule", "pricing.min_price_guard",
					map[string]any{
						"min_price":   "{{entity.min_price}}",
						"final_price": "{{entity.new_price}}",
						"quantity":    1,
					}, col(1), rowMain),
				conditionOn("may_be_sold", "May it be sold at this price?", "output.allowed == true", "{{node.price_rule.outputs}}", col(2), rowMain),
				alertRole("alert_supervisors", "Alert supervisors", roleSupervisor,
					"Too low: {{entity.name}} at {{entity.new_price}}",
					"{{entity.name}} ({{entity.sku}}) now sells at {{entity.new_price}}. Your minimum price rule does not allow less than {{node.price_rule.outputs.output.floor_price}}, so the till will stop its sale.",
					col(3), rowBottom),
				task("correct_price", "Correct the price",
					"Correct the price of {{entity.name}}",
					"{{entity.name}} ({{entity.sku}}) went from {{entity.old_price}} to {{entity.new_price}}. The lowest price your rule allows is {{node.price_rule.outputs.output.floor_price}}.",
					"high", col(4), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "price_rule"),
				wire("price_rule", "may_be_sold"),
				branch("may_be_sold", "false", "alert_supervisors"),
				wire("alert_supervisors", "correct_price"),
			}),
		// No rule is asked: the request put itself to the company's rule before it
		// was submitted. One the rule refuses is never submitted, and one it
		// approves by itself never waits.
		erpEventFlow("erp-rma-eligibility-triage", "Return request: review it in time",
			"When a customer asks to send goods back and somebody has to decide, open a task to review the request. When it is urgent, alert the supervisors first.",
			"rotate-ccw", "rma",
			[]builtinNodeSpec{
				eventTrigger("When a return request is submitted", "rma.submitted"),
				condition("is_urgent", "Is it urgent?", `has(input.priority) && input.priority in ["high", "urgent"]`, col(1), rowMain),
				alertRole("alert_supervisors", "Alert supervisors", roleSupervisor,
					"Urgent return request: {{entity.request_number}}",
					"{{entity.request_number}} waits for a decision. Your return rule let it through, and the request shows the fee and the outcome the rule gives.",
					col(2), rowTop),
				task("urgent_review", "Review it today",
					"Decide on return request {{entity.request_number}} today",
					"Approve or decline {{entity.request_number}}. The request shows the fee and the outcome your return rule gives.",
					"urgent", col(3), rowTop),
				task("review", "Review task",
					"Decide on return request {{entity.request_number}}",
					"Approve or decline {{entity.request_number}}. The request shows the fee and the outcome your return rule gives.",
					"normal", col(2), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "is_urgent"),
				branch("is_urgent", "true", "alert_supervisors"),
				wire("alert_supervisors", "urgent_review"),
				branch("is_urgent", "false", "review"),
			}),
		// No rule is asked: the subscriptions ask theirs about every unpaid
		// invoice each day, and a failed payment alone does not hold its facts.
		erpEventFlow("erp-payment-failed-dunning", "Payment failed: follow up",
			"When a customer's payment fails, alert the company admins and open a task to ask for the money again.",
			"alert-triangle", "finance",
			[]builtinNodeSpec{
				eventTrigger("When a payment fails", "payment.failed"),
				condition("from_customer", "Is it a customer's payment?", `has(input.direction) && input.direction == "in"`, col(1), rowMain),
				alertRole("alert_payment_failed", "Alert company admins", roleCompanyAdmin,
					"Payment failed: {{entity.amount}} {{entity.currency}}",
					"Payment {{entity.payment_number}} for {{entity.reference_number}} failed. A task was opened to ask the customer again.",
					col(2), rowTop),
				task("dunning_task", "Follow-up task",
					"Ask again for {{entity.amount}} {{entity.currency}}",
					"Payment {{entity.payment_number}} ({{entity.payment_method}}) for {{entity.reference_number}} failed. Contact the customer and agree on another way to pay.",
					"high", col(3), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "from_customer"),
				branch("from_customer", "true", "alert_payment_failed"),
				wire("alert_payment_failed", "dunning_task"),
			}),
		erpEventFlow("erp-vip-customer-welcome", "VIP & business customer onboarding",
			"When a VIP or business customer is created, open a dedicated onboarding task and notify admins; other customers receive a standard supervisor notice.",
			"award", "customers",
			[]builtinNodeSpec{
				eventTrigger("When a customer is created", "customer.created"),
				condition("is_vip", "VIP or business customer?", isVipOrBusinessExpr, col(1), rowMain),
				task("vip_task", "Assign VIP onboarding",
					"Onboard {{entity.name}}",
					"Verify tax exemption, price list, payment terms, and credit limit for {{entity.name}} ({{entity.customer_number}}).",
					"high", col(2), rowTop),
				notifyRole("notify_vip_admins", "Notify company admins", roleCompanyAdmin,
					"New VIP or business customer: {{entity.name}}",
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
		erpEventFlow("erp-ticket-sla-triage", "Support ticket: apply the SLA rule",
			"When a support ticket is opened, ask the company's support SLA rule for its response and resolution targets. Tickets due within 4 hours alert the supervisors with an urgent task; others open a standard SLA task.",
			"life-buoy", "tickets",
			[]builtinNodeSpec{
				eventTrigger("When a support ticket is opened", "ticket.created"),
				businessRule("sla_rule", "Ask the support SLA rule", "support.sla_policy",
					map[string]any{
						"priority":      "{{entity.priority}}",
						"category":      "{{entity.category}}",
						"customer_tier": "{{entity.customer_tier}}",
						"channel":       "{{entity.channel}}",
					}, col(1), rowMain),
				conditionOn("is_urgent_sla", "Due within 4 hours?", "has(output.resolution_hours) && output.resolution_hours <= 4", "{{node.sla_rule.outputs}}", col(2), rowMain),
				alertRole("alert_sla_supervisors", "Alert supervisors", roleSupervisor,
					"Urgent SLA ticket: {{entity.ticket_number}}",
					"{{entity.subject}} ({{entity.ticket_number}}) has a {{node.sla_rule.outputs.output.first_response_hours}}h first-reply target and {{node.sla_rule.outputs.output.resolution_hours}}h resolution SLA.",
					col(3), rowTop),
				task("urgent_sla_task", "Respond immediately",
					"Urgent SLA: reply to {{entity.ticket_number}}",
					"Ticket {{entity.ticket_number}} ({{entity.subject}}) must be answered within {{node.sla_rule.outputs.output.first_response_hours}}h and resolved within {{node.sla_rule.outputs.output.resolution_hours}}h.",
					"urgent", col(4), rowTop),
				task("standard_sla_task", "Track ticket SLA",
					"Resolve ticket {{entity.ticket_number}}",
					"Ticket {{entity.ticket_number}} ({{entity.subject}}) has a {{node.sla_rule.outputs.output.resolution_hours}}h resolution target.",
					"normal", col(3), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "sla_rule"),
				wire("sla_rule", "is_urgent_sla"),
				branch("is_urgent_sla", "true", "alert_sla_supervisors"),
				wire("alert_sla_supervisors", "urgent_sla_task"),
				branch("is_urgent_sla", "false", "standard_sla_task"),
			}),
		erpEventFlow("erp-po-policy-check", "Purchase order: check the purchasing rule",
			"When a purchase order is submitted, ask the company's purchase order rule. Orders that need a quotation or are refused alert the company admins and open a procurement review task.",
			"clipboard-check", "purchasing",
			[]builtinNodeSpec{
				eventTrigger("When a purchase order is submitted", "purchase_order.submitted"),
				businessRule("po_rule", "Ask the purchase order rule", "purchasing.po_policy",
					map[string]any{
						"total_amount": entityTotal,
						"currency":     entityCurrency,
						"vendor_id":    "{{entity.supplier_id}}",
					}, col(1), rowMain),
				conditionOn("needs_rfq_or_review", "Needs a quotation or review?", "(has(output.requires_rfq) && output.requires_rfq == true) || (has(output.allowed) && output.allowed == false)", "{{node.po_rule.outputs}}", col(2), rowMain),
				alertRole("alert_po_admins", "Alert company admins", roleCompanyAdmin,
					"Purchase order needs review: {{entity.order_number}}",
					"Purchase order {{entity.order_number}} ({{entity.total}} {{entity.currency}}) was flagged by your purchase order rule ({{node.po_rule.outputs.output.reason}}).",
					col(3), rowTop),
				task("po_review_task", "Review purchase order",
					"Verify quotes for {{entity.order_number}}",
					"Confirm supplier quotation and policy compliance for purchase order {{entity.order_number}} ({{entity.total}} {{entity.currency}}).",
					"high", col(4), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "po_rule"),
				wire("po_rule", "needs_rfq_or_review"),
				branch("needs_rfq_or_review", "true", "alert_po_admins"),
				wire("alert_po_admins", "po_review_task"),
			}),
		erpEventFlow("erp-credit-note-policy-check", "Credit note: check the credit note rule",
			"When a customer credit note is issued, ask the company's credit note rule. Credit notes that need supervisor review alert the company admins and open an audit task.",
			"file-minus", "finance",
			[]builtinNodeSpec{
				eventTrigger("When a credit note is issued", "credit_note.issued"),
				businessRule("cn_rule", "Ask the credit note rule", "finance.credit_note_policy",
					map[string]any{
						"party_type":         "customer",
						"credit_amount":      entityTotal,
						"days_since_invoice": 0,
						"currency":           entityCurrency,
					}, col(1), rowMain),
				conditionOn("needs_cn_review", "Needs supervisor review?", "(has(output.requires_approval) && output.requires_approval == true) || (has(output.allowed) && output.allowed == false)", "{{node.cn_rule.outputs}}", col(2), rowMain),
				alertRole("alert_cn_admins", "Alert company admins", roleCompanyAdmin,
					"Credit note flagged: {{entity.invoice_number}}",
					"Credit note {{entity.invoice_number}} for {{entity.total}} {{entity.currency}} was flagged by your credit note rule ({{node.cn_rule.outputs.output.reason}}).",
					col(3), rowTop),
				task("cn_audit_task", "Audit credit note",
					"Audit credit note {{entity.invoice_number}}",
					"Verify supporting invoice and reason for credit note {{entity.invoice_number}} ({{entity.total}} {{entity.currency}}).",
					"high", col(4), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "cn_rule"),
				wire("cn_rule", "needs_cn_review"),
				branch("needs_cn_review", "true", "alert_cn_admins"),
				wire("alert_cn_admins", "cn_audit_task"),
			}),
		erpEventFlow("erp-expense-policy-triage", "Expense: follow the expense rule",
			"When an expense is submitted, ask the company's expense rule. Claims that need a receipt open a receipt-check task and alert the company admins.",
			"receipt", "finance",
			[]builtinNodeSpec{
				eventTrigger("When an expense is submitted", "expense.submitted"),
				businessRule("expense_rule", "Ask the expense rule", "finance.expense_policy",
					map[string]any{
						"category":    "{{entity.category}}",
						"amount":      "{{entity.amount}}",
						"has_receipt": false,
					}, col(1), rowMain),
				conditionOn("needs_receipt_check", "Receipt required by rule?", "has(output.requires_receipt) && output.requires_receipt == true", "{{node.expense_rule.outputs}}", col(2), rowMain),
				alertRole("alert_expense_admins", "Alert company admins", roleCompanyAdmin,
					"Receipt check needed: {{entity.amount}}",
					"A {{entity.category}} expense of {{entity.amount}} requires a receipt under your expense rule ({{node.expense_rule.outputs.output.reason}}).",
					col(3), rowTop),
				task("expense_receipt_task", "Verify expense receipt",
					"Check receipt for {{entity.category}} expense ({{entity.amount}})",
					"Confirm the receipt is attached and matches the {{entity.category}} expense of {{entity.amount}} before approving.",
					"high", col(4), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "expense_rule"),
				wire("expense_rule", "needs_receipt_check"),
				branch("needs_receipt_check", "true", "alert_expense_admins"),
				wire("alert_expense_admins", "expense_receipt_task"),
			}),
	}
}
