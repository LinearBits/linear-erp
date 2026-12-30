//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/customers"
	subscriptionsservice "github.com/LinearBits/linear-erp/internal/modules/subscriptions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// What a shop's customers pay, own and are told, attacked: the first night the
// renewals run, points and tiers through everything that can happen to them,
// and the company's own rules on every way to the same result.
func TestFlowsProveCustomers(t *testing.T) {
	f := proofFlow{newCustomersFlow(t)}
	f.startRenewals()
	t.Run("the first night of the renewals", func(t *testing.T) { f.in(t).firstNight() })
	t.Run("a renewal that cannot be billed", func(t *testing.T) { f.in(t).refusedRenewals() })
	t.Run("two servers and a stop half way", func(t *testing.T) { f.in(t).twoServers() })
	t.Run("a company elsewhere", func(t *testing.T) { f.in(t).elsewhere() })
	t.Run("a customer with a new name", func(t *testing.T) { f.in(t).newNames() })
	t.Run("a pause that ends once it is paid", func(t *testing.T) { f.in(t).pauseUntilPaid() })
	t.Run("what people do is done by itself", func(t *testing.T) { f.in(t).byItself() })
	t.Run("every way to a tier", func(t *testing.T) { f.in(t).waysToATier() })
	t.Run("the rule of somebody else", func(t *testing.T) { f.in(t).neighbors() })
	t.Run("who does a task", func(t *testing.T) { f.in(t).assignees() })
	t.Run("points without a rule", func(t *testing.T) { f.in(t).points() })
	t.Run("points under rules of the company", func(t *testing.T) { f.in(t).ruledPoints() })
}

type proofFlow struct{ customersFlow }

func (f proofFlow) in(t *testing.T) proofFlow { return proofFlow{f.customersFlow.in(t)} }

// branch is another company of the workspace, with books of its own.
func (f proofFlow) branch(name, currency, zone string) proofFlow {
	f.t.Helper()
	other := *f.flowCompany
	other.companyID = uuid.NewString()
	f.exec(`INSERT INTO companies (id, tenant_id, name, currency, timezone) VALUES ($1, $2, $3, $4, $5)`, other.companyID, f.tenantID, name, currency, zone)
	f.flowCompany = &other
	f.must("the chart of accounts of "+name, f.do(f.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	f.must("a tax zone of "+name, f.create(f.first, "TaxZone", map[string]any{"name": "Home", "country_code": "US", "is_default": true}), http.StatusCreated)
	return f
}

// since is an active subscription of 49 a month whose first bill was due so
// many months ago, on a server that never sent one.
func (f proofFlow) since(customer any, months int, fields map[string]any) any {
	f.t.Helper()
	row := map[string]any{
		"customer_id": customer, "plan_name": "Beans", "subscription_number": "SUB-" + uuid.NewString()[:8],
		"billing_cycle": "monthly", "amount": 49, "currency": "USD",
	}
	maps.Copy(row, fields)
	id := f.must("a subscription", f.create(f.first, "CustomerSubscription", row), http.StatusCreated).data["id"]
	f.must("start it", f.do(f.first, "activateSubscription", map[string]any{"id": id}), http.StatusOK)
	f.exec(`UPDATE customer_subscriptions SET billing_anchor = COALESCE(billing_anchor, next_billing_date), next_billing_date = (next_billing_date - make_interval(months => $2))::date WHERE id = $1`, id, months)
	return id
}

// billed fails unless the night left the subscription with so many invoices.
func (f proofFlow) billed(what string, id any, want int) {
	f.t.Helper()
	if got := f.count(`invoices WHERE subscription_id = $1`, id); got != want {
		f.t.Errorf("%s: %d invoices, want %d", what, got, want)
	}
}

func (f proofFlow) firstNight() {
	today := time.Now().UTC().Format(time.DateOnly)
	due := f.since(f.regular(), 0, nil)
	missed := f.since(f.regular(), 3, nil)
	long := f.since(f.regular(), 30, nil)
	paused := f.since(f.regular(), 3, nil)
	f.must("pause one", f.do(f.first, "pauseSubscription", map[string]any{"id": paused}), http.StatusOK)
	cancelled := f.since(f.regular(), 3, nil)
	f.must("cancel one", f.do(f.first, "cancelSubscription", map[string]any{"id": cancelled, "reason": "They moved"}), http.StatusOK)
	pending := f.must("one that never started", f.create(f.first, "CustomerSubscription", map[string]any{
		"customer_id": f.regular(), "billing_cycle": "monthly", "amount": 49, "next_billing_date": "2026-01-01",
	}), http.StatusCreated).data["id"]
	archived := f.since(f.regular(), 3, nil)
	f.exec(`UPDATE customer_subscriptions SET archived = true WHERE id = $1`, archived)
	plan := f.must("a plan with a trial", f.create(f.first, "SubscriptionPlan", map[string]any{"name": "Try it", "status": "active", "price_monthly": 49, "trial_days": 14}), http.StatusCreated).data["id"]
	trial := f.since(f.regular(), 0, map[string]any{"plan_id": plan})
	closed, without := f.branch("Closed", "USD", "UTC"), f.branch("Without the app", "USD", "UTC")
	ofClosed, ofWithout := closed.since(closed.regular(), 3, nil), without.since(without.regular(), 3, nil)
	f.exec(`UPDATE companies SET archived = true WHERE id = $1`, closed.companyID)
	f.exec(`INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status)
		SELECT gen_random_uuid()::text, $1, $2, id, code, false, 'inactive' FROM modules WHERE code = 'subscriptions' AND deleted_at IS NULL`, f.tenantID, without.companyID)

	f.exec(`UPDATE tenants SET is_active = false WHERE id = $1`, f.tenantID)
	f.night()
	f.billed("in a suspended workspace", due, 0)
	f.exec(`UPDATE tenants SET is_active = true WHERE id = $1`, f.tenantID)
	f.night()
	f.billed("in a company that is closed", ofClosed, 0)
	f.billed("in a company without the app", ofWithout, 0)
	f.billed("one that is due", due, 1)
	f.billed("one that missed three months", missed, 4)
	f.billed("one that missed thirty", long, 24)
	f.billed("a paused one", paused, 0)
	f.billed("a cancelled one", cancelled, 0)
	f.billed("one that never started", pending, 0)
	f.billed("an archived one", archived, 0)
	f.billed("one in its trial", trial, 0)
	if n := f.count(`(SELECT DISTINCT notes FROM invoices WHERE subscription_id = $1 AND invoice_date::date = $2::date
			AND due_at::date = $2::date AND status = 'sent' AND total = 49) periods`, missed, today); n != 4 {
		f.t.Errorf("%d of the four periods have an invoice that is dated and due today", n)
	}
	f.night()
	f.billed("a second night, one that is due", due, 1)
	f.billed("a second night, one that missed three months", missed, 4)
	f.billed("a second night, one that missed thirty", long, 31)
	// The renewals of the tests that follow run without asking for the app.
	f.exec(`UPDATE companies SET archived = true WHERE id = $1`, without.companyID)
}

// problem runs the renewals once and answers what the run says went wrong.
func (f proofFlow) problem() string {
	f.t.Helper()
	asked := time.Now()
	if !jobs.RunNow(renewalsJob) {
		f.t.Fatal("the renewals have no timer")
	}
	f.soon("the renewals", func() bool {
		return f.count("job_runs WHERE job_key = $1 AND started_at >= $2 AND finished_at IS NOT NULL", renewalsJob, asked) == 1
	})
	return f.text(`SELECT COALESCE(max(error), '') FROM job_runs WHERE job_key = $1 AND started_at >= $2`, renewalsJob, asked)
}

// A subscription that finance or a rule of the company does not let the night
// bill holds nobody back. It says why, and whoever set it up is told once.
func (f proofFlow) refusedRenewals() {
	const invoices = "record.invoice.create"
	due := func(fields map[string]any) (id, customer any) {
		customer = f.regular()
		return f.since(customer, 1, fields), customer
	}
	problem := func(id any) any {
		payload, _ := f.read("CustomerSubscription", id)["raw_payload"].(map[string]any)
		return payload["billing_problem"]
	}
	notices := func() string {
		return f.text(`SELECT COALESCE(string_agg(title || ': ' || message || ' ' || COALESCE(action_url, ''), E'\n'), '') FROM notifications
			WHERE tenant_id = $1 AND auth_user_id = $2 AND type = 'recurring_invoice'`, f.tenantID, f.userID)
	}
	fine, _ := due(nil)
	ofGone, gone := due(nil)
	f.exec(`UPDATE customers SET archived = true WHERE id = $1`, gone)
	ofBarred, barred := due(nil)
	f.exec(`UPDATE customers SET status = 'blocked' WHERE id = $1`, barred)
	euros, _ := due(map[string]any{"currency": "EUR"})
	free, _ := due(nil)
	f.exec(`UPDATE customer_subscriptions SET amount = 0 WHERE id = $1`, free)
	ruled, _ := due(map[string]any{"subscription_number": "SUB-RULED"})
	platformFlow{f.flowCompany}.refuseWhen(invoices, "Ask Mona before you bill this", map[string]string{"reference": `"SUB-RULED"`})
	waiting := map[any]string{
		ofGone: "This customer is blocked or archived", ofBarred: "This customer is blocked or archived",
		euros: "there is no EUR/USD exchange rate", free: "This subscription has no price; enter its amount.", ruled: "Ask Mona before you bill this.",
	}

	for _, night := range []string{"the first night", "the second night"} {
		f.night()
		f.billed(night+", one with nothing against it", fine, 2)
		for id, words := range waiting {
			f.billed(night+", "+words, id, 0)
			if got := fmt.Sprint(problem(id)); !strings.Contains(got, words) {
				f.t.Errorf("%s: the subscription says %q, want %q", night, got, words)
			}
		}
		if got, want := notices(), "5 subscriptions were not billed: The overview of your subscriptions says why. They are tried again every night. /erp/subscriptions"; got != want {
			f.t.Fatalf("%s: whoever set them up reads %q, want %q", night, got, want)
		}
	}

	f.exec(`UPDATE customers SET archived = false, status = 'active' WHERE id = ANY ($1)`, []any{gone, barred})
	f.must("a rate", f.create(f.first, "ExchangeRate", map[string]any{"from_currency": "EUR", "to_currency": "USD", "rate": 1.1, "effective_date": time.Now().UTC().Format(time.DateOnly)}), http.StatusCreated)
	f.must("a price", f.edit(f.first, "CustomerSubscription", free, map[string]any{"amount": 49}), http.StatusOK)
	f.turnOff(invoices)
	f.night()
	for id, words := range waiting {
		f.billed("put right, "+words, id, 2)
		if got := problem(id); got != nil {
			f.t.Errorf("billed again, the subscription still says %q", got)
		}
	}

	// One alone is told by its name, and so is a rule that cannot run. The run
	// fails then, so it is tried again within the hour.
	f.put(invoices, rule{reads: []string{"reference"}, answers: []string{"allowed"}, rows: [][]string{{``, `reference`}}})
	var broken any
	f.soon("the broken rule counts", func() bool {
		broken, _ = due(map[string]any{"subscription_number": "BROKEN-" + uuid.NewString()[:8]})
		return f.problem() == "1 subscription renewal(s) failed" && f.count(`invoices WHERE subscription_id = $1`, broken) == 0
	})
	want := `was not billed: Your company's rule "Company rule" could not check this, so nothing was saved. Correct the rule or turn it off, then try again.`
	if got := notices(); !strings.Contains(got, "Beans BROKEN-") || !strings.Contains(got, want) {
		f.t.Errorf("under a broken rule they read %q, want %q", got, want)
	}
	f.turnOff(invoices)
	f.soon("the rule is off", func() bool {
		return f.problem() == "" && f.count(`invoices WHERE subscription_id = $1`, broken) == 2
	})
}

// renewals is the job as another server would run it, for this workspace only.
// made, when set, is told of every invoice before it is saved.
func (f proofFlow) renewals(server *testServer, made func()) *subscriptionsservice.RenewalJob {
	invoices, deps := crud.DefaultRegistry().Get("Invoice"), server.core.services.Deps
	return subscriptionsservice.NewRenewalJob(f.pool, deps.TxMgr, func() subscriptionsservice.InvoiceCreator {
		return invoiceMaker(func(ctx context.Context, data map[string]any) (map[string]any, error) {
			out, err := invoices.Create(ctx, data)
			if made != nil {
				made()
			}
			return out, err
		})
	}, func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }).
		WithInvoiceReads(pluginkit.NewPort(deps.Registry, pluginkit.FinanceDocumentsCapability).Resolve).
		WithInvoiceEmails(func(ctx context.Context) (plugincaps.InvoiceEmailPort, bool, error) {
			return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.InvoiceEmailCapability)
		}).
		WithDunningMail(deps)
}

type invoiceMaker func(ctx context.Context, data map[string]any) (map[string]any, error)

func (m invoiceMaker) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	return m(ctx, data)
}

// Every period is billed once, though two servers run the night at the same
// time and one of them stops in the middle of an invoice.
func (f proofFlow) twoServers() {
	server := f.here()
	ids := make([]any, 12)
	for i := range ids {
		ids[i] = f.since(f.regular(), 2, map[string]any{"email_invoices": "yes"})
	}
	stopping, stop := context.WithCancel(f.t.Context())
	defer stop()
	invoices := 0
	half := f.renewals(server, func() {
		if invoices++; invoices == 14 {
			stop()
		}
	})
	if err := half.RunDaily(stopping); !errors.Is(err, context.Canceled) {
		f.t.Errorf("a run that is stopped half way says %v", err)
	}
	var billed, notes int
	for _, id := range ids {
		if n := f.count(`invoices WHERE subscription_id = $1`, id); n != 0 && n != 3 {
			f.t.Errorf("after the stop a subscription has %d of its three invoices", n)
		} else if n == 3 {
			billed++
		}
		if f.text(`SELECT COALESCE(raw_payload ->> 'billing_problem', '') FROM customer_subscriptions WHERE id = $1`, id) != "" {
			notes++
		}
	}
	if billed != 4 || notes != 0 {
		f.t.Errorf("the stop left %d billed and %d with a problem", billed, notes)
	}

	var both sync.WaitGroup
	for range 2 {
		job := f.renewals(server, nil)
		both.Go(func() {
			if err := job.RunDaily(f.t.Context()); err != nil {
				f.t.Errorf("one of the two servers: %v", err)
			}
		})
	}
	both.Wait()
	for _, id := range ids {
		f.billed("two servers at once", id, 3)
		if n := f.count(`(SELECT DISTINCT notes FROM invoices WHERE subscription_id = $1) periods`, id); n != 3 {
			f.t.Errorf("the invoices are for %d periods", n)
		}
		if n := f.count(`invoice_emails WHERE invoice_id IN (SELECT id FROM invoices WHERE subscription_id = $1)`, id); n != 3 {
			f.t.Errorf("%d of the three invoices are emailed", n)
		}
	}
	if n := f.count(`invoices i WHERE i.tenant_id = $1 AND NOT EXISTS (SELECT 1 FROM journals j WHERE j.reference_id = i.id AND j.status = 'posted')`, f.tenantID); n != 0 {
		f.t.Errorf("%d invoices are not in the books", n)
	}
	if again := f.text(`SELECT string_agg(invoice_number, ', ') FROM (SELECT invoice_number FROM invoices WHERE tenant_id = $1 GROUP BY company_id, invoice_number HAVING count(*) > 1) d`, f.tenantID); again != "" {
		f.t.Errorf("two invoices share a number: %s", again)
	}
}

// What is due and which day it is follow the calendar and the money of the
// company, not those of the server.
func (f proofFlow) elsewhere() {
	server := f.here()
	east, west := f.branch("Auckland", "NZD", "Pacific/Auckland"), f.branch("Honolulu", "USD", "Pacific/Honolulu")
	of := func(b proofFlow) any {
		id := b.since(b.regular(), 0, map[string]any{"currency": map[bool]string{true: "NZD", false: "USD"}[b.companyID == east.companyID]})
		f.exec(`UPDATE customer_subscriptions SET next_billing_date = '2026-08-04' WHERE id = $1`, id)
		return id
	}
	inAuckland, inHonolulu := of(east), of(west)
	job := f.renewals(server, nil)
	// It is the 4th in Auckland and still the 3rd in Honolulu.
	at := time.Date(2026, 8, 3, 13, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		of     proofFlow
		id     any
		at     time.Time
		issued int
	}{{east, inAuckland, at, 1}, {west, inHonolulu, at, 0}, {west, inHonolulu, at.Add(20 * time.Hour), 0}, {west, inHonolulu, at.Add(22 * time.Hour), 1}, {east, inAuckland, at.Add(22 * time.Hour), 0}} {
		n, err := job.ProcessSubscription(f.t.Context(), fmt.Sprint(c.id), f.tenantID, c.of.companyID, c.at)
		if err != nil || n != c.issued {
			f.t.Errorf("at %s: %d invoices, %v, want %d", c.at, n, err, c.issued)
		}
	}
	for id, want := range map[any]string{inAuckland: "2026-08-04 NZD 49", inHonolulu: "2026-08-04 USD 49"} {
		if got := f.text(`SELECT invoice_date::date || ' ' || currency || ' ' || total::float8 FROM invoices WHERE subscription_id = $1`, id); got != want {
			f.t.Errorf("the invoice says %s, want %s", got, want)
		}
	}
}

// An invoice and a letter name the customer as their card does now, not as it
// did when the subscription began.
func (f proofFlow) newNames() {
	person := func(name string) any {
		return f.must("a customer", f.create(f.first, "Customer", map[string]any{
			"full_name": name, "email": uuid.NewString()[:8] + "@customers.test",
		}), http.StatusCreated).data["id"]
	}
	misspelled, kept, twin := person("Mona Adl"), person("Karim Said"), person("Karim S.")
	names := map[any]string{f.since(misspelled, 0, nil): "Mona Adel", f.since(twin, 0, nil): "Karim Said"}
	f.must("spell it right", f.edit(f.first, "Customer", misspelled, map[string]any{"full_name": "Mona Adel"}), http.StatusOK)
	f.must("one customer with two cards", f.do(f.first, "mergeCustomers", map[string]any{"keep_id": kept, "join_id": twin}), http.StatusOK)
	f.night()
	for id, want := range names {
		if got := f.text(`SELECT customer_name FROM invoices WHERE subscription_id = $1`, id); got != want {
			f.t.Errorf("the invoice is for %q, want %q", got, want)
		}
	}

	f.put(dunningKey, rule{reads: []string{"days_overdue"}, answers: []string{"action", "notify_customer", "reason"}, rows: [][]string{
		{``, `"retry"`, `true`, `"It may have slipped your mind."`},
	}})
	const letters = `outbound_emails WHERE entity_id = $1 AND kind = 'subscription_dunning'`
	for id, want := range names {
		f.wait(id, 3)
		f.soon("the letter to "+want, func() bool {
			f.night()
			return f.count(letters, id) == 1
		})
		if got := f.text(`SELECT text_body FROM `+letters, id); !strings.Contains(got, want) {
			f.t.Errorf("the letter to %s reads %q", want, got)
		}
	}
	f.turnOff(dunningKey)
}

// A subscription the dunning rule paused until it is paid starts again and is
// billed that night, whatever the rule says meanwhile and however much credit
// the customer has: the terms of a subscription were agreed before.
func (f proofFlow) pauseUntilPaid() {
	customer := f.must("a customer with little credit", f.create(f.first, "Customer", map[string]any{
		"full_name": "Little Credit", "allow_credit": true, "credit_limit": 60,
	}), http.StatusCreated).data["id"]
	f.invoice(customer, 40)
	for key, value := range map[string]string{"credit_check_invoices": "true", "credit_limit_action": `"block"`} {
		setting := f.must("check credit on invoices", f.create(f.first, "SystemSetting", map[string]any{
			"category": "sales", "setting_key": key, "setting_value": value,
		}), http.StatusCreated).data["id"]
		defer f.exec(`DELETE FROM system_settings WHERE id = $1`, setting)
	}
	f.refusal("another invoice", f.create(f.first, "Invoice", map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": customer, "items": cups(f.coffee, 50),
	}), "", "past their credit limit")
	id := f.since(customer, 0, nil)
	f.night()
	f.billed("an active one beyond the credit limit", id, 1)
	invoice := f.text(`SELECT last_invoice_id FROM customer_subscriptions WHERE id = $1`, id)

	f.put(dunningKey, rule{reads: []string{"days_overdue"}, answers: []string{"action", "resume_when_paid", "reason"}, rows: [][]string{
		{`[10..20]`, `"suspend"`, `true`, `"Unpaid for ten days."`},
	}})
	f.wait(id, 12)
	f.soon("the rule pauses it", func() bool {
		f.night()
		return f.count(`customer_subscriptions WHERE id = $1 AND status = 'paused'`, id) == 1
	})
	// No row of the rule fits any more.
	f.wait(id, 15)
	f.night()
	if row := f.read("CustomerSubscription", id); row["status"] != "paused" {
		f.t.Fatalf("four weeks late it is %v", row["status"])
	}
	f.pay(customer, invoice, 49)
	f.exec(`UPDATE customer_subscriptions SET next_billing_date = next_billing_date - 40 WHERE id = $1`, id)
	f.night()
	f.billed("paid", id, 2)
	if row := f.read("CustomerSubscription", id); row["status"] != "active" {
		f.t.Errorf("once it is paid it is %v: %v", row["status"], row["raw_payload"])
	}
	told, news := platformFlow{f.flowCompany}.news(id)
	if last := news[len(news)-1]; told[len(told)-1] != "CustomerSubscription status_changed to active" || last["old_status"] != "paused" || last["new_status"] != "active" {
		f.t.Errorf("the workflows were told %v, last %v", told, last)
	}
	f.turnOff(dunningKey)
}

// A rule on what people do to a subscription or a segment holds for what the
// night and the hour do to it by themselves.
func (f proofFlow) byItself() {
	customer := f.regular()
	f.put(dunningKey, rule{reads: []string{"days_overdue"}, answers: []string{"action", "resume_when_paid"}, rows: [][]string{
		{`> 20`, `"cancel"`, ``},
		{`> 10`, `"suspend"`, `true`},
		{``, `"none"`, ``},
	}})
	late, _, _ := f.subscription(15)
	lost, _, _ := f.subscription(25)
	paid, payer, invoice := f.subscription(15)
	f.soon("the dunning rule counts", func() bool {
		f.night()
		return f.count(`customer_subscriptions WHERE id = $1 AND status = 'paused'`, paid) == 1
	})
	f.pay(payer, invoice, 49)
	f.exec(`UPDATE customer_subscriptions SET status = 'active', raw_payload = '{}' WHERE id = ANY ($1)`, []any{late, lost})
	segment := f.must("a segment", f.create(f.first, "CustomerSegment", map[string]any{"code": "Siwa", "name": "People of Siwa"}), http.StatusCreated).data["id"]
	f.must("its rules", f.do(f.first, "setSegmentRules", map[string]any{
		"segment_id": segment, "match": "all", "rules": []map[string]any{{"field": "city", "op": "in", "value": []string{"Siwa"}}},
	}), http.StatusOK)
	f.must("somebody moves there", f.edit(f.first, "Customer", customer, map[string]any{"billing_city": "Siwa"}), http.StatusOK)
	f.exec(`UPDATE customer_segments SET next_refresh_at = now() - interval '1 minute' WHERE id = $1`, segment)

	moves := []struct {
		action       string
		id           any
		stays, turns string
	}{
		{"pauseSubscription", late, "active", "paused"},
		{"cancelSubscription", lost, "active", "cancelled"},
		{"resumeSubscription", paid, "paused", "active"},
	}
	status := func(id any) any { return f.read("CustomerSubscription", id)["status"] }
	for _, m := range moves {
		platformFlow{f.flowCompany}.refuseWhen("action."+m.action, "Ask Mona first.", map[string]string{"id": fmt.Sprintf("%q", m.id)})
		f.soon("a person is refused", func() bool {
			return f.do(f.first, m.action, map[string]any{"id": m.id}).status == http.StatusUnprocessableEntity
		})
	}
	f.night()
	for _, m := range moves {
		if got := status(m.id); got != m.stays {
			f.t.Errorf("%s, which the rule refuses, left the subscription %v", m.action, got)
		}
		f.turnOff("action." + m.action)
	}
	for _, m := range moves {
		f.soon("the rule on "+m.action+" is off", func() bool {
			f.night()
			return status(m.id) == m.turns
		})
	}

	hour := func() {
		f.t.Helper()
		for _, module := range f.here().core.moduleRegistry.Modules() {
			if m, ok := module.(*customers.CustomersModule); ok {
				if err := m.Segments().RefreshDue(f.t.Context()); err != nil {
					f.t.Fatal(err)
				}
			}
		}
	}
	platformFlow{f.flowCompany}.refuseWhen("action.refreshSegment", "This segment is frozen.", map[string]string{"segment_id": fmt.Sprintf("%q", segment)})
	refresh := func() answer { return f.do(f.first, "refreshSegment", map[string]any{"segment_id": segment}) }
	f.soon("a person is refused", func() bool { return refresh().status == http.StatusUnprocessableEntity })
	hour()
	if row := f.read("CustomerSegment", segment); fmt.Sprint(row["customer_count"]) != "0" || row["refresh_problem"] != "This segment is frozen." {
		f.t.Errorf("the hour made it %v people, and it says %v", row["customer_count"], row["refresh_problem"])
	}
	f.turnOff("action.refreshSegment")
	f.soon("the rule on refreshSegment is off", func() bool { return refresh().status == http.StatusOK })
	if row := f.read("CustomerSegment", segment); fmt.Sprint(row["customer_count"]) != "1" || row["refresh_problem"] != "" {
		f.t.Errorf("without the rule it is %v people, and it says %v", row["customer_count"], row["refresh_problem"])
	}
	f.turnOff(dunningKey)
}

// The rule about tiers holds whichever way a member is written, and its
// discount is the price everywhere, at the till too.
func (f proofFlow) waysToATier() {
	guest, friend := f.tier("Visitor", nil), f.tier("Friend of the shop", map[string]any{"discount_percent": 10})
	customer := f.regular()
	day := func(years int) string { return time.Now().UTC().AddDate(years, 0, 0).Format(time.DateOnly) }
	member := f.must("a member", f.member(customer, guest, map[string]any{"joined_at": day(0), "expires_at": day(1)}), http.StatusCreated).data["id"]
	f.put(tierKey, rule{reads: []string{"lifetime_spend"}, answers: []string{"qualified_tier", "renewal_allowed", "discount_pct"}, rows: [][]string{
		{``, `"Friend of the shop"`, `false`, `50`},
	}})
	const tier, end = "Your membership tier rule puts this customer on Friend of the shop.", "your membership tier rule does not renew this membership"
	f.soon("the rule counts", func() bool { return f.member(f.regular(), guest, nil).status == http.StatusUnprocessableEntity })
	f.refusal("one by hand", f.member(f.regular(), guest, nil), tierKey, tier)
	bulk := func(action string, items ...map[string]any) answer {
		return f.ask(http.MethodPost, f.first, "/api/v1/entities/Member/bulk-"+action, map[string]any{"items": items})
	}
	members := f.count(`members WHERE tenant_id = $1`, f.tenantID)
	f.refusal("many at once", bulk("create",
		map[string]any{"customer_id": f.regular(), "membership_tier_id": friend, "status": "active"},
		map[string]any{"customer_id": f.regular(), "membership_tier_id": guest, "status": "active"}), tierKey, "Item 2: "+tier)
	if n := f.count(`members WHERE tenant_id = $1`, f.tenantID); n != members {
		f.t.Errorf("a refused list left %d members", n-members)
	}
	f.refusal("a later end", f.edit(f.first, "Member", member, map[string]any{"expires_at": day(3)}), tierKey, end)
	f.refusal("no end", f.edit(f.first, "Member", member, map[string]any{"expires_at": nil}), tierKey, end)
	f.refusal("a later end for many", bulk("update", map[string]any{"id": member, "expires_at": day(3)}), tierKey, end)
	f.refusal("a renewal", f.do(f.first, "renewMembership", map[string]any{"id": member, "idempotency_key": uuid.NewString()}), tierKey, end)

	f.must("move them", f.do(f.first, "moveMembersUp", map[string]any{}), http.StatusOK)
	price := func(want float64) {
		f.t.Helper()
		for _, channel := range []string{"pos", "online", "invoice"} {
			got := f.must("a price", f.do(f.first, "resolvePrice", map[string]any{
				"product_id": f.coffee, "customer_id": customer, "quantity": 1, "channel": channel,
			}), http.StatusOK).data["final_price"]
			if fmt.Sprint(got) != fmt.Sprint(want) {
				f.t.Errorf("%s: a coffee of 10 is %v, want %v", channel, got, want)
			}
		}
		for _, asked := range []float64{5, 9} {
			got := f.buy(customer, asked, map[string]any{"items": []any{map[string]any{"product_id": f.coffee, "quantity": 1, "unit_price": asked}}})
			if (got.status == http.StatusOK) != (asked == want) {
				f.t.Errorf("a till that asks %v for %v answers %d %s", asked, want, got.status, got.message)
			}
		}
	}
	price(5)
	f.turnOff(tierKey)
	f.soon("the rule is off", func() bool { return f.member(f.regular(), guest, nil).status == http.StatusCreated })
	price(9)
}

// neighbors have rules of their own: one company's do not count in another,
// a key obeys them as a person does, and nobody reaches another's records, nor
// learns of them from a rule.
func (f proofFlow) neighbors() {
	const newcomers, words = "record.customer.create", "Nobody new this week."
	other := f.branch("Elsewhere", "USD", "UTC")
	f.put(newcomers, rule{reads: []string{"full_name"}, answers: []string{"allowed", "message"}, rows: [][]string{{``, `false`, strconv.Quote(words)}}})
	newcomer := func(c proofFlow) answer {
		return c.create(c.first, "Customer", map[string]any{"full_name": "Mona " + uuid.NewString()[:8]})
	}
	f.soon("the rule counts", func() bool { return newcomer(f).status == http.StatusUnprocessableEntity })
	f.refused("a person", newcomer(f), newcomers, words)
	f.must("a person of the other company", newcomer(other), http.StatusCreated)
	key := f.must("a key", f.ask(http.MethodPost, f.first, "/api/v1/companies/"+f.companyID+"/api-keys", map[string]any{
		"name": "The web shop", "scopes": []string{"write:customer"},
	}), http.StatusCreated).data["key"]
	req, err := http.NewRequestWithContext(f.t.Context(), http.MethodPost, f.first+"/api/v1/entities/Customer/", strings.NewReader(`{"full_name": "By a key"}`))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", fmt.Sprint(key))
	if status, text := send(f.t, req); status != http.StatusUnprocessableEntity || !strings.Contains(text, words) {
		f.t.Errorf("a key: %d %s", status, text)
	}
	f.turnOff(newcomers)
	f.soon("the rule is off", func() bool { return newcomer(f).status == http.StatusCreated })

	id := f.since(f.regular(), 0, nil)
	other.put("action.cancelSubscription", rule{reads: []string{"amount"}, answers: []string{"allowed", "message"}, rows: [][]string{{``, `false`, `"It is " + string(amount)`}}})
	cancel := func(id any) answer { return other.do(f.first, "cancelSubscription", map[string]any{"id": id}) }
	own := other.since(other.regular(), 0, nil)
	f.soon("the rule of the other company counts", func() bool { return cancel(own).status == http.StatusUnprocessableEntity })
	f.refused("its own subscription", cancel(own), "action.cancelSubscription", "It is 49")
	if theirs, nobodys := cancel(id), cancel(uuid.NewString()); theirs.status != nobodys.status || theirs.message != nobodys.message || strings.Contains(theirs.body, "49") {
		f.t.Errorf("the other company's rule tells apart a subscription of this one (%d %s) and none at all (%d %s)", theirs.status, theirs.message, nobodys.status, nobodys.message)
	}
	f.must("in its own company no rule stops it", f.do(f.first, "cancelSubscription", map[string]any{"id": id}), http.StatusOK)
}

// assignees are picked by a person or by a rule of the company. Either way the
// task has their name, they are told once, and they are of the company.
func (f proofFlow) assignees() {
	colleague := func(role, name string) string {
		id := f.as(role).userID
		f.exec(`UPDATE workspace_members SET full_name = $2 WHERE id = $1`, id, name)
		return id
	}
	mona, karim := colleague("manager", "Mona Adel"), colleague("employee", "Karim Said")
	task := func(fields map[string]any) answer {
		row := map[string]any{"title": "Ring the baker"}
		maps.Copy(row, fields)
		return f.create(f.first, "Task", row)
	}
	has := func(what string, id any, member, name string) {
		f.t.Helper()
		if row := f.read("Task", id); row["assigned_to"] != member || row["assigned_to_name"] != name {
			f.t.Errorf("%s: the task is for %v (%v), want %s (%s)", what, row["assigned_to_name"], row["assigned_to"], name, member)
		}
		if n := f.count(`notifications WHERE entity_id = $1 AND auth_user_id = $2 AND type = 'task_assigned'`, fmt.Sprint(id), member); n != 1 {
			f.t.Errorf("%s: %s is told %d times", what, name, n)
		}
	}
	byHand := f.must("a task for Karim", task(map[string]any{"assigned_to": karim}), http.StatusCreated).data["id"]
	has("picked by a person", byHand, karim, "Karim Said")
	f.must("a comment", f.create(f.first, "Comment", map[string]any{
		"entity_type": "Task", "entity_id": byHand, "content": "Is it done, @Mona Adel?", "mentions": []map[string]any{{"user_id": mona, "name": "Mona Adel"}},
	}), http.StatusCreated)
	if n := f.count(`notifications WHERE auth_user_id = $1 AND type = 'mention'`, mona); n != 1 {
		f.t.Errorf("a mention told her %d times", n)
	}

	const created, edited = "record.task.create", "record.task.update"
	f.put(created, rule{reads: []string{"priority"}, answers: []string{"set.assigned_to"}, rows: [][]string{
		{`"urgent"`, strconv.Quote(mona)},
		{`"low"`, strconv.Quote(uuid.NewString())},
	}})
	var id any
	f.soon("the rule counts", func() bool {
		id = f.must("an urgent task", task(map[string]any{"priority": "urgent"}), http.StatusCreated).data["id"]
		return f.read("Task", id)["assigned_to"] != nil
	})
	has("picked by the rule", id, mona, "Mona Adel")
	id = f.must("an urgent task for Karim", task(map[string]any{"priority": "urgent", "assigned_to": karim}), http.StatusCreated).data["id"]
	has("picked by the rule instead", id, mona, "Mona Adel")
	if got := task(map[string]any{"priority": "low"}); got.status != http.StatusServiceUnavailable || got.details["rule"] != created ||
		!strings.Contains(got.message, "A task can only be assigned to an active member of this company.") {
		f.t.Errorf("a rule that picks a stranger: %d %s", got.status, got.body)
	}

	f.put(edited, rule{reads: []string{"priority"}, answers: []string{"set.assigned_to"}, rows: [][]string{{`"urgent"`, strconv.Quote(mona)}}})
	f.soon("the rule on edits counts", func() bool {
		id = f.must("a task for Karim", task(map[string]any{"assigned_to": karim}), http.StatusCreated).data["id"]
		return f.must("make it urgent", f.edit(f.first, "Task", id, map[string]any{"priority": "urgent"}), http.StatusOK).data["assigned_to"] == mona
	})
	has("handed over by the rule", id, mona, "Mona Adel")
	f.must("another edit", f.edit(f.first, "Task", id, map[string]any{"title": "Ring the baker again"}), http.StatusOK)
	has("told once", id, mona, "Mona Adel")
	f.turnOff(created)
	f.turnOff(edited)
}

// adds fails unless a customer has so many points, and their account, their
// entries, their card and the till all say so.
func (f proofFlow) adds(what string, customer any, want float64) {
	f.t.Helper()
	f.allHeard()
	till := f.must("the points of a customer", f.ask(http.MethodGet, f.first, fmt.Sprintf("/api/v1/loyalty/points/%v", customer), nil), http.StatusOK, http.StatusNotFound)
	shown := till.data["total_points"]
	if till.status == http.StatusNotFound {
		shown = 0
	}
	got := fmt.Sprintf("%v, card %v, account %v, entries %v", shown,
		f.number(`SELECT COALESCE(loyalty_points, 0)::float8 FROM customers WHERE id = $1`, customer),
		f.number(`SELECT COALESCE(sum(total_points), 0)::float8 FROM loyalty_accounts WHERE customer_id = $1 AND NOT voided`, customer),
		f.number(`SELECT COALESCE(sum(points), 0)::float8 FROM loyalty_ledgers WHERE customer_id = $1`, customer))
	if all := fmt.Sprintf("%v, card %v, account %v, entries %v", want, want, want, want); got != all {
		f.t.Errorf("%s: the till says %s, want %s", what, got, all)
	}
}

func (f proofFlow) balance(customer any) float64 {
	f.t.Helper()
	f.allHeard()
	return f.number(`SELECT COALESCE(sum(total_points), 0)::float8 FROM loyalty_accounts WHERE customer_id = $1 AND NOT voided`, customer)
}

func (f proofFlow) pointsByHand(action string, customer any, points float64, reference string) answer {
	f.t.Helper()
	return f.ask(http.MethodPost, f.first, "/api/v1/loyalty/"+action, map[string]any{
		"customer_id": customer, "points": points, "reference_type": "goodwill", "reference_id": reference,
	})
}

func (f proofFlow) sale(customer any, money float64, fields map[string]any) any {
	f.t.Helper()
	return f.must("a sale", f.buy(customer, money, fields), http.StatusOK).data["sale_id"]
}

func (f proofFlow) giveBack(sale any, money float64, refund string) {
	f.t.Helper()
	f.must("a return", f.do(f.first, "processReturn", map[string]any{
		"sale_id": sale, "idempotency_key": uuid.NewString(), "reason": "Cold", "refund_method": refund,
		"register_id": f.register, "session_id": f.session,
		"items": []any{map[string]any{"product_id": f.coffee, "quantity": money / 10, "reason": "Cold"}},
	}), http.StatusOK)
}

func (f proofFlow) void(sale any) {
	f.t.Helper()
	f.must("a void", f.do(f.first, "processVoidTransaction", map[string]any{"sale_id": sale, "reason": "Rung up twice"}), http.StatusOK)
}

// points is a life of points in which everything is undone again, so the
// customer ends where they began, and what is spent or joined adds up.
func (f proofFlow) points() {
	customer := f.regular()
	f.adds("nobody gave any", customer, 0)
	const reference = "opening"
	for range 2 {
		f.must("points by hand, and the same again", f.pointsByHand("award", customer, 1000, reference), http.StatusOK)
		f.adds("points by hand", customer, 1000)
	}

	bought := f.sale(customer, 200, nil)
	earned := f.balance(customer) - 1000
	if earned <= 0 {
		f.t.Fatalf("a sale of 200 earned %v points", earned)
	}
	f.giveBack(bought, 100, "cash")
	f.adds("half of a sale given back", customer, 1000+earned/2)
	f.giveBack(bought, 100, "cash")
	f.adds("the other half", customer, 1000)
	f.void(f.sale(customer, 200, nil))
	f.adds("a sale that is voided", customer, 1000)

	// 300 points pay 15 of it.
	spend := map[string]any{"loyalty_points_redeemed": 300, "loyalty_discount": 15, "amount_received": 85}
	f.void(f.sale(customer, 100, spend))
	f.adds("a voided sale that points paid a part of", customer, 1000)

	invoice := f.invoice(customer, 200)
	f.pay(customer, invoice, 200)
	f.soon("the points of the invoice", func() bool { return f.balance(customer) > 1000 })
	paid := f.balance(customer)
	credit := func(cups int) any {
		return f.must("a credit note", f.do(f.first, "issueCreditNote", map[string]any{
			"invoice_id": invoice, "reason": "Cold", "lines": []any{map[string]any{"line": 0, "quantity": cups}},
		}), http.StatusOK, http.StatusCreated).data["credit_note_id"]
	}
	note := credit(20)
	f.adds("a credited invoice that earned "+fmt.Sprint(paid-1000), customer, 1000)
	f.must("cancel the credit note", f.edit(f.first, "Invoice", note, map[string]any{"status": "cancelled"}), http.StatusOK)
	f.adds("a credit note that is cancelled", customer, paid)
	credit(20)
	f.adds("credited again", customer, 1000)

	// Bought on account, it earns once: not again when its invoice is paid.
	f.exec(`UPDATE customers SET allow_credit = true, credit_limit = 500 WHERE id = $1`, customer)
	bought = f.sale(customer, 200, map[string]any{"payment_method": "account_credit", "amount_received": 0})
	f.allHeard()
	once := f.balance(customer)
	owed := f.text(`SELECT id FROM invoices WHERE sale_id = $1`, bought)
	f.pay(customer, owed, 200)
	if status := f.read("Invoice", owed)["status"]; status != "paid" {
		f.t.Fatalf("the invoice of the sale is %v", status)
	}
	f.adds("a sale on account, paid later", customer, once)
	if once <= 1000 {
		f.t.Errorf("a sale on account earned %v points", once-1000)
	}
	f.giveBack(bought, 200, "store_credit")
	f.adds("a paid sale on account given back", customer, 1000)
	// Tax earns nothing, as at the till.
	taxed := func(rate float64) float64 {
		payer := f.regular()
		beans := f.must("a taxed product", f.create(f.first, "Product", map[string]any{
			"name": "Beans " + uuid.NewString()[:8], "sku": "B-" + uuid.NewString()[:8], "price": 100, "product_type": "service", "tax_rate": rate,
		}), http.StatusCreated).data["id"]
		invoice := f.must("a taxed invoice", f.create(f.first, "Invoice", map[string]any{
			"invoice_type": "sales", "status": "sent", "customer_id": payer,
			"items": []any{map[string]any{"product_id": beans, "quantity": 1, "unit_price": 100}},
		}), http.StatusCreated).data["id"]
		f.pay(payer, invoice, 100+rate)
		f.soon("the points of a taxed invoice", func() bool { return f.balance(payer) > 0 })
		return f.balance(payer)
	}
	if plain, ten := taxed(0), taxed(10); plain != ten {
		f.t.Errorf("100 earn %v points, and with ten percent tax %v", plain, ten)
	}

	// What a sale earned is spent before the sale is voided: they lose what is left.
	f.must("all but fifty taken by hand", f.pointsByHand("redeem", customer, 950, uuid.NewString()), http.StatusOK)
	bought = f.sale(customer, 200, nil)
	f.must("most of it is spent", f.pointsByHand("redeem", customer, f.balance(customer)-60, uuid.NewString()), http.StatusOK)
	f.adds("sixty left", customer, 60)
	f.void(bought)
	f.adds("a void takes no more than there is", customer, 0)

	// The points of a second card go to the first, and so does what happens to
	// its sales afterwards.
	twin := f.regular()
	f.must("points by hand", f.pointsByHand("award", twin, 40, reference), http.StatusOK)
	bought = f.sale(twin, 200, nil)
	both := f.balance(twin)
	f.must("one customer with two cards", f.do(f.first, "mergeCustomers", map[string]any{"keep_id": customer, "join_id": twin}), http.StatusOK)
	f.adds("the second card", twin, 0)
	f.adds("two cards that became one", customer, both)
	f.giveBack(bought, 200, "cash")
	f.adds("a sale of the second card given back", customer, 40)
	f.must("points taken back", f.pointsByHand("take-back", customer, 40, uuid.NewString()), http.StatusOK)
	f.adds("points taken back", customer, 0)
	f.refusal("points nobody has", f.pointsByHand("redeem", customer, 1, uuid.NewString()), "", "nsufficient points balance")
}

// ruledPoints is the same life under rules that triple what a sale earns and
// move the customer up, while the tier rule moves their membership.
func (f proofFlow) ruledPoints() {
	f.tier("Friend", nil)
	f.put(tierKey, rule{reads: []string{"lifetime_spend"}, answers: []string{"qualified_tier"}, rows: [][]string{{`>= 0`, `"Friend"`}}})
	f.put("loyalty.validate_redemption", rule{reads: []string{"redemption_value"}, answers: []string{"valid", "reason"}, rows: [][]string{{``, `true`, `""`}}})
	f.put(pointsKey, rule{reads: []string{"channel", "amount"}, answers: []string{"multiplier", "points_earned", "tier"}, rows: [][]string{
		{`"invoice"`, ``, ``, `33`, `"gold"`},
		{``, `> 150`, `3`, ``, `"gold"`},
		{``, ``, `2`, ``, ``},
	}})
	f.soon("the rules count", func() bool {
		someone := f.regular()
		f.sale(someone, 200, nil)
		return f.balance(someone) == 600
	})
	f.points()
	for _, key := range []string{tierKey, "loyalty.validate_redemption", pointsKey} {
		f.turnOff(key)
	}
}
