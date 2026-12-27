//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// A company reads how each rule of the ERP decides, changes the steps around
// its table, goes back to the ERP's own, and finds with a record what was
// decided about it.
func TestFlowsRules(t *testing.T) {
	c := newFlowCompany(t, 1)
	c.soon("the built-in rules are there", func() bool {
		return c.count("platform_logic_templates WHERE logic_key = 'pricing.resolve'") > 0
	})
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{"name": "Home", "country_code": "US", "is_default": true}), http.StatusCreated)
	t.Run("in words", func(t *testing.T) { c.in(t).ruleWords() })
	t.Run("tried by who may see it", func(t *testing.T) { c.in(t).ruleTrials() })
	t.Run("a price without some of its steps", func(t *testing.T) { c.in(t).priceSteps() })
	t.Run("a rule that gives one answer of several", func(t *testing.T) { c.in(t).oneAnswer() })
	t.Run("an approval that does not wait", func(t *testing.T) { c.in(t).approvalSteps() })
	t.Run("what was decided about a record", func(t *testing.T) { c.in(t).recordHistories() })
}

func (c *flowCompany) ruleBundle(key string) map[string]any {
	c.t.Helper()
	return c.must("open "+key, c.ask(http.MethodGet, c.first, c.automation("/logic/"+key), nil), http.StatusOK).data
}

func (c *flowCompany) publish(key string) {
	c.t.Helper()
	c.must("publish "+key, c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/publish"), map[string]any{}), http.StatusOK)
}

// without saves the rule's steps less those of the types named, the way a
// canvas does that only takes the step away.
func (c *flowCompany) without(key string, stepTypes ...string) answer {
	c.t.Helper()
	bundle := c.ruleBundle(key)
	graph, _ := bundle["graph"].(map[string]any)
	graph["nodes"] = slices.DeleteFunc(graph["nodes"].([]any), func(node any) bool {
		return slices.Contains(stepTypes, fmt.Sprint(node.(map[string]any)["type"]))
	})
	return c.ask(http.MethodPut, c.first, c.automation("/logic/"+key+"/graph"), map[string]any{"graph": graph, "version": bundle["graphVersion"]})
}

// stepTypes are the types of the steps listed under field of a rule, in order.
func stepTypes(bundle map[string]any, field string) []string {
	steps, _ := bundle[field].([]any)
	types := make([]string, len(steps))
	for i, step := range steps {
		types[i] = fmt.Sprint(step.(map[string]any)["type"])
	}
	return types
}

// tablesOf are the tables of a rule: which they are and what is in them.
func tablesOf(bundle map[string]any) string {
	var out strings.Builder
	tables, _ := bundle["tables"].([]any)
	for _, item := range tables {
		table := item.(map[string]any)
		fmt.Fprintln(&out, table["id"], table["content"])
	}
	return out.String()
}

// The list of rules and the rule itself say the same, for the ERP's rules and
// the company's own alike.
func (c *flowCompany) ruleWords() {
	const own = "record.vendor.create"
	c.put(own, rule{reads: []string{"name"}, answers: []string{"allowed"}, rows: [][]string{{``, `true`}}})
	defer c.turnOff(own)
	listed, _ := c.must("the rules", c.ask(http.MethodGet, c.first, c.automation("/logic/catalog"), nil), http.StatusOK).data["entries"].([]any)
	if len(listed) < 38 {
		c.t.Fatalf("%d rules are listed", len(listed))
	}
	for _, item := range listed {
		entry := item.(map[string]any)
		key := fmt.Sprint(entry["key"])
		hook, _ := entry["hook"].(map[string]any)
		if words := strings.Fields(fmt.Sprint(hook["when"])); len(words) < 4 {
			c.t.Errorf("%s is asked %q", key, words)
		}
		same := []string{"hook", "example", "switch"}
		switch key {
		case own:
		case "pricing.resolve", "sales.credit_check":
			same = append(same, "tableInputSchema", "tableOutputSchema")
		default:
			continue
		}
		bundle := c.ruleBundle(key)
		for _, field := range same {
			if inList, onPage := fmt.Sprint(entry[field]), fmt.Sprint(bundle[field]); inList != onPage {
				c.t.Errorf("%s: %s is %.300s in the list and %.300s on its page", key, field, inList, onPage)
			}
		}
	}
	reads := fmt.Sprint(c.ruleBundle("pricing.resolve")["tableInputSchema"])
	for _, name := range []string{"base_price", "list_price", "quantity"} {
		if !strings.Contains(reads, name) {
			c.t.Errorf("the table of the price rule does not read %s", name)
		}
	}
	// The tests below leave each of these out.
	optional := map[string][]string{
		"pricing.resolve": {variantStep, listStep, discountStep}, "approval.route": {waitStep},
		"promotions.apply": nil, "loyalty.calculate": nil, "pos.session.close": nil, "pricing.min_price_guard": nil,
	}
	for key, want := range optional {
		var got []string
		steps, _ := c.ruleBundle(key)["steps"].([]any)
		for _, item := range steps {
			if step := item.(map[string]any); step["optional"] == true {
				got = append(got, fmt.Sprint(step["type"]))
			}
		}
		if len(steps) < 3 || !slices.Equal(got, want) {
			c.t.Errorf("%s has %d steps and can do without %q, want %q", key, len(steps), got, want)
		}
	}
}

// A manager sees rules and does not change them. They may try one that only
// reads what it is given, but not one whose steps look up what things cost.
func (c *flowCompany) ruleTrials() {
	manager := c.as("manager")
	try := func(key string, input map[string]any) answer {
		return manager.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/simulate"), map[string]any{"input": input})
	}
	credit := c.must("try the credit rule", try("sales.credit_check", map[string]any{
		"customer_id": "somebody", "order_total": 500, "credit_limit": 100, "open_balance": 20, "available_credit": 80,
	}), http.StatusOK)
	trace, _ := credit.data["trace"].(map[string]any)
	if output, _ := credit.data["output"].(map[string]any); output["approved"] != false || !strings.Contains(fmt.Sprint(trace["decision_path"]), "field:approved") {
		c.t.Errorf("the trial says %s, want that it refuses and which step said so", credit.body)
	}
	if got := try("pricing.resolve", map[string]any{"product_id": "something", "quantity": 1}); got.status != http.StatusForbidden {
		c.t.Errorf("a manager tried the price rule: answered %d %s", got.status, got.body)
	}
}

// The steps a company may leave out of the ERP's own rules.
const (
	variantStep  = "pricing-resolve-variant"
	listStep     = "pricing-apply-price-list"
	discountStep = "pricing-apply-customer-discount"
	waitStep     = "logic-wait-signal"
)

// Each step of a price a company may leave out changes the price by exactly
// what the step did, and the rest goes on.
func (c *flowCompany) priceSteps() {
	const key = "pricing.resolve"
	record := func(entity string, fields map[string]any) any {
		c.t.Helper()
		fields["name"] = fmt.Sprint(fields["name"], " ", uuid.NewString()[:8])
		return c.must("a "+entity, c.create(c.first, entity, fields), http.StatusCreated).data["id"]
	}
	// A shirt costs 40 and the long one 50; the neighbours have it for 30, less
	// a tenth.
	shirt := record("Product", map[string]any{"name": "Shirt", "sku": "SHIRT-" + uuid.NewString()[:8], "price": 40})
	long := record("ProductVariant", map[string]any{"name": "Long", "product_id": shirt, "sku": "LONG-" + uuid.NewString()[:8], "pricing_mode": "fixed", "price": 50})
	group := record("CustomerGroup", map[string]any{"name": "Neighbours", "discount_percentage": 10})
	record("PriceList", map[string]any{"name": "Neighbours", "status": "active", "raw_payload": map[string]any{
		"customer_group_ids": []any{group}, "items": []any{map[string]any{"product_id": shirt, "price": 30}},
	}})
	neighbour := c.must("a customer", c.create(c.first, "Customer", map[string]any{
		"full_name": "Salma " + uuid.NewString()[:8], "customer_group_id": group,
	}), http.StatusCreated).data["id"]
	costs := func(what string, customer any, want string) {
		c.t.Helper()
		got := c.must(what, c.do(c.first, "resolvePrice", map[string]any{
			"product_id": shirt, "variant_id": long, "customer_id": customer, "quantity": 1, "channel": "pos",
		}), http.StatusOK).data
		price, err := decimal.NewFromString(fmt.Sprint(got["final_price"]))
		if err != nil || !price.Equal(decimal.RequireFromString(want)) {
			c.t.Errorf("%s: costs %v from %v, want %s", what, got["final_price"], got["price_source"], want)
		}
	}

	c.put(key, rule{reads: []string{"quantity"}, answers: []string{"unit_price", "price_source"}, rows: [][]string{{``, `base_price * 2`, `"double"`}}})
	table := tablesOf(c.ruleBundle(key))
	costs("a passer-by, by all the steps", nil, "100")
	costs("a neighbour, by all the steps", neighbour, "54")
	all := stepTypes(c.ruleBundle(key), "steps")
	if want := []string{"logic-input", "pricing-get-product-base", variantStep, listStep, "decision-table", discountStep, "pricing-min-price-guard", "logic-output"}; !slices.Equal(all, want) {
		c.t.Fatalf("the steps are %q, want them in the order they run: %q", all, want)
	}

	tried := c.must("try the rule", c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/simulate"), map[string]any{
		"input": map[string]any{"product_id": shirt, "variant_id": long, "customer_id": neighbour, "customer_group_id": group, "quantity": 2, "channel": "pos"},
	}), http.StatusOK)
	told := pricesTold(tried.data)
	if want := []string{
		"Product price: base_price from 0 to 40", "Variant price: base_price from 40 to 50", "Price list: base_price from 50 to 30",
		"The table: unit_price 60", "Customer's discount: unit_price from 60 to 54", "Final price: line_total 108",
	}; !slices.Equal(told, want) {
		c.t.Errorf("the trial tells how the price came about as %q, want %q\n%s", told, want, tried.body)
	}

	for name, tc := range map[string]struct {
		leaveOut               []string
		passerBy, theNeighbour string
	}{
		"the variant":             {[]string{variantStep}, "80", "54"},
		"the price list":          {[]string{listStep}, "100", "90"},
		"the customer's discount": {[]string{discountStep}, "100", "60"},
		"any of them":             {[]string{variantStep, listStep, discountStep}, "80", "80"},
	} {
		c.t.Run("without "+name, func(t *testing.T) {
			c := c.in(t)
			c.must("save the steps", c.without(key, tc.leaveOut...), http.StatusOK)
			costs("a passer-by before it is published", nil, "100")
			c.publish(key)
			costs("a passer-by", nil, tc.passerBy)
			costs("a neighbour", neighbour, tc.theNeighbour)
			changed := c.ruleBundle(key)
			if missing := stepTypes(changed, "missingSteps"); changed["standardSteps"] != false || !slices.Equal(missing, tc.leaveOut) {
				t.Errorf("standard = %v, missing %q, want %q", changed["standardSteps"], missing, tc.leaveOut)
			}
			// So a rule from before the ERP had a step does without it, however
			// often it is published, until somebody goes back to the ERP's steps.
			c.publish(key)
			costs("a neighbour, published once more", neighbour, tc.theNeighbour)

			back := c.must("back to the ERP's steps", c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/steps/reset"), nil), http.StatusOK).data
			if back["standardSteps"] != true || !slices.Equal(stepTypes(back, "steps"), all) || tablesOf(back) != table {
				t.Errorf("after the way back: standard = %v, steps %q, tables %v, want the company's own table %v",
					back["standardSteps"], stepTypes(back, "steps"), tablesOf(back), table)
			}
			c.publish(key)
			costs("a passer-by, by all the steps again", nil, "100")
			costs("a neighbour, by all the steps again", neighbour, "54")
		})
	}

	for stepType, want := range map[string]string{
		"pricing-min-price-guard":  "The step “Final price” cannot be left out: without it the rule answers no price",
		"pricing-get-product-base": "The step “Product price” cannot be left out: without it there is no price to start from",
		"decision-table":           "The step “The table” cannot be left out: without it none of your rows count",
	} {
		if got := c.without(key, stepType); got.status != http.StatusUnprocessableEntity || got.message != want {
			c.t.Errorf("without %s: answered %d %q, want a refusal: %q", stepType, got.status, got.message, want)
		}
	}
	c.turnOff(key)
	costs("a neighbour after the rule", neighbour, "27")
}

// pricesTold is what each step of a trial says it did to the price.
func pricesTold(trial map[string]any) []string {
	trace, _ := trial["trace"].(map[string]any)
	steps, _ := trace["graph_steps"].([]any)
	var told []string
	for _, item := range steps {
		step := item.(map[string]any)
		changes, _ := step["changed"].([]any)
		for _, item := range changes {
			change := item.(map[string]any)
			field := fmt.Sprint(change["field"])
			if !slices.Contains([]string{"base_price", "unit_price", "line_total"}, field) {
				continue
			}
			line := fmt.Sprintf("%v: %s %v", step["title"], field, change["after"])
			if change["before"] != nil {
				line = fmt.Sprintf("%v: %s from %v to %v", step["title"], field, change["before"], change["after"])
			}
			told = append(told, line)
		}
	}
	return told
}

// A company says what it has to say, and the ERP goes on by itself with the
// rest: here a rate for what is sold, and nothing about delivery or no tax.
func (c *flowCompany) oneAnswer() {
	const key = "tax.determine_rate"
	name := uuid.NewString()[:8]
	book := c.must("a product", c.create(c.first, "Product", map[string]any{"name": "Atlas " + name, "sku": name, "price": 100}), http.StatusCreated).data["id"]
	buyer := c.must("a customer", c.create(c.first, "Customer", map[string]any{"full_name": "Dina " + name}), http.StatusCreated).data["id"]
	taxed := func(what, want string) {
		c.t.Helper()
		quotation := c.must(what, c.create(c.first, "Quotation", map[string]any{
			"customer_id": buyer, "items": []any{map[string]any{"product_id": book, "quantity": 1, "unit_price": 100}},
		}), http.StatusCreated).data["id"]
		tax, err := decimal.NewFromString(fmt.Sprint(c.read("Quotation", quotation)["tax_amount"]))
		if err != nil || !tax.Equal(decimal.RequireFromString(want)) {
			c.t.Errorf("%s: the tax is %v, want %s", what, tax, want)
		}
	}
	taxed("without a rule", "0")
	c.put(key, rule{reads: []string{"channel"}, answers: []string{"rate_override_pct"}, rows: [][]string{{`"sales"`, `7`}}})
	taxed("by the rule", "7")
	c.turnOff(key)
	taxed("after the rule", "0")
}

// What a rule of the ERP decided about an approval is with the record, also
// when the run of the rule does not wait for the approver.
func (c *flowCompany) approvalSteps() {
	const key = "approval.route"
	c.put(key, rule{reads: []string{"entity_type"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{{``, `false`, `"manager"`}}})
	defer c.turnOff(key)
	manager, supervisor := c.as("manager"), c.as("supervisor")
	asks := func(what string) {
		c.t.Helper()
		order := c.submittedOrder()
		c.decidedOn(what, "PurchaseOrder", order, key, "manager")
		decision := map[string]any{"approval_id": c.approvalOf(order), "decision": "approved"}
		if got := supervisor.do(c.first, "decideApprovalRequest", decision); got.status < 400 {
			c.t.Errorf("%s: a role the rule does not name decided: %s", what, got.body)
		}
		c.must(what+": the manager decides", manager.do(c.first, "decideApprovalRequest", decision), http.StatusOK)
		if status := c.read("PurchaseOrder", order)["status"]; status != "approved" {
			c.t.Errorf("%s: the order is %v after its approval", what, status)
		}
	}
	asks("by all the steps")
	c.must("save the steps", c.without(key, waitStep), http.StatusOK)
	c.publish(key)
	asks("without waiting")
	c.must("back to the ERP's steps", c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/steps/reset"), nil), http.StatusOK)
	c.publish(key)
	asks("by all the steps again")
}

// submittedOrder is a purchase order somebody sent for approval.
func (c *flowCompany) submittedOrder() any {
	c.t.Helper()
	name := uuid.NewString()[:8]
	supplier := c.must("a supplier", c.create(c.first, "Vendor", map[string]any{"name": "Mill " + name, "currency": "USD"}), http.StatusCreated).data["id"]
	bolt := c.must("a product", c.create(c.first, "Product", map[string]any{"name": "Bolt " + name, "sku": name, "price": 9, "cost_price": 5}), http.StatusCreated).data["id"]
	order := c.must("a purchase order", c.create(c.first, "PurchaseOrder", map[string]any{
		"supplier_id": supplier, "currency": "USD", "items": []any{map[string]any{"product_id": bolt, "quantity": 10, "unit_price": 50}},
	}), http.StatusCreated).data["id"]
	c.must("send it for approval", c.as("inventory_manager").do(c.first, "approvePurchaseOrder", map[string]any{"purchase_order_id": order, "action": "submit"}), http.StatusOK)
	return order
}

func (c *flowCompany) approvalOf(record any) string {
	c.t.Helper()
	return c.text(`SELECT id::text FROM approval_workflows WHERE entity_id = $1 ORDER BY created_at DESC LIMIT 1`, fmt.Sprint(record))
}

// decisions are what the rules decided about a record, as its page lists them.
func (c *flowCompany) decisions(entity string, id any) []map[string]any {
	c.t.Helper()
	query := url.Values{"entityType": {entity}, "entityId": {fmt.Sprint(id)}}
	listed, _ := c.must("the decisions about a "+entity, c.ask(http.MethodGet, c.first, c.automation("/logic-executions?"+query.Encode()), nil), http.StatusOK).data["decisions"].([]any)
	out := make([]map[string]any, len(listed))
	for i, item := range listed {
		out[i] = item.(map[string]any)
	}
	return out
}

// decidedOn fails unless the history of a record says once that key sent it to
// role, and who asked.
func (c *flowCompany) decidedOn(what, entity string, id any, key, role string) {
	c.t.Helper()
	found := slices.DeleteFunc(c.decisions(entity, id), func(decision map[string]any) bool { return decision["logicKey"] != key })
	if len(found) != 1 {
		c.t.Errorf("%s: %s is in the history %d times: %v", what, key, len(found), found)
		return
	}
	answers, _ := found[0]["answers"].([]any)
	named := map[any]any{}
	for _, item := range answers {
		answered := item.(map[string]any)
		named[answered["title"]] = answered["value"]
	}
	asker, _ := found[0]["askedBy"].(map[string]any)
	if named["Approver role"] != role || found[0]["status"] != "success" || fmt.Sprint(found[0]["when"]) == "" || fmt.Sprint(asker["name"]) == "" {
		c.t.Errorf("%s: the history says %v, want that it goes to %s, when the rule is asked and who asked", what, found[0], role)
	}
}

// Leave, a supplier's bill and an order that the company's own approval rule
// routed each tell so. A trial of the rule tells nothing.
func (c *flowCompany) recordHistories() {
	const key = "approval.route"
	leaveType := c.must("a leave type", c.create(c.first, "LeaveType", map[string]any{"name": "Annual", "days_per_year": 21, "is_paid": true}), http.StatusCreated).data["id"]
	employee := c.must("an employee", c.create(c.first, "Employee", map[string]any{
		"full_name": "Basil Nour", "first_name": "Basil", "last_name": "Nour", "hire_date": "2025-01-01", "salary": 1000, "salary_type": "monthly",
	}), http.StatusCreated).data["id"]
	supplier := c.must("a supplier", c.create(c.first, "Vendor", map[string]any{"name": "Press " + uuid.NewString()[:8]}), http.StatusCreated).data["id"]
	monday := time.Date(time.Now().Year()+2, 3, 1, 0, 0, 0, 0, time.UTC)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}

	c.put(key, rule{reads: []string{"entity_type", "amount"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{
		{`"leave_request"`, ``, `false`, `"supervisor"`},
		{`"supplier_bill"`, `> 1000`, `false`, `"company_admin"`},
		{`"purchase_order"`, ``, `false`, `"manager"`},
		{``, ``, `false`, `"company_admin"`},
	}})
	defer c.turnOff(key)
	records := map[string]any{
		"LeaveRequest": c.must("ask for leave", c.do(c.first, "createLeaveRequest", map[string]any{
			"employee_id": employee, "leave_type_id": leaveType, "start_date": monday, "end_date": monday.AddDate(0, 0, 2), "reason": "A trip",
		}), http.StatusOK).data["id"],
		"Invoice": c.must("a supplier's bill", c.as("accountant").create(c.first, "Invoice", map[string]any{
			"invoice_type": "purchase", "status": "sent", "supplier_id": supplier,
			"items": []any{map[string]any{"description": "Leaflets", "quantity": 1, "unit_price": 5000, "tax_rate": 0}},
		}), http.StatusCreated).data["id"],
		"PurchaseOrder": c.submittedOrder(),
	}
	roles := map[string]string{"LeaveRequest": "supervisor", "Invoice": "company_admin", "PurchaseOrder": "manager"}
	for _, entity := range slices.Sorted(maps.Keys(records)) {
		c.decidedOn("routed by the rule", entity, records[entity], key, roles[entity])
	}

	order := records["PurchaseOrder"]
	tried := c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/simulate"), map[string]any{
		"input": map[string]any{"entity_type": "purchase_order", "entity_id": order, "amount": 500, "requester_role": "manager"},
	})
	c.must("try the rule", tried, http.StatusOK)
	c.decidedOn("after a trial", "PurchaseOrder", order, key, "manager")
}
