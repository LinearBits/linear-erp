//go:build integration

package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A company changes its rules and workflows while two servers run, and what the
// modules do changes with them: on both servers, for whoever makes the change,
// and without a restart.
func TestFlowsDecideWhatTheModulesDo(t *testing.T) {
	c := newFlowCompany(t, 2)
	t.Run("a rule on a record", func(t *testing.T) { c.in(t).ruleOnARecord() })
	t.Run("a rule on a record a module makes", func(t *testing.T) { c.in(t).ruleOnAModulesRecord() })
	t.Run("a rule before an action", func(t *testing.T) { c.in(t).ruleBeforeAnAction() })
	t.Run("a workflow after a record", func(t *testing.T) { c.in(t).workflowAfterARecord() })
	t.Run("a rule that cannot work", func(t *testing.T) { c.in(t).ruleThatCannotWork() })
	t.Run("rules on an edit, a status and an archive", func(t *testing.T) { c.in(t).rulesOnAChange() })
	t.Run("a rule about who does it", func(t *testing.T) { c.in(t).ruleAboutThePerson() })
	t.Run("trying a rule before it is live", func(t *testing.T) { c.in(t).tryARule() })
	t.Run("who approves a budget", func(t *testing.T) { c.in(t).approvalRule() })
}

func (c *flowCompany) ruleOnARecord() {
	const key = "record.vendor.create"
	places := c.must("list the places", c.ask(http.MethodGet, c.first, c.automation("/logic/places"), nil), http.StatusOK)
	if !strings.Contains(places.body, `"`+key+`"`) {
		c.t.Fatalf("a new supplier is no place for a rule: %.400s", places.body)
	}
	guide := c.must("read the guide", c.ask(http.MethodGet, c.first, c.automation("/logic/"+key+"/guide"), nil), http.StatusOK)
	for _, name := range []string{`"country"`, `"set.payment_terms"`, `"allowed"`} {
		if !strings.Contains(guide.body, name) {
			c.t.Fatalf("the guide leaves out %s: %.800s", name, guide.body)
		}
	}
	supplier := func(name, country string) map[string]any {
		return map[string]any{"name": name + " " + uuid.NewString()[:8], "country": country}
	}
	usual := c.must("a supplier without a rule", c.create(c.second, "Vendor", supplier("Before the rule", "US")), http.StatusCreated).data["payment_terms"]

	c.put(key, rule{reads: []string{"country"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"US"`, `false`, `"We buy from suppliers at home only."`},
	}})
	var refusal answer
	c.soon("the second server follows the rule published through the first", func() bool {
		refusal = c.create(c.second, "Vendor", supplier("Under the rule", "US"))
		return refusal.status != http.StatusCreated
	})
	c.refused("a supplier the rule refuses", refusal, key, "We buy from suppliers at home only.")
	c.refused("the same on the first server", c.create(c.first, "Vendor", supplier("Under the rule", "US")), key, "We buy from suppliers at home only.")
	c.must("a supplier the rule says nothing about", c.create(c.second, "Vendor", supplier("At home", "TH")), http.StatusCreated)

	c.put(key, rule{reads: []string{"country"}, answers: []string{"set.payment_terms"}, rows: [][]string{
		{`"US"`, `"net_45"`},
	}})
	var filled answer
	c.soon("the second server follows the changed rule", func() bool {
		filled = c.create(c.second, "Vendor", supplier("Under the changed rule", "US"))
		return filled.status == http.StatusCreated
	})
	if filled.data["payment_terms"] != "net_45" {
		c.t.Fatalf("the rule filled in %v", filled.data["payment_terms"])
	}
	c.soon("the decision is kept with the supplier, once", func() bool {
		decisions := c.must("read what was decided about the supplier", c.ask(http.MethodGet, c.first,
			c.automation("/logic-executions?entityType=Vendor&entityId="+fmt.Sprint(filled.data["id"])), nil), http.StatusOK)
		listed, _ := decisions.data["decisions"].([]any)
		return len(listed) == 1 && strings.Contains(decisions.body, key) && strings.Contains(decisions.body, "net_45")
	})

	c.turnOff(key)
	c.soon("the second server lets go of the rule", func() bool {
		plain := c.must("a supplier after the rule", c.create(c.second, "Vendor", supplier("After the rule", "US")), http.StatusCreated)
		return plain.data["payment_terms"] == usual
	})
}

// membership is a request to sell a new customer a tier of that name.
func (c *flowCompany) membership(name string) map[string]any {
	c.t.Helper()
	tier := c.must("a tier", c.create(c.first, "MembershipTier", map[string]any{
		"name": name, "tier_code": uuid.NewString()[:8], "status": "active", "price": 0, "period_months": 12,
	}), http.StatusCreated)
	customer := c.must("a customer", c.create(c.first, "Customer", map[string]any{"full_name": name + " customer"}), http.StatusCreated)
	return map[string]any{"customer_id": customer.data["id"], "membership_tier_id": tier.data["id"], "idempotency_key": uuid.NewString()}
}

func (c *flowCompany) sell(server string, sale map[string]any) answer {
	c.t.Helper()
	return c.do(server, "sellMembership", sale)
}

// Selling a membership inserts the member in the module's own transaction. A
// rule that refuses the member undoes the sale.
func (c *flowCompany) ruleOnAModulesRecord() {
	const key = "record.member.create"
	c.must("sell without a rule", c.sell(c.second, c.membership("Bronze")), http.StatusOK)

	c.put(key, rule{reads: []string{"membership_tier.name"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"Silver"`, `false`, `"Silver is closed to new members."`},
	}})
	var sale map[string]any
	var refusal answer
	c.soon("the second server follows the rule", func() bool {
		sale = c.membership("Silver")
		refusal = c.sell(c.second, sale)
		return refusal.status != http.StatusOK
	})
	c.refused("a member the rule refuses", refusal, key, "Silver is closed to new members.")
	if n := c.count("members WHERE customer_id = $1", sale["customer_id"]); n != 0 {
		c.t.Fatalf("%d members are left of a refused sale", n)
	}
	c.must("a tier the rule does not name", c.sell(c.second, c.membership("Gold")), http.StatusOK)

	c.put(key, rule{reads: []string{"membership_tier.name"}, answers: []string{"set.member_number"}, rows: [][]string{
		{`"Silver"`, `"SILVER-1"`},
	}})
	c.soon("the second server follows the changed rule", func() bool { return c.sell(c.second, sale).status == http.StatusOK })
	if n := c.count("members WHERE customer_id = $1 AND member_number = 'SILVER-1'", sale["customer_id"]); n != 1 {
		c.t.Fatalf("%d members have the number the rule fills in", n)
	}
	c.turnOff(key)
}

func (c *flowCompany) ruleBeforeAnAction() {
	const key = "action.sellMembership"
	c.put(key, rule{reads: []string{"request.member_number"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`null`, `false`, `"Give the member a number first."`},
	}})
	var sale map[string]any
	var refusal answer
	c.soon("the second server follows the rule", func() bool {
		sale = c.membership("Trial")
		refusal = c.sell(c.second, sale)
		return refusal.status != http.StatusOK
	})
	c.refused("a sale the rule refuses", refusal, key, "Give the member a number first.")
	sale["member_number"] = "T-1"
	c.must("a sale the rule allows", c.sell(c.second, sale), http.StatusOK)

	c.put(key, rule{reads: []string{"request.member_number"}, answers: []string{"set.member_number"}, rows: [][]string{
		{`null`, `"NEXT"`},
	}})
	next := c.membership("Trial two")
	c.soon("the second server follows the changed rule", func() bool { return c.sell(c.second, next).status == http.StatusOK })
	if n := c.count("members WHERE customer_id = $1 AND member_number = 'NEXT'", next["customer_id"]); n != 1 {
		c.t.Fatalf("%d members have the number the rule fills in", n)
	}
	c.turnOff(key)
}

func (c *flowCompany) workflowAfterARecord() {
	document := func(note string) map[string]any {
		input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
		return map[string]any{
			"name": "Check new suppliers", "trigger": "erp_event", "enabled": true,
			"nodes": []map[string]any{
				{"id": "trigger", "name": "A supplier is added", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{
					input("eventName", "entity.created"), input("entityType", "Vendor"),
				}},
				{"id": "note", "name": "Leave a note", "type": "erp-update-entity", "x": 420, "y": 160, "inputs": []map[string]any{
					input("entityType", "Vendor"), input("entityId", "{{entity.id}}"), input("data", map[string]any{"description": note}),
				}},
			},
			"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "note"}},
		}
	}
	// noted adds a supplier and reports whether the workflow left its note.
	noted := func(note string) bool {
		c.t.Helper()
		name := "Supplier " + uuid.NewString()[:8]
		note = note + ": " + name
		added := c.must("a supplier", c.create(c.second, "Vendor", map[string]any{"name": name}), http.StatusCreated)
		until := time.Now().Add(3 * time.Second)
		for time.Now().Before(until) {
			row := c.must("read the supplier", c.ask(http.MethodGet, c.second, "/api/v1/entities/Vendor/"+fmt.Sprint(added.data["id"]), nil), http.StatusOK)
			if row.data["description"] == note {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return false
	}
	path := c.automation("/workflows")
	made := c.must("save the workflow", c.ask(http.MethodPost, c.first, path, document("Checked: {{entity.name}}")), http.StatusCreated)
	id := fmt.Sprint(made.data["id"])
	c.must("publish the workflow", c.ask(http.MethodPost, c.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
	c.soon("a supplier added through the second server starts the workflow", func() bool { return noted("Checked") })

	stored := c.must("read the workflow", c.ask(http.MethodGet, c.first, path+"/"+id, nil), http.StatusOK)
	changed := document("Seen: {{entity.name}}")
	changed["version"] = stored.data["updatedAt"]
	c.must("change the workflow", c.ask(http.MethodPut, c.first, path+"/"+id, changed), http.StatusOK)
	c.must("publish the change", c.ask(http.MethodPost, c.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a change"}), http.StatusOK)
	c.soon("the changed workflow runs", func() bool { return noted("Seen") })

	stored = c.must("read the workflow", c.ask(http.MethodGet, c.first, path+"/"+id, nil), http.StatusOK)
	c.must("turn the workflow off", c.ask(http.MethodPatch, c.first, path+"/"+id+"/enabled",
		map[string]any{"enabled": false, "version": stored.data["updatedAt"]}), http.StatusOK)
	c.soon("the workflow stops", func() bool { return !noted("Seen") })
}

// A mistake is found before the rule goes live, and what the company has live
// keeps deciding.
func (c *flowCompany) ruleThatCannotWork() {
	const key = "record.vendor.update"
	for what, broken := range map[string]rule{
		"a field suppliers do not have": {reads: []string{"colour"}, answers: []string{"allowed"}, rows: [][]string{{`"red"`, `false`}}},
		"a cell nobody can read":        {reads: []string{"country"}, answers: []string{"allowed"}, rows: [][]string{{`= = "US"`, `false`}}},
		"an answer nobody listens to":   {reads: []string{"country"}, answers: []string{"forbidden"}, rows: [][]string{{`"US"`, `true`}}},
	} {
		if got := c.tryPut(key, broken); got.status < 400 || got.status >= 500 {
			c.t.Fatalf("%s: publishing answered %d %s", what, got.status, got.body)
		}
	}
	added := c.must("a supplier", c.create(c.first, "Vendor", map[string]any{"name": "Free to change", "country": "US"}), http.StatusCreated)
	c.must("an edit under no rule", c.ask(http.MethodPatch, c.first, "/api/v1/entities/Vendor/"+fmt.Sprint(added.data["id"]), map[string]any{"city": "Reno"}), http.StatusOK)
}

// An edit is put to the rule on edits, a move of the status to the one on
// statuses, and archiving to its own.
func (c *flowCompany) rulesOnAChange() {
	added := c.must("a supplier", c.create(c.first, "Vendor", map[string]any{"name": "Changing " + uuid.NewString()[:8], "city": "Reno"}), http.StatusCreated)
	id := added.data["id"]

	const onEdit = "record.vendor.update"
	c.put(onEdit, rule{reads: []string{"changed_fields", "before.city"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`'city' in $`, `"Reno"`, `false`, `"This supplier stays in Reno."`},
	}})
	var refusal answer
	c.soon("the second server follows the rule on edits", func() bool {
		refusal = c.edit(c.second, "Vendor", id, map[string]any{"city": "Elko"})
		if refusal.status == http.StatusOK {
			c.must("move it back", c.edit(c.first, "Vendor", id, map[string]any{"city": "Reno"}), http.StatusOK)
		}
		return refusal.status != http.StatusOK
	})
	c.refused("an edit the rule refuses", refusal, onEdit, "This supplier stays in Reno.")
	c.must("an edit of another field", c.edit(c.second, "Vendor", id, map[string]any{"description": "Call first"}), http.StatusOK)

	tier := c.must("a tier", c.create(c.first, "MembershipTier", map[string]any{
		"name": "Closing", "tier_code": uuid.NewString()[:8], "status": "active", "price": 0, "period_months": 12,
	}), http.StatusCreated).data["id"]
	const onTierEdit, onStatus = "record.membershiptier.update", "record.membershiptier.status"
	c.put(onTierEdit, rule{reads: []string{"name"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"Closing"`, `false`, `"This tier is not edited any more."`},
	}})
	c.put(onStatus, rule{reads: []string{"old_status", "new_status"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"inactive"`, `"active"`, `false`, `"Ask the owner to open this tier again."`},
	}})
	c.refused("an edit of the tier", c.edit(c.first, "MembershipTier", tier, map[string]any{"price": 5}), onTierEdit, "This tier is not edited any more.")
	c.must("a move of its status, which is no edit", c.edit(c.first, "MembershipTier", tier, map[string]any{"status": "inactive"}), http.StatusOK)
	c.soon("the second server follows the rule on statuses", func() bool {
		refusal = c.edit(c.second, "MembershipTier", tier, map[string]any{"status": "active"})
		if refusal.status == http.StatusOK {
			c.must("close it again", c.edit(c.first, "MembershipTier", tier, map[string]any{"status": "inactive"}), http.StatusOK)
		}
		return refusal.status != http.StatusOK
	})
	c.refused("a move the rule refuses", refusal, onStatus, "Ask the owner to open this tier again.")

	const onArchive = "record.vendor.archive"
	c.put(onArchive, rule{reads: []string{"city"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"Reno"`, `false`, `"Suppliers from Reno are kept."`},
	}})
	archive := func(server string) answer {
		return c.ask(http.MethodPost, server, fmt.Sprintf("/api/v1/entities/Vendor/%v/archive", id), map[string]any{"reason": "a test"})
	}
	c.refused("an archive the rule refuses", archive(c.first), onArchive, "Suppliers from Reno are kept.")
	for _, key := range []string{onEdit, onTierEdit, onStatus, onArchive} {
		c.turnOff(key)
	}
	c.soon("the second server lets go of the rules", func() bool { return archive(c.second).status == http.StatusOK })
}

// A rule can ask for a role. An owner may do what any role may.
func (c *flowCompany) ruleAboutThePerson() {
	const key = "record.vendor.create"
	c.put(key, rule{reads: []string{"country"}, answers: []string{"require_role"}, rows: [][]string{
		{`"US"`, `"manager"`},
	}})
	supplier := func() map[string]any {
		return map[string]any{"name": "Asked for " + uuid.NewString()[:8], "country": "US"}
	}
	buyer := c.as("inventory_manager")
	c.must("a supplier the rule does not name", buyer.create(c.first, "Vendor", map[string]any{"name": "At home " + uuid.NewString()[:8]}), http.StatusCreated)
	refusal := buyer.create(c.first, "Vendor", supplier())
	c.refused("somebody without the role", refusal, key, `Your company's rule "Company rule" asks for the role manager here.`)
	c.must("somebody with the role", c.as("manager").create(c.first, "Vendor", supplier()), http.StatusCreated)
	c.must("the owner", c.create(c.first, "Vendor", supplier()), http.StatusCreated)
	c.turnOff(key)
}

// A rule is tried on a real record before anyone is held to it, and nothing is
// saved or decided by that.
func (c *flowCompany) tryARule() {
	const key = "record.vendor.update"
	added := c.must("a supplier", c.create(c.first, "Vendor", map[string]any{"name": "Tried on " + uuid.NewString()[:8], "city": "Reno"}), http.StatusCreated)
	draft := rule{reads: []string{"before.city", "city"}, answers: []string{"allowed", "message", "set.description"}, rows: [][]string{
		{`"Reno"`, `"Elko"`, `false`, `"No moves to Elko."`, ``},
		{`"Reno"`, `"Ely"`, `true`, ``, `"Moved"`},
	}}
	try := func(city string) answer {
		return c.must("try the rule", c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/try"), map[string]any{
			"recordId": added.data["id"], "changes": map[string]any{"city": city}, "content": draft.document(),
		}), http.StatusOK)
	}
	if got := try("Elko"); got.data["allowed"] != false || got.data["message"] != "No moves to Elko." {
		c.t.Fatalf("the trial answered %s", got.body)
	}
	got := try("Ely")
	if fills, _ := got.data["fills"].(map[string]any); got.data["allowed"] != true || fills["description"] != "Moved" {
		c.t.Fatalf("the trial answered %s", got.body)
	}
	if got := try("Reno"); got.data["allowed"] != true || got.data["answered"] != false {
		c.t.Fatalf("no row matches, and the trial answered %s", got.body)
	}
	if row := c.read("Vendor", added.data["id"]); row["city"] != "Reno" || row["description"] == "Moved" {
		c.t.Fatalf("a trial changed the supplier: %v", row)
	}
	c.must("an edit under no live rule", c.edit(c.first, "Vendor", added.data["id"], map[string]any{"city": "Elko"}), http.StatusOK)

	fields := c.must("list the fields of a supplier", c.ask(http.MethodGet, c.first, c.automation("/record-fields/Vendor"), nil), http.StatusOK)
	for _, name := range []string{`"payment_terms"`, `"city"`} {
		if !strings.Contains(fields.body, name) {
			c.t.Fatalf("the fields leave out %s: %.400s", name, fields.body)
		}
	}
}

// Documents that waited for an approval chain only follow the company's own
// approval rule once it names them, and no rule that does not.
func (c *flowCompany) approvalRule() {
	const key = "approval.route"
	account := c.must("an account", c.create(c.first, "Account", map[string]any{
		"account_name": "Travel", "account_code": "6100", "account_type": "expense",
	}), http.StatusCreated).data["id"]
	budget := func(server string, total int) map[string]any {
		added := c.must("a budget", c.create(server, "Budget", map[string]any{
			"name": "Budget " + uuid.NewString()[:8], "fiscal_year": "2027",
		}), http.StatusCreated)
		c.must("a line of the budget", c.create(server, "BudgetLine", map[string]any{
			"budget_id": added.data["id"], "account_id": account, "name": "Travel", "amount": total,
			"period_start": "2027-01-01", "period_end": "2027-12-31",
		}), http.StatusCreated)
		c.must("approve a budget", c.do(server, "approveBudget", map[string]any{"id": added.data["id"]}), http.StatusOK)
		return c.read("Budget", added.data["id"])
	}
	if row := budget(c.second, 50000); row["status"] != "approved" {
		c.t.Fatalf("a budget is %v without a rule", row["status"])
	}

	answers := []string{"auto_approve", "primary_approver_role"}
	c.put(key, rule{reads: []string{"entity_type", "amount"}, answers: answers, rows: [][]string{
		{`"budget"`, `> 10000`, `false`, `"supervisor"`},
		{`"budget"`, ``, `true`, `""`},
		{``, ``, `false`, `"company_admin"`},
	}})
	var waiting map[string]any
	c.soon("the second server follows the approval rule", func() bool {
		waiting = budget(c.second, 50000)
		return waiting["status"] == "pending"
	})
	if row := budget(c.second, 500); row["status"] != "approved" {
		c.t.Fatalf("a budget the rule lets through is %v", row["status"])
	}
	var request string
	if err := c.pool.QueryRow(c.t.Context(), `SELECT id::text FROM approval_workflows WHERE entity_id = $1`, waiting["id"]).Scan(&request); err != nil {
		c.t.Fatalf("the request of the budget: %v", err)
	}
	decision := map[string]any{"approval_id": request, "decision": "approved"}
	if got := c.as("inventory_manager").do(c.second, "decideApprovalRequest", decision); got.status < 400 {
		c.t.Fatalf("a role the rule does not name decided: %s", got.body)
	}
	c.must("the supervisor decides", c.as("supervisor").do(c.first, "decideApprovalRequest", decision), http.StatusOK)
	if row := c.read("Budget", waiting["id"]); row["status"] != "approved" {
		c.t.Fatalf("the budget is %v after its approval", row["status"])
	}

	c.put(key, rule{reads: []string{"entity_type"}, answers: answers, rows: [][]string{
		{`"purchase_order"`, `false`, `"supervisor"`},
		{``, `false`, `"company_admin"`},
	}})
	c.soon("a rule that does not name budgets leaves them alone", func() bool {
		return budget(c.second, 50000)["status"] == "approved"
	})
}
