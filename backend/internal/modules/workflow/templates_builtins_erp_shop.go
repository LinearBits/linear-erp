package workflow

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// foundOne holds after findWhere: the record is still as the filter said.
const foundOne = "size(items) > 0"

// recheck looks the run's own record up again, after a wait, in the status it
// had. The entity list filters on indexed fields only (id, status, ...).
func recheck(id, name, entityType, status string, x, y float64) builtinNodeSpec {
	return findWhere(id, name, entityType, map[string]any{"id": "{{entity.id}}", "status": status}, x, y)
}

// stillSo branches on what a recheck step found.
func stillSo(id, name, recheckID string, x, y float64) builtinNodeSpec {
	return conditionOn(id, name, foundOne, "{{node."+recheckID+".outputs}}", x, y)
}

// periodReport builds a report over the days from and to (YYYY-MM-DD, or an
// expression that yields one) instead of the last 30 days.
func periodReport(id, name, reportType string, limit any, from, to string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: generateReportType, X: x, Y: y,
		Set: map[string]any{"reportType": reportType, "limit": limit, "dateFrom": from, "dateTo": to}}
}

// daysFromToday is the calendar day n days from the run's day in the
// company's timezone; n may be a setting ("[[days]]").
func daysFromToday(n string) string {
	return `{{formatDate(dateAdd(date, ` + n + `, "days"), "2006-01-02")}}`
}

func scheduledFlow(id, name, description, icon, module string, nodes []builtinNodeSpec, edges []wftypes.Edge) builtinTemplateSpec {
	spec := erpEventFlow(id, name, description, icon, module, nodes, edges)
	spec.Trigger = wftypes.TriggerScheduled
	return spec
}

// erpShopTemplateSpecs are the till, the sales desk and the customers.
func erpShopTemplateSpecs() []builtinTemplateSpec {
	return []builtinTemplateSpec{
		erpEventFlow("erp-large-discount-check", "Large discount check",
			"When a discount is given at the till, one of [[percent]]% or more, or one over the cashier's limit, alerts the supervisors and opens a task to check it.",
			"percent", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a discount is given", "sale.discount.applied"),
				condition("is_large", "[[percent]]% or more, or over the limit?",
					"discount_pct >= [[percent]] || (has(input.over_limit) && input.over_limit == true)", col(1), rowMain),
				alertRole("alert_supervisors", "Alert the supervisors", roleSupervisor,
					"Large discount on {{entity.invoice_number}}: {{entity.discount_pct}}%",
					"{{entity.discount}} {{entity.currency}} was taken off sale {{entity.invoice_number}}. The customer paid {{entity.total}} {{entity.currency}} instead of {{entity.subtotal}}.",
					col(2), rowTop),
				task("check_task", "Discount check task",
					"Check the discount on {{entity.invoice_number}}",
					"Ask the cashier why {{entity.discount_pct}}% was given on {{entity.invoice_number}} and write the reason here. If it was a mistake, correct the sale.",
					"high", col(3), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "is_large"),
				branch("is_large", "true", "alert_supervisors"),
				wire("alert_supervisors", "check_task"),
			}).with(percentSetting("percent", "Large from", "A discount of this percent or more is checked.", 20)),
		erpEventFlow("erp-voided-sale-review", "Voided sale review",
			"When a sale of [[limit]] or more is voided, ask [[approver]] whether that was right; a no opens an investigation task and alerts the company admins.",
			"ban", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a sale is voided", "sale.voided"),
				condition("is_large", "[[limit]] or more?", "total >= [[limit]]", col(1), rowMain),
				approval("void_review", "Ask whether the void was right", "[[approver]]",
					"Was voiding {{entity.invoice_number}} right?",
					"{{entity.cashier_name}} voided sale {{entity.invoice_number}} for {{entity.total}} {{entity.currency}}. Approve if there was a good reason; reject to have it looked into.",
					col(2), rowTop),
				notifyUser("notify_cashier", "Tell the cashier", actingUser,
					"Void of {{entity.invoice_number}} accepted",
					"The void of {{entity.invoice_number}} for {{entity.total}} {{entity.currency}} was reviewed and accepted.",
					col(3), rowTop),
				task("investigate_task", "Investigation task",
					"Look into the void of {{entity.invoice_number}}",
					"The reviewer did not accept the void of {{entity.invoice_number}} ({{entity.total}} {{entity.currency}}, cashier {{entity.cashier_name}}). Check the goods, the cash in the drawer and the receipt copy.",
					"urgent", col(3), rowBottom),
				alertRole("alert_admins", "Alert the company admins", roleCompanyAdmin,
					"Void not accepted: {{entity.invoice_number}}",
					"The void of sale {{entity.invoice_number}} for {{entity.total}} {{entity.currency}} was not accepted. An investigation task was created.",
					col(4), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "is_large"),
				branch("is_large", "true", "void_review"),
				branch("void_review", "approved", "notify_cashier"),
				branch("void_review", "rejected", "investigate_task"),
				wire("investigate_task", "alert_admins"),
			}).with(
			amountSetting("limit", "Review from", "A voided sale of this amount or more is reviewed.", 500),
			roleSetting("approver", "Who reviews", "Who is asked whether the void was right.", roleSupervisor),
		),
		scheduledFlow("erp-daily-sales-summary", "Daily sales summary",
			"Every day at [[hour]], add up the day's sales and send the summary to the role you pick; a day without a single sale sends an alert instead.",
			"bar-chart-3", "sales",
			[]builtinNodeSpec{
				scheduleTrigger("Every day at [[hour]]", "0 [[hour]] * * *"),
				periodReport("day_report", "Add up today's sales", "sales_summary", 10, "{{date}}", "{{date}}", col(1), rowMain),
				condition("any_sales", "Any sales today?", "transactions != null && transactions > 0", col(2), rowMain),
				notifyRole("send_summary", "Send the summary", "[[reader]]",
					"Today's sales: {{node.day_report.outputs.data.net}}",
					"{{node.day_report.outputs.summary}}",
					col(3), rowTop),
				alertRole("alert_no_sales", "Alert: no sales today", "[[reader]]",
					"No sales recorded today",
					"Not one sale was recorded today. If the shop was open, check that the tills are switched on and connected.",
					col(3), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "day_report"),
				feed("day_report", "data", "any_sales", "input"),
				branch("any_sales", "true", "send_summary"),
				branch("any_sales", "false", "alert_no_sales"),
			}).with(
			hourSetting("hour", "Send at", "The hour of the day, 12 to 23, in the company's timezone. The summary covers that day up to then.", 21, 12),
			roleSetting("reader", "Who gets it", "Everyone with this role gets the summary.", roleCompanyAdmin),
		),
		scheduledFlow("erp-weekly-best-sellers", "Weekly best sellers",
			"Every week, list the [[count]] products that sold best in the last seven days, open a task to check their stock and tell the supervisors.",
			"trophy", "sales",
			[]builtinNodeSpec{
				scheduleTrigger("Every week", weeklySchedule),
				periodReport("best_sellers", "List the best sellers", "top_products", "[[count]]",
					daysFromToday("-7"), daysFromToday("-1"), col(1), rowMain),
				condition("any_sold", "Did anything sell?", "count > 0", col(2), rowMain),
				task("stock_task", "Best seller stock task",
					"Check the stock of last week's best sellers",
					"{{node.best_sellers.outputs.summary}} The best seller was {{node.best_sellers.outputs.data.products[0].name}}. Make sure each one is on the shelf and that enough is on order.",
					"high", col(3), rowTop),
				notifyRole("notify_supervisors", "Tell the supervisors", roleSupervisor,
					"Last week's best seller: {{node.best_sellers.outputs.data.products[0].name}}",
					"{{node.best_sellers.outputs.summary}} A task to check their stock was created.",
					col(4), rowTop),
				notifyRole("notify_nothing", "Say that nothing sold", roleSupervisor,
					"No sales last week",
					"No product sold in the last seven days.",
					col(3), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "best_sellers"),
				feed("best_sellers", "data", "any_sold", "input"),
				branch("any_sold", "true", "stock_task"),
				wire("stock_task", "notify_supervisors"),
				branch("any_sold", "false", "notify_nothing"),
			}).with(countSetting("count", "How many products", "How long the list is.", 10, 50)),
		erpEventFlow("erp-expired-quotation-win-back", "Expired quotation: win it back",
			"When a quotation of [[limit]] or more expires without an answer, open a task to call the customer with a new offer; for a smaller one, tell the supervisors.",
			"file-clock", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a quotation expires", "quotation.expired"),
				condition("worth_a_call", "[[limit]] or more?", "total >= [[limit]]", col(1), rowMain),
				task("call_task", "New offer task",
					"Call {{entity.customer_name}} about {{entity.quotation_number}}",
					"Quotation {{entity.quotation_number}} for {{entity.total}} {{entity.currency}} expired on {{entity.valid_until}}. Ask what held it up, then send a new quotation or close it with the reason.",
					"high", col(2), rowTop),
				notifyRole("notify_supervisors", "Tell the supervisors", roleSupervisor,
					"Expired: {{entity.quotation_number}} for {{entity.customer_name}}",
					"A quotation of {{entity.total}} {{entity.currency}} expired without an answer. A task to call the customer was created.",
					col(3), rowTop),
				notifyRole("notify_small", "Tell the supervisors", roleSupervisor,
					"{{entity.quotation_number}} has expired",
					"{{entity.customer_name}} did not answer the quotation of {{entity.total}} {{entity.currency}}. Send a new one if they are still interested.",
					col(2), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "worth_a_call"),
				branch("worth_a_call", "true", "call_task"),
				wire("call_task", "notify_supervisors"),
				branch("worth_a_call", "false", "notify_small"),
			}).with(amountSetting("limit", "Worth a call from", "A quotation of this amount or more gets a call.", 5000)),
		erpEventFlow("erp-order-not-started", "Order not started yet",
			"When a sales order is confirmed, wait [[wait]]; if nobody has started it by then, alert the supervisors and open an urgent task.",
			"timer", "sales",
			[]builtinNodeSpec{
				eventTrigger("When a sales order is confirmed", "sales_order.confirmed"),
				delay("wait", "Wait [[wait]]", "[[wait]]", col(1), rowMain),
				recheck("find_order", "Is the order still waiting?", "SalesOrder", "confirmed", col(2), rowMain),
				stillSo("not_started", "Not started yet?", "find_order", col(3), rowMain),
				alertRole("alert_supervisors", "Alert the supervisors", roleSupervisor,
					"Order {{entity.order_number}} is still waiting",
					"{{entity.customer_name}} ordered on {{entity.order_date}} and nobody has started order {{entity.order_number}} yet.",
					col(4), rowTop),
				task("start_task", "Start the order task",
					"Start order {{entity.order_number}} for {{entity.customer_name}}",
					"Order {{entity.order_number}} ({{entity.total}}) was confirmed [[wait]] ago. Pick it today, or call the customer and agree on a new date.",
					"urgent", col(5), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "wait"),
				wire("wait", "find_order"),
				wire("find_order", "not_started"),
				branch("not_started", "true", "alert_supervisors"),
				wire("alert_supervisors", "start_task"),
			}).with(daysSetting("wait", "Days to wait", "How long an order may wait before you are told.", 2)),
		erpEventFlow("erp-large-gift-card-check", "Large gift card check",
			"When a gift card of [[limit]] or more is issued, alert the supervisors and open a task to match it with a payment.",
			"gift", "giftcards",
			[]builtinNodeSpec{
				eventTrigger("When a gift card is issued", "gift_card.issued"),
				condition("is_large", "[[limit]] or more?", "amount >= [[limit]]", col(1), rowMain),
				alertRole("alert_supervisors", "Alert the supervisors", roleSupervisor,
					"Gift card of {{entity.amount}} {{entity.currency}} issued",
					"A gift card worth {{entity.amount}} {{entity.currency}} was issued. Make sure it was paid for.",
					col(2), rowTop),
				task("match_task", "Payment match task",
					"Match the {{entity.amount}} {{entity.currency}} gift card with its payment",
					"Find the sale this gift card was issued on and check that the money came in. Block the card if it did not.",
					"high", col(3), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "is_large"),
				branch("is_large", "true", "alert_supervisors"),
				wire("alert_supervisors", "match_task"),
			}).with(amountSetting("limit", "Large from", "A gift card of this amount or more is checked.", 500)),
		erpEventFlow("erp-promotion-launch-checklist", "Promotion launch checklist",
			"When a promotion starts, create the shop floor tasks; after [[wait]], if it is still running, open a task to look at how it sells.",
			"megaphone", "promotions",
			[]builtinNodeSpec{
				eventTrigger("When a promotion starts", "promotion.launched"),
				task("signs_task", "Signs and labels task",
					"Put up the signs for {{entity.name}}",
					"Print the posters and shelf labels for {{entity.name}} and take down the old ones. Check that the price on the shelf is the price at the till.",
					"high", col(1), rowMain),
				task("brief_task", "Brief the cashiers task",
					"Brief the cashiers on {{entity.name}}",
					"Tell every shift what {{entity.name}} offers, which products it covers and when it ends. Ring up one test sale to see the discount.",
					"high", col(2), rowMain),
				delay("wait", "Wait [[wait]]", "[[wait]]", col(3), rowMain),
				recheck("find_promotion", "Is the promotion still running?", "Promotion", "active", col(4), rowMain),
				stillSo("still_running", "Still running?", "find_promotion", col(5), rowMain),
				task("results_task", "Promotion results task",
					"See how {{entity.name}} is selling",
					"{{entity.name}} has been running for [[wait]]. Compare its sales with the same days before it started, check the stock, then keep it, change it or stop it.",
					"", col(6), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "signs_task"),
				wire("signs_task", "brief_task"),
				wire("brief_task", "wait"),
				wire("wait", "find_promotion"),
				wire("find_promotion", "still_running"),
				branch("still_running", "true", "results_task"),
			}).with(daysSetting("wait", "Look at the results after", "How many days the promotion runs before you look.", 3)),
		erpEventFlow("erp-cash-paid-out-check", "Cash paid out of the drawer",
			"When [[limit]] or more is paid out of a cash drawer, for an expense, a tip or a commission, alert the supervisors and open a task to file the receipt.",
			"hand-coins", "pos",
			[]builtinNodeSpec{
				eventTrigger("When cash moves in or out of a drawer", "pos.cash.adjusted"),
				condition("is_large_payout", "[[limit]] or more paid out?",
					`movement_type in ["expense", "tip_payout", "commission_payout"] && amount >= [[limit]]`, col(1), rowMain),
				alertRole("alert_supervisors", "Alert the supervisors", roleSupervisor,
					"{{entity.amount}} paid out by {{entity.cashier_name}}",
					"{{entity.cashier_name}} paid {{entity.amount}} out of the drawer. Ask for the receipt before the session closes.",
					col(2), rowTop),
				task("receipt_task", "File the receipt task",
					"File the receipt for {{entity.amount}} paid out by {{entity.cashier_name}}",
					"Get the signed receipt, attach it to the expense and check that the amount matches the drawer.",
					"high", col(3), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "is_large_payout"),
				branch("is_large_payout", "true", "alert_supervisors"),
				wire("alert_supervisors", "receipt_task"),
			}).with(amountSetting("limit", "Check from", "Cash of this amount or more needs a receipt.", 200)),
		erpEventFlow("erp-new-customer-check-in", "New customer check-in",
			"When a customer is created, wait [[wait]], then ask them by email how it went; without an email address, open a task to call them.",
			"message-circle", "customers",
			[]builtinNodeSpec{
				eventTrigger("When a customer is created", "customer.created"),
				delay("wait", "Wait [[wait]]", "[[wait]]", col(1), rowMain),
				findOne("find_customer", "Look up the customer", "Customer", "{{entity.id}}", col(2), rowMain),
				condition("has_email", "Do we have their email?", hasEmailExpr, col(3), rowMain),
				emailStep("check_in_email", "Email the check-in",
					"{{node.find_customer.outputs.record.email}}",
					"How are we doing, {{node.find_customer.outputs.record.full_name}}?",
					"Dear {{node.find_customer.outputs.record.full_name}},\n\nThank you for choosing us. Is everything as you expected? Reply to this email if anything is missing or wrong, and we will put it right.\n\nBest regards",
					col(4), rowTop),
				task("call_task", "Check-in call task",
					"Call {{entity.name}} and ask how it went",
					"{{entity.name}} ({{entity.customer_number}}) joined [[wait]] ago and has no email address on file. Call them, ask how everything went and add their email.",
					"", col(4), rowBottom),
			},
			[]wftypes.Edge{
				wire("trigger", "wait"),
				wire("wait", "find_customer"),
				feed("find_customer", "record", "has_email", "input"),
				branch("has_email", "true", "check_in_email"),
				branch("has_email", "false", "call_task"),
			}).with(daysSetting("wait", "Days to wait", "How long after they joined you ask.", 14)),
		erpEventFlow("erp-approved-return-not-received", "Approved return not received",
			"When a return request is approved, wait [[wait]]; if the goods have not arrived by then, open a task to ask the customer and tell the supervisors.",
			"package-search", "rma",
			[]builtinNodeSpec{
				eventTrigger("When a return request is approved", "rma.approved"),
				delay("wait", "Wait [[wait]]", "[[wait]]", col(1), rowMain),
				recheck("find_request", "Are the goods still missing?", "RmaRequest", "approved", col(2), rowMain),
				stillSo("not_received", "Not received yet?", "find_request", col(3), rowMain),
				task("ask_task", "Ask the customer task",
					"Ask {{entity.customer_name}} about return {{entity.request_number}}",
					"Return {{entity.request_number}} was approved [[wait]] ago and the goods have not arrived. Ask whether they were sent and get the tracking number, or close the request.",
					"high", col(4), rowTop),
				notifyRole("notify_supervisors", "Tell the supervisors", roleSupervisor,
					"Return {{entity.request_number}} has not arrived",
					"{{entity.customer_name}} has not sent the goods of return {{entity.request_number}}. A task to ask them was created.",
					col(5), rowTop),
			},
			[]wftypes.Edge{
				wire("trigger", "wait"),
				wire("wait", "find_request"),
				wire("find_request", "not_received"),
				branch("not_received", "true", "ask_task"),
				wire("ask_task", "notify_supervisors"),
			}).with(daysSetting("wait", "Days to wait", "How long the customer has to send the goods.", 10)),
	}
}
