//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// What happens to the records about a company's customers is told to its
// workflows once, with the record as it is then, and a rule of its own can
// refuse it: then nothing of it stays, and a night's work goes on with the next.
func TestFlowsCustomersRecords(t *testing.T) {
	// The links in the mails of a campaign start with it.
	t.Setenv("APP_BASE_URL", "http://shop.test")
	f := clientsFlow{newCustomersFlow(t)}
	f.exec(`INSERT INTO company_mail_accounts (tenant_id, company_id, host, port, from_address) VALUES ($1, $2, '127.0.0.1', 1, 'shop@test.local')`, f.tenantID, f.companyID)
	t.Run("store credit and points", func(t *testing.T) { f.in(t).wallet() })
	t.Run("a membership", func(t *testing.T) { f.in(t).membership() })
	t.Run("a night of renewals", func(t *testing.T) { f.in(t).renewals() })
	t.Run("a segment", func(t *testing.T) { f.in(t).segment() })
	t.Run("a campaign", func(t *testing.T) { f.in(t).campaign() })
	t.Run("an enquiry", func(t *testing.T) { f.in(t).enquiry() })
	t.Run("people and conversations", func(t *testing.T) { f.in(t).contacts() })
	t.Run("two cards of one customer", func(t *testing.T) { f.in(t).twins() })
	t.Run("a credit limit", func(t *testing.T) { f.in(t).creditLimit() })
	t.Run("an article", func(t *testing.T) { f.in(t).article() })
	t.Run("a step of a workflow", func(t *testing.T) { f.in(t).step() })
	t.Run("rules on what people do", func(t *testing.T) { f.in(t).actions() })
}

type clientsFlow struct{ customersFlow }

func (f clientsFlow) in(t *testing.T) clientsFlow { return clientsFlow{f.customersFlow.in(t)} }

func (f clientsFlow) platform() platformFlow { return platformFlow{f.flowCompany} }

// happening is something that changes a record which a module writes itself.
type happening struct {
	what string
	do   func() answer
	// rule is the rule of the company that is asked, and refuses what when
	// describes. One nobody is asked about has none.
	rule string
	when map[string]string
	// record is what changes; for one that is made, made finds it afterwards.
	entity string
	record any
	made   func(answer) any
	// told is what the workflows hear of it, holds what they read there last.
	told  []string
	holds map[string]any
	// asSent is for a record its own service makes: that tells what was sent,
	// without the columns the database fills in.
	asSent bool
}

const shopSaysNo = "The shop says no."

// tells does what happens under the rule that refuses it, which leaves nothing
// behind, and then without the rule. It returns the record.
func (f clientsFlow) tells(h happening) any {
	f.t.Helper()
	if h.rule != "" {
		f.leaves(h.what, func() {
			f.platform().refuseWhen(h.rule, shopSaysNo, h.when)
			f.refused(h.what+", which the rule refuses", h.do(), h.rule, shopSaysNo)
			f.turnOff(h.rule)
		})
	}
	earlier := 0
	if h.record != nil {
		told, _ := f.platform().news(h.record)
		earlier = len(told)
	}
	got := f.must(h.what, h.do(), http.StatusOK, http.StatusCreated)
	record := h.record
	if record == nil {
		record = h.made(got)
	}
	f.hears(h, record, earlier)
	return record
}

// hears fails unless the workflows were told exactly this of the record after
// the earlier news, the last time with every column it has.
func (f clientsFlow) hears(h happening, record any, earlier int) {
	f.t.Helper()
	told, payloads := f.platform().news(record)
	if len(told) < earlier || !slices.Equal(told[earlier:], h.told) {
		f.t.Fatalf("%s: the workflows were told %q after %d, want %q", h.what, told, earlier, h.told)
	}
	if len(h.told) == 0 {
		return
	}
	payload := payloads[len(payloads)-1]
	for name, want := range h.holds {
		if !f.equal(want, payload[name]) {
			f.t.Errorf("%s: the workflows read %v as its %s, want %v", h.what, payload[name], name, want)
		}
	}
	for name, stored := range f.read(h.entity, record) {
		value, there := payload[name]
		// An event names the kind of its record in entity_type.
		if name == "entity_type" || stored == nil || (h.asSent && !there) {
			continue
		}
		if !f.equal(stored, value) {
			f.t.Errorf("%s: the workflows read %v as its %s, and it is %v", h.what, value, name, stored)
		}
	}
}

// equal compares two values as JSON; an amount or a time may be written in two
// ways.
func (clientsFlow) equal(a, b any) bool {
	if x, number := conv.AsFloat64(a); number {
		y, also := conv.AsFloat64(b)
		return also && x == y
	}
	if at := conv.ToTime(a); !at.IsZero() {
		return at.Equal(conv.ToTime(b))
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// leaves fails when a record about a customer differs after what was refused.
func (f clientsFlow) leaves(what string, refused func()) {
	f.t.Helper()
	before := f.books()
	refused()
	for table, now := range f.books() {
		if before[table] != now {
			f.t.Fatalf("%s: refused, it still changed %s", what, table)
		}
	}
}

func (f clientsFlow) books() map[string]string {
	f.t.Helper()
	f.soon("everything that was told is heard", func() bool {
		return f.count(`event_outbox WHERE tenant_id = $1 AND delivered_at IS NULL`, f.tenantID) == 0
	})
	out := map[string]string{"event_outbox": fmt.Sprint(f.count(`event_outbox WHERE tenant_id = $1`, f.tenantID))}
	for _, table := range []string{
		"approval_workflows", "customer_campaign_people", "customer_campaigns", "customer_consents", "customer_contacts", "customer_enquiries",
		"customer_interactions", "customer_segment_members", "customer_segments", "customer_subscriptions", "customer_transactions", "customers",
		"documents", "invoices", "journals", "loyalty_accounts", "loyalty_ledgers", "members", "membership_periods", "outbound_emails", "quotations",
	} {
		out[table] = f.text(`SELECT md5(COALESCE(string_agg(r::text, '|' ORDER BY r::text), '')) FROM `+table+` r WHERE r.tenant_id = $1`, f.tenantID)
	}
	return out
}

// calls is a call of a function that can be made again.
func (f clientsFlow) calls(function string, payload map[string]any) func() answer {
	return func() answer {
		f.t.Helper()
		return f.do(f.first, function, payload)
	}
}

func (clientsFlow) named(field string) func(answer) any {
	return func(got answer) any { return got.data[field] }
}

func (clientsFlow) becomes(status string) map[string]string {
	return map[string]string{"new_status": fmt.Sprintf("%q", status)}
}

func (f clientsFlow) wallet() {
	customer := f.regular()
	f.tells(happening{
		what: "store credit", do: f.calls("issueGoodwillStoreCredit", map[string]any{"customer_id": customer, "amount": 20, "reason": "A cold coffee", "idempotency_key": uuid.NewString()}),
		entity: "CustomerTransaction", made: f.named("transaction_id"),
		told: []string{"CustomerTransaction created"}, holds: map[string]any{"amount": 20, "balance_after": 20, "customer_id": customer},
	})
	points := func(action string, n float64) func() answer {
		payload := map[string]any{"customer_id": customer, "points": n, "reference_type": "goodwill", "reference_id": uuid.NewString()}
		return func() answer { return f.ask(http.MethodPost, f.first, "/api/v1/loyalty/"+action, payload) }
	}
	account := f.tells(happening{
		what: "the first points", rule: "record.loyaltyaccount.create", when: map[string]string{"customer_id": fmt.Sprintf("%q", customer)}, do: points("award", 100),
		entity: "LoyaltyAccount", made: func(answer) any { return f.text(`SELECT id FROM loyalty_accounts WHERE customer_id = $1`, customer) },
		told: []string{"LoyaltyAccount created"}, holds: map[string]any{"total_points": 100, "total_earned": 100},
	})
	for _, h := range []happening{
		{what: "more points", do: points("award", 50), holds: map[string]any{"total_points": 150, "total_earned": 150}},
		{what: "points that are spent", do: points("redeem", 30), holds: map[string]any{"total_points": 120, "total_redeemed": 30}},
	} {
		h.entity, h.record, h.told = "LoyaltyAccount", account, []string{"LoyaltyAccount updated"}
		f.tells(h)
	}
	lines := strings.Fields(f.text(`SELECT string_agg(id, ' ' ORDER BY created_at) FROM loyalty_ledgers WHERE customer_id = $1`, customer))
	for i, points := range []int{100, 50, -30} {
		f.hears(happening{what: "a line of the account", entity: "LoyaltyLedger", told: []string{"LoyaltyLedger created"}, holds: map[string]any{"points": points, "account_id": account}}, lines[i], 0)
	}
}

func (f clientsFlow) membership() {
	plan := f.tier("Patrons "+uuid.NewString()[:8], map[string]any{"price": 80})
	customer := f.regular()
	member := f.tells(happening{
		what: "a membership that is sold", rule: "record.member.status", when: f.becomes("active"),
		do:     f.calls("sellMembership", map[string]any{"customer_id": customer, "membership_tier_id": plan, "idempotency_key": uuid.NewString()}),
		entity: "Member", made: f.named("member_id"),
		told: []string{"Member created", "Member status_changed to active"}, holds: map[string]any{"customer_id": customer, "membership_tier_id": plan},
	})
	ends := f.text(`SELECT (expires_at + interval '1 year')::date::text FROM members WHERE id = $1`, member)
	about := func(h happening) {
		f.t.Helper()
		h.entity, h.record = "Member", member
		f.tells(h)
	}
	about(happening{
		what: "a renewal", rule: "action.renewMembership", when: map[string]string{"id": fmt.Sprintf("%q", member)},
		do:   f.calls("renewMembership", map[string]any{"id": member, "idempotency_key": uuid.NewString()}),
		told: []string{"Member updated"},
	})
	if got := f.text(`SELECT expires_at::date::text FROM members WHERE id = $1`, member); got != ends {
		f.t.Errorf("the renewed membership ends on %s, want %s", got, ends)
	}
	about(happening{
		what: "a suspension", rule: "record.member.status", when: f.becomes("suspended"),
		do:   f.calls("suspendMembership", map[string]any{"id": member, "reason": "Lost card"}),
		told: []string{"Member status_changed to suspended"}, holds: map[string]any{"suspension_reason": "Lost card"},
	})
}

// renewals: what the night does to a subscription is told and can be refused,
// and one that is refused holds nobody else up.
func (f clientsFlow) renewals() {
	const onStatus = "record.customersubscription.status"
	f.put(dunningKey, rule{reads: []string{"days_overdue"}, answers: []string{"action", "resume_when_paid", "reason"}, rows: [][]string{
		{`> 20`, `"suspend"`, `true`, `"We waited three weeks."`},
		{`> 10`, `"suspend"`, ``, `"We waited ten days."`},
		{``, `"none"`, ``, ``},
	}})
	f.platform().refuseWhen(onStatus, shopSaysNo, map[string]string{"new_status": `"paused"`, "plan_name": `"Tea"`})
	f.startRenewals()

	billed, _, _ := f.subscription(1)
	f.hears(happening{
		what: "a subscription that is billed", entity: "CustomerSubscription", told: []string{"CustomerSubscription updated"}, holds: map[string]any{"status": "active"},
	}, billed, 2)
	kept, _, _ := f.subscription(30)
	f.exec(`UPDATE customer_subscriptions SET plan_name = 'Tea' WHERE id = $1`, kept)
	row := func() string {
		f.t.Helper()
		return f.text(`SELECT s::text FROM customer_subscriptions s WHERE id = $1`, kept)
	}
	was := row()
	// Two of them wait for a payment: one starts again by itself after it.
	alone, payer, invoice := f.subscription(30)
	asked, other, debt := f.subscription(15)
	f.night()
	if row() != was || f.count(`outbound_emails WHERE entity_id = $1`, kept) != 0 {
		f.t.Fatalf("a pause the rule refuses left something behind: %s", row())
	}
	for _, id := range []any{alone, asked} {
		f.hears(happening{what: "a pause", entity: "CustomerSubscription", told: []string{"CustomerSubscription status_changed to paused"}}, id, 3)
		if n := f.count(`audit_logs WHERE entity_type = 'CustomerSubscription' AND entity_id = $1 AND action = 'renewal' AND user_id = 'system' AND changes::text LIKE '%paused%'`, id); n != 1 {
			f.t.Errorf("the audit log says %d times that the night paused it", n)
		}
	}
	f.pay(payer, invoice, 49)
	f.pay(other, debt, 49)
	invoices := f.count(`invoices WHERE subscription_id = $1`, alone)
	f.night()
	f.hears(happening{
		what: "a paid subscription that starts again", entity: "CustomerSubscription",
		told: []string{"CustomerSubscription status_changed to active"},
	}, alone, 4)
	f.unpaidIs("a paid subscription nobody starts again", asked, "paused", "", 0)
	if n := f.count(`invoices WHERE subscription_id = $1`, alone); n != invoices {
		f.t.Fatalf("the time it was paused was billed: %d invoices after %d", n, invoices)
	}
	f.turnOff(onStatus)
	f.turnOff(dunningKey)
}

// everybody is a segment of the customers of a city, with its rules set.
func (f clientsFlow) everybody(city string) any {
	f.t.Helper()
	id := f.must("a segment", f.create(f.first, "CustomerSegment", map[string]any{"code": city, "name": "People of " + city}), http.StatusCreated).data["id"]
	f.must("its rules", f.do(f.first, "setSegmentRules", f.livingIn(id, city)), http.StatusOK)
	return id
}

func (clientsFlow) livingIn(segment any, city string) map[string]any {
	return map[string]any{"segment_id": segment, "match": "all", "rules": []map[string]any{{"field": "city", "op": "in", "value": []string{city}}}}
}

// neighbour is a customer in a city who agreed to marketing.
func (f clientsFlow) neighbour(city string) any {
	f.t.Helper()
	id := f.regular()
	f.must("an address", f.edit(f.first, "Customer", id, map[string]any{"billing_city": city}), http.StatusOK)
	f.must("a consent", f.do(f.first, "recordCustomerConsent", map[string]any{"customer_id": id, "kind": "marketing", "granted": true, "source": "paper"}), http.StatusOK)
	return id
}

func (f clientsFlow) segment() {
	first := f.neighbour("Aswan")
	id := f.must("a segment", f.create(f.first, "CustomerSegment", map[string]any{"code": "Aswan", "name": "People of Aswan"}), http.StatusCreated).data["id"]
	about := func(h happening) {
		f.t.Helper()
		h.entity, h.record = "CustomerSegment", id
		f.tells(h)
	}
	about(happening{
		what: "the rules of a segment", rule: "action.setSegmentRules", when: map[string]string{"match": `"all"`}, do: f.calls("setSegmentRules", f.livingIn(id, "Aswan")),
		told:  []string{"CustomerSegment updated"},
		holds: map[string]any{"customer_count": 1, "entered_count": 1, "entered_customer_ids": []any{first}, "left_count": 0},
	})
	refresh := f.calls("refreshSegment", map[string]any{"segment_id": id})
	about(happening{what: "another look that finds nothing new", do: refresh})
	second := f.neighbour("Aswan")
	f.must("somebody moves", f.edit(f.first, "Customer", first, map[string]any{"billing_city": "Luxor"}), http.StatusOK)
	about(happening{
		what: "somebody who comes and somebody who goes", do: refresh, told: []string{"CustomerSegment updated"},
		holds: map[string]any{"customer_count": 1, "entered_customer_ids": []any{second}, "left_customer_ids": []any{first}},
	})

	f.exec(`UPDATE customer_segments SET rules = '[{"field": "a field that is gone"}]' WHERE id = $1`, id)
	news, _ := f.platform().news(id)
	for i, h := range []happening{
		{what: "a segment that cannot be worked out", told: []string{"CustomerSegment updated"}},
		{what: "the same trouble a second time"},
	} {
		if got := refresh(); got.status < http.StatusBadRequest {
			f.t.Fatalf("%s: %+v", h.what, got)
		}
		h.entity = "CustomerSegment"
		f.hears(h, id, len(news)+i)
	}
	if f.read("CustomerSegment", id)["refresh_problem"] == "" {
		f.t.Fatal("the segment does not say why it could not be worked out")
	}
}

func (f clientsFlow) campaign() {
	reader := f.neighbour("Dahab")
	segment := f.everybody("Dahab")
	campaign := func() any {
		f.t.Helper()
		return f.must("a campaign", f.create(f.first, "CustomerCampaign", map[string]any{
			"name": "Spring", "segment_id": segment, "subject": "Spring for {name}", "message": "New beans are here.",
		}), http.StatusCreated).data["id"]
	}
	start := func(id any) happening {
		return happening{
			what: "a campaign that starts", rule: "record.customercampaign.status", when: f.becomes("sending"), do: f.calls("startCampaign", map[string]any{"campaign_id": id}),
			entity: "CustomerCampaign", record: id, told: []string{"CustomerCampaign status_changed to sending"}, holds: map[string]any{"people_count": 1},
		}
	}
	stopped := campaign()
	f.tells(start(stopped))
	f.tells(happening{
		what: "a campaign that is stopped", rule: "record.customercampaign.status", when: f.becomes("stopped"), do: f.calls("stopCampaign", map[string]any{"campaign_id": stopped}),
		entity: "CustomerCampaign", record: stopped, told: []string{"CustomerCampaign status_changed to stopped"},
	})

	sent := campaign()
	f.tells(start(sent))
	const letter, trouble = `outbound_emails WHERE kind = 'campaign' AND entity_id = $1`, "The mail server does not answer."
	f.exec(`UPDATE company_mail_accounts SET problem = $2 WHERE tenant_id = $1`, f.tenantID, trouble)
	f.platform().runJobs("customers")
	f.soon("the campaign waits", func() bool { return f.text(`SELECT waiting_for FROM customer_campaigns WHERE id = $1`, sent) != "" })
	f.hears(happening{what: "a campaign that waits", entity: "CustomerCampaign", told: []string{"CustomerCampaign updated"}, holds: map[string]any{"waiting_for": trouble}}, sent, 2)
	f.exec(`UPDATE company_mail_accounts SET problem = '' WHERE tenant_id = $1`, f.tenantID)
	f.platform().runJobs("customers")
	f.soon("the mail is written", func() bool { return f.count(letter, reader) == 1 })
	f.hears(happening{what: "a campaign that goes on", entity: "CustomerCampaign", told: []string{"CustomerCampaign updated"}, holds: map[string]any{"waiting_for": ""}}, sent, 3)
	_, secret, _ := strings.Cut(f.text(`SELECT unsubscribe_url FROM `+letter, reader), "/stop-emails/")
	f.tells(happening{
		what: "a reader who wants no more", do: func() answer {
			return f.ask(http.MethodPost, f.first, "/api/v1/public/stop-emails", map[string]any{"token": secret})
		},
		entity: "Customer", record: reader, told: []string{"customer.updated"}, holds: map[string]any{"consent_marketing": false},
	})

	// The mail has left: that the campaign is over is a fact, whatever a rule says.
	f.platform().refuseWhen("record.customercampaign.status", shopSaysNo, f.becomes("sent"))
	f.exec(`UPDATE customer_campaign_people SET status = 'sent', settled_at = now() WHERE campaign_id = $1`, sent)
	f.platform().runJobs("customers")
	f.soon("the campaign is over", func() bool { return f.text(`SELECT status FROM customer_campaigns WHERE id = $1`, sent) == "sent" })
	f.hears(happening{what: "a campaign that is over", entity: "CustomerCampaign", told: []string{"CustomerCampaign status_changed to sent"}}, sent, 4)
	f.turnOff("record.customercampaign.status")
}

func (f clientsFlow) asks(person string) any {
	f.t.Helper()
	return f.must("an enquiry", f.create(f.first, "CustomerEnquiry", map[string]any{
		"title": "Coffee for an office", "person_name": person, "organisation": person + " Ltd", "email": uuid.NewString()[:8] + "@office.test", "source": "phone",
	}), http.StatusCreated).data["id"]
}

func (f clientsFlow) enquiry() {
	id := f.asks("Omar")
	about := func(h happening) {
		f.t.Helper()
		h.entity, h.record = "CustomerEnquiry", id
		f.tells(h)
	}
	convert := happening{
		what: "an enquiry that becomes a customer", rule: "record.customer.create", when: map[string]string{"full_name": `"Omar Ltd"`},
		do:   f.calls("convertEnquiry", map[string]any{"enquiry_id": id, "quotation": true}),
		told: []string{"CustomerEnquiry status_changed to quoted"},
	}
	f.leaves("an enquiry that may not move", func() {
		f.platform().refuseWhen("record.customerenquiry.status", shopSaysNo, f.becomes("quoted"))
		f.refused("an enquiry that may not move", convert.do(), "record.customerenquiry.status", shopSaysNo)
		f.turnOff("record.customerenquiry.status")
	})
	about(convert)
	customer := f.read("CustomerEnquiry", id)["customer_id"]
	f.hears(happening{
		what: "the customer it makes", entity: "Customer", asSent: true, told: []string{"customer.created"}, holds: map[string]any{"full_name": "Omar Ltd", "customer_type": "business"},
	}, customer, 0)

	settle := func(outcome string) func() answer {
		return f.calls("settleEnquiry", map[string]any{"enquiry_id": id, "outcome": outcome, "reason": "Too far away"})
	}
	about(happening{
		what: "an enquiry that is lost", rule: "record.customerenquiry.status", when: f.becomes("lost"), do: settle("lost"),
		told: []string{"CustomerEnquiry status_changed to lost"}, holds: map[string]any{"lost_reason": "Too far away"},
	})
	about(happening{what: "one that is opened again", do: settle("open"), told: []string{"CustomerEnquiry status_changed to quoted"}})
}

func (f clientsFlow) contacts() {
	customer := f.regular()
	about := func(what, function string, payload map[string]any) {
		f.t.Helper()
		payload["customer_id"] = customer
		f.tells(happening{
			what: what, rule: "action." + function, when: map[string]string{"customer_id": fmt.Sprintf("%q", customer)}, do: f.calls(function, payload),
			entity: "Customer", record: customer, told: []string{"customer.updated"},
		})
	}
	about("a person who is added", "saveCustomerContact", map[string]any{"name": "Dina", "email": "dina@office.test", "gets_invoices": true})
	about("a person who leaves", "removeCustomerContact", map[string]any{
		"id": f.text(`SELECT id FROM customer_contacts WHERE customer_id = $1`, customer),
	})

	call := f.tells(happening{
		what: "a call", rule: "record.customerinteraction.create", when: map[string]string{"channel": `"call"`},
		do: f.calls("logInteraction", map[string]any{
			"entity_type": "customer", "entity_id": customer, "channel": "call", "direction": "inbound", "subject": "The new grinder",
			"follow_up_at": time.Now().UTC().AddDate(0, 0, 3).Format(time.RFC3339),
		}),
		entity: "CustomerInteraction", asSent: true, told: []string{"CustomerInteraction created"}, holds: map[string]any{"subject": "The new grinder"},
		made: func(answer) any { return f.text(`SELECT id FROM customer_interactions WHERE entity_id = $1`, customer) },
	})
	done := happening{
		what: "a call that was answered", do: f.calls("finishFollowUp", map[string]any{"kind": "contact", "id": call}),
		entity: "CustomerInteraction", record: call, told: []string{"CustomerInteraction updated"}, holds: map[string]any{"followed_up_by": f.userID},
	}
	f.tells(done)
	done.what, done.told = "the same said again", nil
	f.tells(done)
}

func (f clientsFlow) twins() {
	kept, joined := f.regular(), f.regular()
	f.tells(happening{
		what: "two cards that become one", rule: "action.mergeCustomers", when: map[string]string{"keep_id": fmt.Sprintf("%q", kept)},
		do:     f.calls("mergeCustomers", map[string]any{"keep_id": kept, "join_id": joined}),
		entity: "Customer", record: kept, told: []string{"customer.updated"},
	})
	f.hears(happening{
		what: "the card that is closed", entity: "Customer", told: []string{"customer.updated"}, holds: map[string]any{"merged_into_id": kept, "archived": true},
	}, joined, 1)
}

func (f clientsFlow) creditLimit() {
	const key = "approval.route"
	clerk := f.as("sales_rep")
	customer := f.regular()
	limit := func(what string, do func() answer, holds map[string]any) {
		f.t.Helper()
		f.tells(happening{what: what, do: do, entity: "Customer", record: customer, told: []string{"customer.updated"}, holds: holds})
	}
	ask := func(amount float64) func() answer {
		return func() answer {
			return clerk.edit(f.first, "Customer", customer, map[string]any{"credit_limit": amount})
		}
	}
	limit("a limit that is asked for", ask(500), map[string]any{"requested_credit_limit": 500, "credit_limit": nil})
	limit("the limit that is granted", func() answer {
		return f.do(f.first, "decideApprovalRequest", map[string]any{
			"approval_id": f.text(`SELECT id::text FROM approval_workflows WHERE entity_id = $1 AND status = 'pending'`, customer), "decision": "approved",
		})
	}, map[string]any{"requested_credit_limit": nil, "credit_limit": 500, "allow_credit": true})

	f.put(key, rule{reads: []string{"amount"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{{``, `true`, `""`}}})
	f.must("a limit the company's rule grants at once", ask(700)(), http.StatusOK)
	f.platform().heard("it", customer, "customer.created", "customer.updated", "customer.updated", "customer.updated")
	if got := f.read("Customer", customer)["credit_limit"]; got != 700.0 {
		f.t.Fatalf("the limit is %v", got)
	}
	f.turnOff(key)
}

func (f clientsFlow) article() {
	editor := f.as("company_admin")
	id := f.must("an article", f.create(f.first, "Document", map[string]any{"title": "How we grind", "content": "Coarse."}), http.StatusCreated).data["id"]
	about := func(who *flowCompany, h happening, fields map[string]any) {
		f.t.Helper()
		h.entity, h.record = "Document", id
		h.do = func() answer { return who.edit(f.first, "Document", id, fields) }
		f.tells(h)
	}
	about(f.flowCompany, happening{what: "an article that is sent for review", told: []string{"Document updated"}}, map[string]any{"approval_status": "pending_review"})
	about(editor, happening{
		what: "an article that is approved", rule: "record.document.status", when: f.becomes("published"), told: []string{"Document status_changed to published"},
	}, map[string]any{"approval_status": "approved"})
	about(f.flowCompany, happening{
		what: "a new text of its author", told: []string{"Document updated"}, holds: map[string]any{"approval_status": "pending_review", "status": "published"},
	}, map[string]any{"content": "Fine."})
}

// step: a workflow carries out the actions of an enquiry.
func (f clientsFlow) step() {
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	path := f.automation("/workflows")
	made := f.must("save a workflow", f.ask(http.MethodPost, f.first, path, map[string]any{
		"name": "Everybody who asks is a customer", "trigger": "erp_event", "enabled": true,
		"nodes": []map[string]any{
			{"id": "trigger", "name": "Somebody asks", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{input("eventName", "entity.created"), input("entityType", "CustomerEnquiry")}},
			{"id": "convert", "name": "Make them a customer", "type": "erp-record-action", "x": 420, "y": 160, "inputs": []map[string]any{
				input("entityType", "CustomerEnquiry"), input("entityId", "{{entity.id}}"), input("action", "convert"),
			}},
			{"id": "won", "name": "We won them", "type": "erp-record-action", "x": 760, "y": 160, "inputs": []map[string]any{
				input("entityType", "CustomerEnquiry"), input("entityId", "{{entity.id}}"), input("action", "won"),
			}},
		},
		"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "convert"}, {"id": "e2", "source": "convert", "target": "won"}},
	}), http.StatusCreated)
	one := path + "/" + fmt.Sprint(made.data["id"])
	f.must("publish it", f.ask(http.MethodPost, f.first, one+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
	id := f.asks("Salma")
	f.soon("the workflow makes a customer of them and wins them", func() bool { return f.read("CustomerEnquiry", id)["status"] == "won" })
	if name := f.read("Customer", f.read("CustomerEnquiry", id)["customer_id"])["full_name"]; name != "Salma Ltd" {
		f.t.Fatalf("the workflow made %v a customer", name)
	}
	f.must("delete it", f.ask(http.MethodDelete, f.first, one, nil), http.StatusOK, http.StatusNoContent)
}

// actions: a rule on what people do reads the record they do it to.
func (f clientsFlow) actions() {
	f.neighbour("Siwa")
	segment := f.everybody("Siwa")
	campaign := f.must("a campaign", f.create(f.first, "CustomerCampaign", map[string]any{
		"name": "Dates", "segment_id": segment, "subject": "Dates for {name}", "message": "They are ripe.",
	}), http.StatusCreated).data["id"]
	customer := f.regular()
	f.must("a page for customers", f.do(f.first, "saveCustomerPage", map[string]any{"open": true}), http.StatusOK)
	for _, action := range []struct {
		function, field, cell string
		payload               map[string]any
	}{
		{"startCampaign", "name", `"Dates"`, map[string]any{"campaign_id": campaign}},
		{"stopCampaign", "status", `"sending"`, map[string]any{"campaign_id": campaign}},
		{"refreshSegment", "customer_count", `> 0`, map[string]any{"segment_id": segment}},
		{"convertEnquiry", "source", `"phone"`, map[string]any{"enquiry_id": f.asks("Hany")}},
		{"settleEnquiry", "person_name", `"Laila"`, map[string]any{"enquiry_id": f.asks("Laila"), "outcome": "won"}},
		{"sendCustomerPageLink", "status", `"active"`, map[string]any{"customer_id": customer}},
		{"endCustomerPageVisits", "status", `"active"`, map[string]any{"customer_id": customer}},
	} {
		key, do := "action."+action.function, f.calls(action.function, action.payload)
		f.leaves(key, func() {
			f.platform().refuseWhen(key, shopSaysNo, map[string]string{action.field: action.cell})
			f.refused(key, do(), key, shopSaysNo)
			f.turnOff(key)
		})
		f.must(action.function+" without the rule", do(), http.StatusOK)
	}
}
