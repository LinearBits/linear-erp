//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The examples a workflow is written against, and the fields it is offered,
// are only right while the events carry them. The events here come from what
// people do in one company of its own; an event nobody caused is not judged.
func TestEventSamples(t *testing.T) {
	samples := readEventSamples(t)
	f := eventSource{moneyFlow{booksFlow: booksFlow{newFinanceFlow(t)}}}
	for _, part := range []struct {
		name string
		do   func(eventSource)
	}{
		{"customers", eventSource.causeCustomerEvents},
		{"money", eventSource.causeMoneyEvents},
		{"books", eventSource.causeBookEvents},
		{"stock", eventSource.causeStockEvents},
		{"people", eventSource.causePeopleEvents},
	} {
		t.Run("events of "+part.name, func(t *testing.T) { part.do(eventSource{f.in(t)}) })
	}
	sent := f.sentEvents(samples)

	t.Run("the examples hold only what is sent", func(t *testing.T) {
		for _, fault := range wrongInSamples(samples, sent) {
			t.Error(fault)
		}
	})
	t.Run("a field that is never sent is found", func(t *testing.T) {
		wrong := maps.Clone(samples)
		payload := maps.Clone(samples["journal.posted"])
		payload["posted_by_horse"], payload["entity_type"] = true, "Horse"
		delete(payload, "record_change")
		wrong["journal.posted"] = payload
		want := []string{
			"journal.posted carries its whole record, its example does not say so (record_change)",
			"journal.posted never carries posted_by_horse",
			"journal.posted is about a Horse in its example, and about [JournalEntry] when it is sent",
		}
		faults := wrongInSamples(wrong, sent)
		for _, fault := range want {
			if !slices.Contains(faults, fault) {
				t.Errorf("%q is missing in %q", fault, faults)
			}
		}
	})
}

// readEventSamples answers the payload of the first example of each event.
func readEventSamples(t *testing.T) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../modules/workflow/testdata/trigger-samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string][]struct {
		Trigger struct {
			Payload map[string]any `json:"payload"`
		} `json:"trigger"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	out := make(map[string]map[string]any, len(stored))
	for event, examples := range stored {
		if len(examples) > 0 && len(examples[0].Trigger.Payload) > 0 {
			out[event] = examples[0].Trigger.Payload
		}
	}
	return out
}

// sentEvent is what the events of one kind carried, taken together.
type sentEvent struct {
	keys map[string]bool
	// about are the kinds of record they said they are about.
	about map[any]bool
	// marked is whether every one of them was the change of a record.
	marked bool
}

func wrongInSamples(samples map[string]map[string]any, sent map[string]sentEvent) []string {
	var faults []string
	for _, event := range slices.Sorted(maps.Keys(sent)) {
		sample := samples[event]
		for _, key := range slices.Sorted(maps.Keys(sample)) {
			if !sent[event].keys[key] {
				faults = append(faults, fmt.Sprintf("%s never carries %s", event, key))
			}
		}
		if kind, says := sample["entity_type"]; says && (len(sent[event].about) != 1 || !sent[event].about[kind]) {
			faults = append(faults, fmt.Sprintf("%s is about a %v in its example, and about %v when it is sent", event, kind, slices.Collect(maps.Keys(sent[event].about))))
		}
		if _, marked := sample["record_change"]; sent[event].marked && !marked {
			faults = append(faults, event+" carries its whole record, its example does not say so (record_change)")
		}
	}
	slices.Sort(faults)
	return faults
}

type eventSource struct{ moneyFlow }

// sentEvents reads what this company's events told. Of an event any kind of
// record can have, it takes the kind the example is about.
func (f eventSource) sentEvents(samples map[string]map[string]any) map[string]sentEvent {
	f.t.Helper()
	rows, err := f.pool.Query(f.t.Context(), `SELECT event_type, payload_json FROM event_outbox WHERE tenant_id = $1`, f.tenantID)
	if err != nil {
		f.t.Fatal(err)
	}
	out := map[string]sentEvent{}
	var event string
	var payload map[string]any
	_, err = pgx.ForEachRow(rows, []any{&event, &payload}, func() error {
		told := payload
		payload = nil
		sample, known := samples[event]
		if !known || strings.HasPrefix(event, "entity.") && told["entity_type"] != sample["entity_type"] {
			return nil
		}
		seen, met := out[event]
		if !met {
			seen = sentEvent{keys: map[string]bool{}, about: map[any]bool{}, marked: true}
		}
		for key := range told {
			seen.keys[key] = true
		}
		seen.about[told["entity_type"]] = true
		seen.marked = seen.marked && told["record_change"] != nil
		out[event] = seen
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	var unmet []string
	for event := range samples {
		if _, met := out[event]; !met {
			unmet = append(unmet, event)
		}
	}
	slices.Sort(unmet)
	f.t.Logf("%d events judged, not caused here: %s", len(out), strings.Join(unmet, " "))
	if len(out) < 70 {
		f.t.Errorf("only %d kinds of events were caused, so little was judged", len(out))
	}
	return out
}

func (f eventSource) call(function string, payload map[string]any) map[string]any {
	f.t.Helper()
	return f.must(function, f.do(f.first, function, payload), http.StatusOK, http.StatusCreated).data
}

func (f eventSource) moves(entity string, id any, statuses ...string) {
	f.t.Helper()
	for _, status := range statuses {
		f.must("a "+entity+" that is "+status, f.edit(f.first, entity, id, map[string]any{"status": status}), http.StatusOK)
	}
}

func (f eventSource) causeCustomerEvents() {
	customer := f.made("Customer", map[string]any{
		"full_name": "Nadia Adel", "email": "nadia@example.invalid", "credit_limit": 500, "allow_credit": true, "loyalty_tier": "Gold", "customer_type": "business",
	})
	f.must("rename them", f.edit(f.first, "Customer", customer, map[string]any{"full_name": "Nadia Samir"}), http.StatusOK)
	soon := time.Now().UTC().AddDate(0, 0, 9).Format(time.RFC3339)
	about := func(fields map[string]any) map[string]any {
		row := map[string]any{"customer_id": customer, "subject": "It leaks", "description": "Since Monday", "priority": "high"}
		maps.Copy(row, fields)
		return row
	}
	f.moves("SupportCase", f.made("SupportCase", about(nil)), "resolved", "closed")
	f.moves("Ticket", f.made("Ticket", about(nil)), "resolved", "closed")
	member := f.text(`SELECT id::text FROM workspace_members WHERE tenant_id = $1 LIMIT 1`, f.tenantID)
	f.moves("Task", f.made("Task", map[string]any{
		"title": "Call them back", "priority": "high", "due_at": soon, "assigned_to": member,
		"linked_entity_type": "Customer", "linked_entity_id": customer, "linked_entity_name": "Nadia Samir",
	}), "completed")
	item := f.product("Fitting", nil)
	offer := func() any {
		return f.made("Quotation", map[string]any{"customer_id": customer, "valid_until": soon, "items": []any{piece(item, 1, 40)}})
	}
	f.moves("Quotation", offer(), "sent", "accepted")
	f.moves("Quotation", offer(), "sent", "rejected")
	f.moves("SalesOrder", f.made("SalesOrder", map[string]any{"customer_id": customer, "delivery_date": soon, "items": []any{piece(item, 1, 40)}}), "confirmed")
	product := f.product("Lamp", map[string]any{"cost_price": 20, "min_price": 30, "reorder_level": 2})
	f.must("a new price", f.edit(f.first, "Product", product, map[string]any{"price": 120}), http.StatusOK)
	offers := f.made("Promotion", map[string]any{"name": "Spring", "promotion_type": "percentage", "discount_value": 5})
	for _, step := range []string{"launchPromotion", "pausePromotion", "resumePromotion", "expirePromotion"} {
		f.call(step, map[string]any{"id": offers})
	}
	f.call("cancelPromotion", map[string]any{"id": f.made("Promotion", map[string]any{"name": "Autumn", "promotion_type": "percentage", "discount_value": 5})})
	f.must("a new name", f.edit(f.first, "Product", product, map[string]any{"name": "Desk lamp"}), http.StatusOK)
}

func (f eventSource) causeMoneyEvents() {
	customer, supplier := f.client(nil), f.supplier()
	repairs := piece(f.product("Repairs", map[string]any{"tax_category": "exempt"}), 1, 80)
	invoice := f.must("an invoice", f.invoice(f.accountant, "sent", customer, repairs, nil), http.StatusCreated).data["id"]
	paid := f.paid("customer_id", customer, 80, map[string]any{"reference_type": "invoice", "reference_id": invoice, "reference_number": "TT-1"})
	f.must("take the payment back", f.do(f.first, "voidPaymentAccounting", map[string]any{"payment_id": paid, "reason": "It bounced"}), http.StatusOK)
	credited := f.must("another invoice", f.invoice(f.accountant, "sent", customer, repairs, nil), http.StatusCreated).data["id"]
	f.must("a credit note", f.invoice(f.accountant, "sent", customer, repairs, map[string]any{"invoice_type": "credit_note", "credited_invoice_id": credited}), http.StatusCreated)
	bill := f.must("a bill", f.purchase(f.accountant, "purchase", supplier, 60, nil, nil), http.StatusCreated).data["id"]
	f.paid("supplier_id", supplier, 60, map[string]any{"reference_type": "invoice", "reference_id": bill})

	for _, decision := range []string{"approved", "rejected"} {
		claim := f.claim(f.accountant, "transport", 140)
		f.must("hand in a claim", f.submit(f.accountant, claim), http.StatusOK)
		f.must("decide on it", f.decided(claim, decision)(), http.StatusOK)
	}
	defer f.chain("supplier_bill")()
	large := f.must("a large bill", f.purchase(f.accountant, "purchase", supplier, 2000, nil, map[string]any{"status": "draft", "supplier_invoice_ref": "B-9"}), http.StatusCreated).data["id"]
	f.must("ask for its approval", f.issue(f.accountant, large), http.StatusOK)
	f.must("approve the bill", f.decided(large, "approved")(), http.StatusOK)
	f.must("a paid expense", f.paidExpense(f.accountant, "office", 20, nil), http.StatusOK)

	debtor := f.client(map[string]any{"credit_limit": 100, "allow_credit": true})
	owes := func() {
		f.must("an invoice on their account", f.invoice(f.accountant, "sent", debtor, repairs, nil), http.StatusCreated)
	}
	owes()
	settled := f.paid("customer_id", debtor, 80, nil)
	owes()
	f.must("their payment bounces", f.do(f.first, "voidPaymentAccounting", map[string]any{"payment_id": settled, "reason": "It bounced"}), http.StatusOK)

	f.call("importBankStatement", map[string]any{
		"account_id": f.accounts["1010"], "lines": []any{map[string]any{"date": time.Now().UTC().Format(time.DateOnly), "description": "Interest", "amount": 12}},
	})
	line := f.text(`SELECT id::text FROM bank_statement_lines WHERE tenant_id = $1`, f.tenantID)
	f.call("matchBankStatementLines", map[string]any{"statement_line_id": line, "difference_account_id": f.accounts["3000"]})
}

func (f eventSource) causeBookEvents() {
	journal := f.draftJournal("Rent", 90, time.Now().UTC())
	f.call("postJournal", map[string]any{"journal_id": journal})
	f.call("reverseJournal", map[string]any{"journal_id": journal, "reason": "Twice"})
	budget, line := f.plan("The shop in 2041")
	f.call("approveBudgetLine", map[string]any{"id": line})
	f.call("approveBudget", map[string]any{"id": budget})
	month := f.made("FiscalPeriod", map[string]any{"name": "January 2019", "start_date": "2019-01-01", "end_date": "2019-01-31"})
	for _, step := range []string{"closeFiscalPeriod", "reopenFiscalPeriod", "closeFiscalPeriod", "lockFiscalPeriod"} {
		f.call(step, map[string]any{"period_id": month, "reason": "A late bill"})
	}
}

func (f eventSource) causeStockEvents() {
	s := supplyFlow{flowCompany: f.flowCompany, clerk: f.flowCompany}
	s.warehouse, s.supplier = s.store("Main"), s.vendor()
	category := f.made("Category", map[string]any{"name": "Bolts"})
	item := s.item(20, map[string]any{"reorder_level": 10, "category_id": category})
	due := time.Now().UTC().AddDate(0, 0, 9).Format(time.RFC3339)
	lines := []map[string]any{{"product_id": item, "quantity": 10, "unit_price": 5}}
	order := func() any {
		return f.made("PurchaseOrder", map[string]any{"supplier_id": s.supplier, "currency": "USD", "expected_at": due, "items": lines})
	}

	first := order()
	f.must("submit an order", s.act(f.flowCompany, first, "submit"), http.StatusOK)
	f.must("approve it", s.decide(f.as("company_admin"), first, "approved"), http.StatusOK)
	f.must("send it", s.act(f.flowCompany, first, "send"), http.StatusOK)
	f.call("receivePurchaseOrder", map[string]any{
		"purchase_order_id": first, "receipt_id": uuid.NewString(), "warehouse_id": s.warehouse,
		"lines": []map[string]any{{"product_id": item, "quantity": 10}},
	})
	second := order()
	f.must("submit another", s.act(f.flowCompany, second, "submit"), http.StatusOK)
	f.must("turn it down", s.decide(f.as("company_admin"), second, "rejected"), http.StatusOK)
	f.must("cancel a third", s.act(f.flowCompany, order(), "cancel"), http.StatusOK)

	request := f.made("RFQ", map[string]any{"title": "Bolts", "status": "sent", "currency": "USD", "due_date": due, "supplier_ids": []any{s.supplier}, "items": lines})
	quote := f.made("VendorQuotation", map[string]any{"rfq_id": request, "supplier_id": s.supplier, "lead_time_days": 5, "currency": "USD", "items": lines})
	f.moves("RFQ", f.made("RFQ", map[string]any{"title": "Nuts", "status": "draft", "currency": "USD", "due_date": due, "supplier_ids": []any{s.supplier}, "items": lines}), "sent", "cancelled")
	f.call("awardRfq", map[string]any{"rfq_id": request, "quotation_id": quote})

	f.must("approve a count", s.approveCount(f.flowCompany, s.count(f.flowCompany, item, 28)["stock_count_id"]), http.StatusOK)
	transfer := func() any {
		return f.call("createStockTransfer", map[string]any{
			"from_warehouse_id": s.warehouse, "to_warehouse_id": s.store("Branch " + uuid.NewString()[:4]), "items": []map[string]any{{"product_id": item, "quantity": 5}},
		})["transfer_id"]
	}
	moved := transfer()
	f.call("shipStockTransfer", map[string]any{"transfer_id": moved})
	f.call("receiveStockTransfer", map[string]any{"transfer_id": moved})
	f.must("nearly all of it breaks", s.adjust(f.flowCompany, "damaged", item, 20, "A flood"), http.StatusOK)

	unsold := s.item(0, map[string]any{"category_id": category})
	for _, step := range []string{"archive", "restore"} {
		f.must(step+" a product", f.ask(http.MethodPost, f.first, fmt.Sprintf("/api/v1/entities/Product/%v/%s", unsold, step), map[string]any{"reason": "Out of season"}), http.StatusOK)
	}
	f.must("delete it", f.ask(http.MethodDelete, f.first, fmt.Sprintf("/api/v1/entities/Product/%v", unsold), nil), http.StatusOK, http.StatusNoContent)
}

func (f eventSource) causePeopleEvents() {
	p := peopleFlow{f.flowCompany}
	f.exec(`INSERT INTO payroll_tax_brackets (id, tenant_id, company_id, name, rate, sort_order) VALUES (gen_random_uuid()::text, $1, $2, 'No income tax', 0, 0)`,
		f.tenantID, f.companyID)
	department := f.made("Department", map[string]any{"name": "Workshop"})
	employee := p.employee(map[string]any{"employee_number": "E-7", "email": "basil@example.invalid", "job_title": "Fitter", "employment_type": "full_time", "department_id": department})
	yearly := p.leaveType("Annual", 21)
	for _, decision := range []string{"approved", "rejected"} {
		p.must("decide on leave", (peopleFlow{f.as("company_admin")}).decide(p.leave(yearly, 2).data["id"], decision), http.StatusOK)
	}
	approved := func(month string) any {
		run := f.call("processPayroll", map[string]any{"period_start": month + "-01", "period_end": month + "-28", "pay_date": month + "-28"})["payroll_run_id"]
		f.call("submitPayrollRun", map[string]any{"payroll_run_id": run})
		f.must("approve the payroll", (peopleFlow{f.as("company_admin")}).decide(run, "approved"), http.StatusOK)
		return run
	}
	f.call("payPayrollRun", map[string]any{"payroll_run_id": approved("2026-01"), "payment_id": uuid.NewString(), "payment_date": "2026-01-28"})
	f.call("reversePayrollRun", map[string]any{"payroll_run_id": approved("2026-02"), "reason": "Wrong hours"})
	f.must("they leave", f.edit(f.first, "Employee", employee, map[string]any{"employment_status": "terminated", "termination_date": "2026-06-30"}), http.StatusOK)

	email := uuid.NewString()[:13] + "@test.local"
	account := accountOf(f.must("a sign-in", f.platform().account(map[string]any{
		"email": email, "position": "Cashier", "mobile": "01000000000", "hire_date": "2026-01-01",
	}), http.StatusOK))
	f.platform().signedIn(email)
	stranger := *f.flowCompany
	stranger.token, stranger.companyID = "", ""
	stranger.must("a wrong password", stranger.ask(http.MethodPost, f.first, "/api/v1/public/auth/login", map[string]any{"email": email, "password": "not this one"}), http.StatusUnauthorized)
	f.call("updateUser", map[string]any{"user_id": account, "status": "inactive"})
}
