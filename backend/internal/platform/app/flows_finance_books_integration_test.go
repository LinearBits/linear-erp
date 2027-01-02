//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// What becomes of a company's assets, budgets, tax returns, bank accounts and
// opening balances is told to its workflows once, with the record as it is
// then, and a rule of its own can refuse it: then nothing of it stays. What
// only follows from a change that was let through, or has happened outside, is
// told, and no rule stops it.
func TestFlowsFinanceBooks(t *testing.T) {
	mail := newMailbox(t)
	f := booksFlow{newFinanceFlow(t)}
	t.Run("a fixed asset", func(t *testing.T) { f.in(t).asset() })
	t.Run("a fixed asset on a bill", func(t *testing.T) { f.in(t).boughtAsset() })
	t.Run("a budget", func(t *testing.T) { f.in(t).budgets() })
	t.Run("a tax return", func(t *testing.T) { f.in(t).taxReturn() })
	t.Run("money between accounts", func(t *testing.T) { f.in(t).transfer() })
	t.Run("a bank statement", func(t *testing.T) { f.in(t).statement() })
	t.Run("opening balances", func(t *testing.T) { f.in(t).openingBalances() })
	t.Run("a payment for a sister company", func(t *testing.T) { f.in(t).sisterPayment() })
	t.Run("an electronic invoice", func(t *testing.T) { f.in(t).electronicInvoice() })
	t.Run("a payment reminder", func(t *testing.T) { f.in(t).reminder(mail) })
	t.Run("steps of a workflow", func(t *testing.T) { f.in(t).steps() })
	t.Run("rules on what people do", func(t *testing.T) { f.in(t).actions() })
	t.Run("the default tax zone", func(t *testing.T) { f.in(t).taxZone() })
	t.Run("a month", func(t *testing.T) { f.in(t).month() })
}

type booksFlow struct{ financeFlow }

func (f booksFlow) in(t *testing.T) booksFlow { return booksFlow{f.financeFlow.in(t)} }

func (f booksFlow) platform() platformFlow { return platformFlow{f.flowCompany} }

func (f booksFlow) clients() clientsFlow {
	return clientsFlow{customersFlow{flowCompany: f.flowCompany}}
}

// tells does what happens under the rule that refuses it, which leaves nothing
// behind, and then without the rule. It returns the record.
func (f booksFlow) tells(h happening) any {
	f.t.Helper()
	if h.rule != "" {
		f.leaves(h.what, func() {
			f.platform().refuseWhen(h.rule, shopSaysNo, h.when)
			f.refused(h.what+", which the rule refuses", h.do(), h.rule, shopSaysNo)
			f.turnOff(h.rule)
		})
		h.rule = ""
	}
	return f.clients().tells(h)
}

// leaves fails when the books differ after what was refused.
func (f booksFlow) leaves(what string, refused func()) {
	f.t.Helper()
	before := f.books()
	refused()
	for table, now := range f.books() {
		if before[table] != now {
			f.t.Fatalf("%s: refused, it still changed %s", what, table)
		}
	}
}

// forbids does what a rule on the action refuses for what the record it is
// about, or the request, says. It leaves nothing behind.
func (f booksFlow) forbids(function, field, cell string, payload map[string]any) {
	f.t.Helper()
	key := "action." + function
	f.leaves(key, func() {
		f.platform().refuseWhen(key, shopSaysNo, map[string]string{field: cell})
		f.refused(key, f.do(f.first, function, payload), key, shopSaysNo)
		f.turnOff(key)
	})
}

func (f booksFlow) books() map[string]string {
	f.t.Helper()
	out := f.clients().books()
	// An accepted request can return while its audit writes are still in flight.
	f.soon("the audit log to reflect every completed request", func() bool {
		status, _ := call(f.t, http.MethodGet, f.first+"/test/audit-drained", "", "")
		if status != http.StatusAccepted && status != http.StatusNoContent {
			f.t.Fatalf("audit worker failed before comparing the books: status %d", status)
		}
		return status == http.StatusNoContent
	})
	for _, table := range []string{
		"audit_logs", "bank_sign_offs", "bank_statement_lines", "budget_lines", "budgets", "collection_notices", "depreciation_entries",
		"depreciation_schedules", "einvoice_documents", "fiscal_periods", "fixed_assets", "fund_transfers", "intercompany_payments", "opening_balances",
		"payments", "tax_payments", "tax_reports", "tax_zones", "transaction_ledgers", "vendors",
	} {
		out[table] = f.platform().text(`SELECT md5(COALESCE(string_agg(r::text, '|' ORDER BY r::text), '')) FROM `+table+` r WHERE r.tenant_id = $1`, f.tenantID)
	}
	return out
}

func (f booksFlow) calls(function string, payload map[string]any) func() answer {
	return f.clients().calls(function, payload)
}

// one is the id of the company's only record that a condition describes.
func (f booksFlow) one(from string, args ...any) string {
	f.t.Helper()
	return f.platform().text(`SELECT id::text FROM `+from, args...)
}

func (f booksFlow) made(entity string, fields map[string]any) any {
	f.t.Helper()
	return f.must("a "+entity, f.create(f.first, entity, fields), http.StatusCreated).data["id"]
}

// told lists what the workflows heard of a record, each word of it after the
// name of its kind.
func told(entity string, changes ...string) []string {
	out := make([]string, len(changes))
	for i, change := range changes {
		if change != "created" && change != "updated" {
			change = "status_changed to " + change
		}
		out[i] = entity + " " + change
	}
	return out
}

var becoming = clientsFlow{}.becomes

// draftAsset is an asset that was entered and not bought yet.
func (f booksFlow) draftAsset(name string, cost float64, bought time.Time) any {
	return f.made("FixedAsset", map[string]any{
		"name": name, "asset_code": "A-" + uuid.NewString()[:8], "category": "equipment", "purchase_cost": cost, "purchase_date": bought.Format(time.DateOnly),
	})
}

func (f booksFlow) asset() {
	today := time.Now().UTC()
	thisMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonth, before := thisMonth.AddDate(0, -1, 0), thisMonth.AddDate(0, -2, 0)
	oven := f.draftAsset("Oven", 1200, lastMonth)
	f.tells(happening{
		what: "an asset is put in use", entity: "FixedAsset", record: oven,
		rule: "record.fixedasset.status", when: map[string]string{"new_status": `"active"`, "purchase_cost": `> 1000`},
		do:   f.calls("acquireAsset", map[string]any{"id": oven, "payment_method": "bank"}),
		told: told("FixedAsset", "active"), holds: map[string]any{"old_status": "draft", "current_value": 1200},
	})
	schedule := f.made("DepreciationSchedule", map[string]any{
		"name": "Oven", "asset_id": oven, "method": "straight_line", "useful_life_months": 1, "salvage_value": 200, "start_date": lastMonth.Format(time.DateOnly),
	})
	f.tells(happening{
		what: "its depreciation starts", entity: "DepreciationSchedule", record: schedule,
		rule: "record.depreciationschedule.status", when: becoming("active"),
		do: f.calls("activateDepreciationSchedule", map[string]any{"id": schedule}), told: told("DepreciationSchedule", "active"),
	})

	// The company let the schedule start; that it is through is a fact.
	f.platform().refuseWhen("record.depreciationschedule.status", shopSaysNo, becoming("posted"))
	f.tells(happening{
		what: "the month's depreciation", entity: "FixedAsset", record: oven, do: f.calls("runDepreciation", map[string]any{}),
		told: told("FixedAsset", "updated"), holds: map[string]any{"current_value": 200},
	})
	f.turnOff("record.depreciationschedule.status")
	f.clients().hears(happening{
		what: "a schedule that is through", entity: "DepreciationSchedule", told: told("DepreciationSchedule", "created", "active", "posted"),
	}, schedule, 0)

	f.tells(happening{
		what: "an asset is sold", entity: "FixedAsset", record: oven,
		rule: "record.fixedasset.status", when: map[string]string{"new_status": `"disposed"`, "current_value": `< 500`},
		do:   f.calls("disposeAsset", map[string]any{"id": oven, "proceeds": 250, "reason": "A new one"}),
		told: told("FixedAsset", "disposed"), holds: map[string]any{"dispose_reason": "A new one"},
	})

	// Sold in the middle of its life, an asset gets the depreciation up to that
	// day first: its new value, and then the sale.
	van := f.draftAsset("Van", 1200, before)
	f.must("put the van in use", f.do(f.first, "acquireAsset", map[string]any{"id": van, "payment_method": "bank"}), http.StatusOK)
	schedule = f.made("DepreciationSchedule", map[string]any{
		"name": "Van", "asset_id": van, "method": "straight_line", "useful_life_months": 12, "salvage_value": 0, "start_date": before.Format(time.DateOnly),
	})
	f.must("depreciate the van", f.do(f.first, "activateDepreciationSchedule", map[string]any{"id": schedule}), http.StatusOK)
	f.forbids("postDepreciationEntry", "useful_life_months", `12`, map[string]any{"id": schedule})
	f.tells(happening{
		what: "one month of it is posted", entity: "FixedAsset", record: van, do: f.calls("postDepreciationEntry", map[string]any{"id": schedule}),
		told: told("FixedAsset", "updated"), holds: map[string]any{"current_value": 1100},
	})
	f.tells(happening{
		what: "an asset is sold in the middle of its life", entity: "FixedAsset", record: van,
		rule: "record.fixedasset.status", when: becoming("disposed"),
		do:   f.calls("disposeAsset", map[string]any{"id": van, "proceeds": 900, "disposal_date": lastMonth.AddDate(0, 0, 14).Format(time.DateOnly)}),
		told: told("FixedAsset", "updated", "disposed"),
	})
	f.platform().heard("its schedule", schedule, told("DepreciationSchedule", "created", "active", "posted")...)
}

func (f booksFlow) boughtAsset() {
	f.made("AssetCategory", map[string]any{
		"name": "Vehicles & Delivery Fleet", "category_code": "VEH", "depreciation_method": "declining_balance", "useful_life_months": 48, "status": "active",
	})
	supplier := f.supplier()
	var bill any
	// buy is a bill for one asset, issued at once.
	buy := func(line map[string]any) func() answer {
		return func() answer {
			got := f.purchase(f.flowCompany, "purchase", supplier, 2400, line, nil)
			bill = got.data["id"]
			return got
		}
	}
	van := f.tells(happening{
		what: "a new asset on a bill", entity: "FixedAsset", rule: "record.fixedasset.create", when: map[string]string{"purchase_cost": `> 2000`},
		do:   buy(map[string]any{"fixed_asset": true, "asset_category": "vehicles"}),
		made: func(answer) any { return f.one(`fixed_assets WHERE source_invoice_id = $1`, bill) },
		told: told("FixedAsset", "created"), holds: map[string]any{
			"status": "active", "current_value": 2400, "category": "vehicles", "depreciation_method": "declining_balance", "useful_life_months": 48,
		},
	})
	credit := func(amount float64) func() answer {
		return f.calls("createSupplierCreditNote", map[string]any{
			"bill_id": bill, "reason": "Dented", "date": time.Now().UTC().Format(time.DateOnly), "idempotency_key": uuid.NewString(),
			"lines": []any{map[string]any{"line": 0, "amount": amount}},
		})
	}
	f.tells(happening{
		what: "a part of it is credited", entity: "FixedAsset", record: van, do: credit(400),
		told: told("FixedAsset", "updated"), holds: map[string]any{"purchase_cost": 2000, "current_value": 2000},
	})
	f.tells(happening{
		what: "all of it is credited", entity: "FixedAsset", record: van, rule: "record.fixedasset.status", when: becoming("disposed"),
		do: credit(2000), told: told("FixedAsset", "disposed"),
	})
	note := f.one(`invoices WHERE credited_invoice_id = $1 ORDER BY created_at DESC LIMIT 1`, bill)

	mixer := f.draftAsset("Mixer", 1, time.Now().UTC())
	f.tells(happening{
		what: "a planned asset on a bill", entity: "FixedAsset", record: mixer, rule: "record.fixedasset.status", when: map[string]string{"name": `"Mixer"`},
		do:   buy(map[string]any{"fixed_asset": true, "asset_id": mixer}),
		told: told("FixedAsset", "active"), holds: map[string]any{"purchase_cost": 2400},
	})
	// Whoever may cancel the document moves the asset with it.
	for _, h := range []struct {
		what, status    string
		document, asset any
	}{
		{"the credit note of an asset is cancelled", "active", note, van},
		{"the bill of an asset is cancelled", "draft", bill, mixer},
	} {
		f.platform().refuseWhen("record.fixedasset.status", shopSaysNo, becoming(h.status))
		f.tells(happening{
			what: h.what, entity: "FixedAsset", record: h.asset,
			do:   func() answer { return f.edit(f.first, "Invoice", h.document, map[string]any{"status": "cancelled"}) },
			told: told("FixedAsset", h.status),
		})
		f.turnOff("record.fixedasset.status")
	}
}

// plan is a budget of 5,000 for a year far away.
func (f booksFlow) plan(name string) (budget, line any) {
	budget = f.made("Budget", map[string]any{"name": name, "fiscal_year": "2041"})
	line = f.made("BudgetLine", map[string]any{
		"budget_id": budget, "account_id": f.accounts["6100"], "name": "Rent", "amount": 5000, "period_start": "2041-01-01", "period_end": "2041-12-31",
	})
	return budget, line
}

func (f booksFlow) budgets() {
	budget, line := f.plan("The shop in 2041")
	do := func(function string, id any) func() answer { return f.calls(function, map[string]any{"id": id}) }
	f.tells(happening{
		what: "a line of a budget is approved", entity: "BudgetLine", record: line, rule: "record.budgetline.status", when: map[string]string{"amount": `> 1000`},
		do: do("approveBudgetLine", line), told: told("BudgetLine", "approved"),
	})
	f.tells(happening{
		what: "a budget is approved", entity: "Budget", record: budget, rule: "record.budget.status", when: becoming("approved"),
		do: do("approveBudget", budget), told: []string{"budget.approved to approved"}, holds: map[string]any{"total_amount": 5000},
	})
	f.tells(happening{
		what: "its line is locked", entity: "BudgetLine", record: line, rule: "record.budgetline.status", when: becoming("locked"),
		do: do("lockBudgetLine", line), told: told("BudgetLine", "locked"),
	})
	f.tells(happening{
		what: "it is closed", entity: "Budget", record: budget, rule: "record.budget.status", when: becoming("closed"),
		do: do("closeBudget", budget), told: told("Budget", "closed"),
	})

	chain := f.made("ApprovalChain", map[string]any{
		"name": "Budgets", "record_type": "budget", "min_amount": 1000, "is_active": true,
		"stages": []any{map[string]any{"name": "Owner", "approver": map[string]any{"type": "role", "role": "company_admin"}, "required_approvals": 1}},
	})
	budget, _ = f.plan("The second shop in 2041")
	owner := f.as("company_admin")
	decide := func(decision string) func() answer {
		return func() answer {
			return owner.do(f.first, "decideApprovalRequest", map[string]any{
				"approval_id": f.one(`approval_workflows WHERE entity_id = $1 AND status = 'pending'`, budget), "decision": decision, "reason": "Less rent",
			})
		}
	}
	for _, h := range []happening{
		{what: "a budget goes to an approver", when: becoming("pending"), do: do("approveBudget", budget), told: told("Budget", "pending")},
		{what: "the approver sends it back", when: becoming("draft"), do: decide("rejected"), told: told("Budget", "draft")},
	} {
		h.entity, h.record, h.rule = "Budget", budget, "record.budget.status"
		f.tells(h)
	}
	f.must("send it again", do("approveBudget", budget)(), http.StatusOK)
	f.tells(happening{
		what: "the approver lets it through", entity: "Budget", record: budget, rule: "record.budget.status", when: becoming("approved"),
		do: decide("approved"), told: []string{"budget.approved to approved"},
	})
	f.must("end the chain", f.edit(f.first, "ApprovalChain", chain, map[string]any{"is_active": false}), http.StatusOK)
}

func (f booksFlow) month() {
	month := f.made("FiscalPeriod", map[string]any{"name": "January 2019", "start_date": "2019-01-01", "end_date": "2019-01-31"})
	for _, step := range []struct{ function, status, event, reason string }{
		{"closeFiscalPeriod", "closed", "fiscal_period.closed", ""},
		{"reopenFiscalPeriod", "open", "fiscal_period.reopened", "A late bill"},
		{"closeFiscalPeriod", "closed", "fiscal_period.closed", ""},
		{"lockFiscalPeriod", "locked", "fiscal_period.locked", ""},
	} {
		payload := map[string]any{"period_id": month}
		if step.reason != "" {
			payload["reason"] = step.reason
		}
		f.tells(happening{
			what: step.function, entity: "FiscalPeriod", record: month, rule: "record.fiscalperiod.status", when: becoming(step.status),
			do: f.calls(step.function, payload), told: []string{step.event + " to " + step.status},
		})
	}
}

func (f booksFlow) taxReturn() {
	service := f.product("Consulting", nil)
	f.must("a sale in the quarter", f.invoice(f.flowCompany, "sent", f.client(nil), piece(service, 1, 1000), map[string]any{"invoice_date": "2025-02-10"}), http.StatusCreated)
	quarter := f.must("the return", f.do(f.first, "generateTaxReport", map[string]any{
		"report_type": "vat_return", "period_start": "2025-01-01", "period_end": "2025-03-31",
	}), http.StatusOK).data["id"]
	moves := func(what, function, status string, more map[string]any) {
		f.t.Helper()
		payload := map[string]any{"id": quarter}
		maps.Copy(payload, more)
		f.tells(happening{
			what: what, entity: "TaxReport", record: quarter, rule: "record.taxreport.status", when: becoming(status),
			do: f.calls(function, payload), told: told("TaxReport", status),
		})
	}
	moves("a return is filed", "submitTaxReport", "submitted", nil)
	moves("it is accepted", "approveTaxReport", "approved", nil)

	pay := f.calls("payTaxReturn", map[string]any{
		"id": quarter, "idempotency_key": uuid.NewString(), "amount": 60, "payment_account_id": "1010", "reference": "TAX-1", "payment_date": "2025-04-20",
	})
	payment := f.tells(happening{
		what: "tax is paid", entity: "TaxPayment", rule: "record.taxpayment.create", when: map[string]string{"amount": `> 50`},
		do: pay, made: f.clients().named("payment_id"), told: told("TaxPayment", "created"),
	})
	f.tells(happening{
		what: "the payment is taken back", entity: "TaxPayment", record: payment, rule: "record.taxpayment.status", when: becoming("reversed"),
		do: f.calls("reverseTaxPayment", map[string]any{"payment_id": payment, "reason": "Typed twice"}), told: told("TaxPayment", "reversed"),
	})
	told, payloads := f.platform().news(quarter)
	if last := len(told) - 1; !slices.Equal(told[last-1:], []string{"TaxReport updated", "TaxReport updated"}) ||
		payloads[last-1]["amount_paid"] != 60.0 || payloads[last]["amount_paid"] != 0.0 {
		f.t.Fatalf("a payment and its reversal change what was paid on the return: %q", told)
	}
	moves("a return is opened again", "reopenTaxReport", "draft", map[string]any{"reason": "A sale is missing"})

	kind := f.made("WithholdingType", map[string]any{"code": "WHT", "name": "Withheld by customers", "rate": 2, "applies_to": "customer", "is_active": true})
	received := f.made("Payment", map[string]any{
		"payment_type": "receipt", "customer_id": f.client(nil), "status": "completed", "amount": 100, "payment_method": "bank_transfer",
		"withholding_type_id": kind, "withholding_base": 100, "withholding_amount": 2,
	})
	f.tells(happening{
		what: "a customer's certificate of tax it withheld", entity: "Payment", record: received,
		do:   f.calls("recordWithholdingCertificate", map[string]any{"payment_id": received, "certificate_number": "C-77"}),
		told: []string{"Payment updated"}, holds: map[string]any{"withholding_certificate_number": "C-77"},
	})
}

// moves is money sent from the bank to the savings account.
func (f booksFlow) moves(amount float64) func() answer {
	return f.calls("transferFunds", map[string]any{
		"from_account_id": f.accounts["1010"], "to_account_id": f.accounts["1000"], "amount": amount, "reference": "Float", "idempotency_key": uuid.NewString(),
	})
}

func (f booksFlow) transfer() {
	transfer := f.tells(happening{
		what: "money is moved", entity: "FundTransfer", rule: "record.fundtransfer.create", when: map[string]string{"amount": `> 500`},
		do: f.moves(700), made: f.clients().named("id"), told: told("FundTransfer", "created"), holds: map[string]any{"status": "posted"},
	})
	f.tells(happening{
		what: "it is taken back", entity: "FundTransfer", record: transfer, rule: "record.fundtransfer.status", when: becoming("voided"),
		do:   f.calls("voidFundTransfer", map[string]any{"transfer_id": transfer, "reason": "The wrong account"}),
		told: told("FundTransfer", "voided"), holds: map[string]any{"void_reason": "The wrong account"},
	})
}

func (f booksFlow) statement() {
	march := map[string]any{
		"account_id": f.accounts["1010"], "statement_date": "2019-03-31", "period_start": "2019-03-01", "opening_balance": 0, "closing_balance": 0,
	}
	f.forbids("completeBankSignOff", "account_code", `"1010"`, march)
	f.forbids("importBankStatement", "account_code", `"1010"`, map[string]any{
		"account_id": f.accounts["1010"], "lines": []any{map[string]any{"date": "2019-03-05", "description": "Card sales", "amount": 40}},
	})
	signOff := f.tells(happening{
		what: "a statement is signed off", entity: "BankSignOff", rule: "record.banksignoff.create", when: map[string]string{"statement_date": `"2019-03-31"`},
		do: f.calls("completeBankSignOff", march), made: f.clients().named("id"),
		told: told("BankSignOff", "created"), holds: map[string]any{"status": "completed"},
	})
	f.tells(happening{
		what: "it is opened again", entity: "BankSignOff", record: signOff, rule: "record.banksignoff.status", when: becoming("reopened"),
		do:   f.calls("reopenBankSignOff", map[string]any{"sign_off_id": signOff, "reason": "A line is wrong"}),
		told: told("BankSignOff", "reopened"), holds: map[string]any{"reopen_reason": "A line is wrong"},
	})
}

func (f booksFlow) openingBalances() {
	f.must("somebody who owes money", f.create(f.first, "Customer", map[string]any{"full_name": "Old Customer"}), http.StatusCreated)
	save := func(bank float64, revision any) func() answer {
		return f.calls("saveOpeningBalances", map[string]any{
			"cutover_date": "2018-12-31", "revision": revision,
			"lines": []any{
				map[string]any{"label": "1010", "debit": bank}, map[string]any{"label": "1100", "debit": 400}, map[string]any{"label": "3000", "credit": bank + 400},
			},
			"documents": []any{map[string]any{
				"side": "receivable", "label": "Old Customer", "number": "OLD-1", "date": "2018-11-02", "due_date": "2018-12-02", "amount": 400,
			}},
		})
	}
	set := f.tells(happening{
		what: "opening balances are entered", entity: "OpeningBalance", rule: "record.openingbalance.create", when: map[string]string{"status": `"draft"`},
		do: save(1000, nil), made: f.clients().named("id"), told: told("OpeningBalance", "created"),
	})
	revised := f.must("enter another figure", save(900, f.read("OpeningBalance", set)["revision"])(), http.StatusOK)
	f.clients().hears(happening{what: "another figure", entity: "OpeningBalance", told: told("OpeningBalance", "updated")}, set, 1)
	invoices := f.count(`event_outbox WHERE tenant_id = $1 AND payload_json->>'entity_type' = 'Invoice'`, f.tenantID)
	f.tells(happening{
		what: "they are posted", entity: "OpeningBalance", record: set, rule: "record.openingbalance.status", when: becoming("posted"),
		do:   f.calls("postOpeningBalances", map[string]any{"id": set, "revision": revised.data["revision"]}),
		told: told("OpeningBalance", "posted"),
	})
	if now := f.count(`event_outbox WHERE tenant_id = $1 AND payload_json->>'entity_type' = 'Invoice'`, f.tenantID); now != invoices {
		f.t.Fatal("an old invoice was announced as if it had been issued today")
	}
	f.tells(happening{
		what: "they are taken back", entity: "OpeningBalance", record: set, rule: "record.openingbalance.status", when: becoming("reversed"),
		do:   f.calls("reverseOpeningBalances", map[string]any{"id": set, "reason": "The bank was wrong"}),
		told: told("OpeningBalance", "reversed"),
	})
	draft := f.one(`opening_balances WHERE company_id = $1 AND status = 'draft'`, f.companyID)
	f.clients().hears(happening{what: "the figures are kept as a draft", entity: "OpeningBalance", told: told("OpeningBalance", "created")}, draft, 0)
	f.tells(happening{
		what: "the draft is thrown away", entity: "OpeningBalance", record: draft, rule: "record.openingbalance.status", when: becoming("discarded"),
		do: f.calls("discardOpeningBalances", map[string]any{"id": draft}), told: told("OpeningBalance", "discarded"),
	})
}

// sister is another company of the same people, with a chart of its own.
func (f booksFlow) sister(name string) *flowCompany {
	f.t.Helper()
	other := *f.flowCompany
	other.companyID = uuid.NewString()
	f.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD')`, other.companyID, f.tenantID, name)
	other.must("its chart of accounts", other.do(f.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	return &other
}

func (f booksFlow) sisterPayment() {
	theirs := f.sister("Sister Trading")
	supplier := theirs.must("us as their supplier", theirs.create(f.first, "Vendor", map[string]any{"name": "The shop"}), http.StatusCreated).data["id"]
	f.must("know them", f.do(f.first, "setSisterCompany", map[string]any{"company_id": theirs.companyID, "customer_id": f.client(nil)}), http.StatusOK)
	f.must("they know us", theirs.do(f.first, "setSisterCompany", map[string]any{"company_id": f.companyID, "supplier_id": supplier}), http.StatusOK)
	rent := f.one(`chart_of_accounts WHERE company_id = $1 AND account_code = '6100'`, theirs.companyID)
	id := f.must("pay their rent", f.do(f.first, "recordSisterPayment", map[string]any{
		"company_id": theirs.companyID, "kind": "expense", "partner_account_id": rent, "account_id": f.accounts["1010"], "amount": 100,
		"reference": "RENT-4", "idempotency_key": uuid.NewString(),
	}), http.StatusOK).data["id"]
	f.must("take it back", theirs.do(f.first, "voidSisterPayment", map[string]any{"payment_id": id, "reason": "Paid already"}), http.StatusOK)
	told, payloads := f.platform().news(id)
	want := []string{
		"IntercompanyPayment created", "IntercompanyPayment created", "IntercompanyPayment status_changed to voided", "IntercompanyPayment status_changed to voided",
	}
	if !slices.Equal(told, want) {
		f.t.Fatalf("the workflows of two companies were told %q", told)
	}
	for i, payload := range payloads {
		us := payload["company_id"] == f.companyID
		other, account, journal := f.companyID, rent, "journal_id"
		if us {
			other, account = theirs.companyID, f.accounts["1010"]
		}
		if i > 1 {
			journal = "void_journal_id"
		}
		f.carries("IntercompanyPayment", payload, "account_id", "amount", "base_amount", "bill_id", "currency", "journal_id", "kind", "notes", "paid",
			"payment_date", "payment_id", "payment_number", "reference", "status", "void_journal_id", "void_reason", "voided_at")
		if strings.Contains(fmt.Sprint(payload), other) {
			f.t.Errorf("a company is told who the other one is: %v", payload)
		}
		if payload["paid"] != us || payload["account_id"] != account || f.count(`journals WHERE id = $1 AND company_id = $2`, payload[journal], payload["company_id"]) != 1 {
			f.t.Errorf("a company is told of books that are not its own: %v", payload)
		}
	}
}

func (f booksFlow) electronicInvoice() {
	f.exec(`UPDATE companies SET address = '1 River Street', city = 'Cairo', country = 'Egypt', tax_id = 'TAX-9' WHERE id = $1`, f.companyID)
	invoice := f.must("an invoice", f.invoice(f.flowCompany, "sent", f.client(map[string]any{
		"billing_country": "Kenya", "billing_address": "2 Hill Road", "billing_city": "Nairobi",
	}), piece(f.product("Advice", nil), 1, 100), nil), http.StatusCreated).data["id"]
	f.must("make its electronic form", f.do(f.first, "makeEInvoice", map[string]any{"invoice_id": invoice}), http.StatusOK)
	form := f.one(`einvoice_documents WHERE invoice_id = $1`, invoice)
	f.must("cancel the invoice", f.edit(f.first, "Invoice", invoice, map[string]any{"status": "cancelled"}), http.StatusOK)
	payload := f.platform().heard("an electronic invoice", form, told("EInvoice", "created", "withdrawn")...)
	f.carries("EInvoice", payload, "created_at", "customer_id", "document_date", "document_number", "document_type", "invoice_id", "made_by_id",
		"provider", "provider_messages", "provider_reference", "status")
	if payload["old_status"] != "ready" || payload["invoice_id"] != invoice || payload["document_type"] != "invoice" {
		f.t.Fatalf("the workflows read %v", payload)
	}
	f.platform().keepsSecrets("an electronic invoice", form)
}

// carries fails unless a record that has no page of its own is told with
// exactly these fields, the ones a workflow is offered.
func (f booksFlow) carries(entity string, payload map[string]any, want ...string) {
	f.t.Helper()
	var got, offered []string
	for name := range payload {
		if !slices.Contains([]string{"id", "tenant_id", "company_id", "entity_type", "entity_name", "_actor_id", "record_change", "old_status", "new_status"}, name) {
			got = append(got, name)
		}
	}
	fields, listed := recordfields.AnnouncedFields(entity)
	for _, field := range fields {
		offered = append(offered, field.Name)
	}
	slices.Sort(got)
	slices.Sort(offered)
	if !slices.Equal(got, want) || (listed && !slices.Equal(offered, want)) {
		f.t.Fatalf("%s is told with %q and offered with %q, want %q", entity, got, offered, want)
	}
}

func (f booksFlow) reminder(mail *mailbox) {
	const address = "late@example.test"
	customer, long := f.client(map[string]any{"email": address}), time.Now().UTC().AddDate(0, 0, -50)
	f.must("an invoice nobody paid", f.invoice(f.flowCompany, "sent", customer, piece(f.product("Repair", nil), 1, 100), map[string]any{
		"invoice_date": long.Format(time.DateOnly), "due_at": long.AddDate(0, 0, 30).Format(time.DateOnly),
	}), http.StatusCreated)
	first := map[string]any{"customer_id": customer, "stage": "reminder"}
	for function, payload := range map[string]map[string]any{
		"sendCollectionNotice": first, "logCollectionContact": {"customer_id": customer, "outcome": "no_answer"},
	} {
		f.forbids(function, "email", fmt.Sprintf("%q", address), payload)
	}
	send := f.calls("sendCollectionNotice", first)
	mail.closed.Store(true)
	if got := send(); got.status < 400 {
		f.t.Fatalf("a reminder nobody took: %d %s", got.status, got.body)
	}
	mail.closed.Store(false)
	notice := f.one(`collection_notices WHERE customer_id = $1`, customer)
	f.platform().heard("a reminder that did not go", notice, told("CollectionNotice", "created", "failed")...)
	f.must("the second try", send(), http.StatusOK)
	if n := mail.to(address); n != 1 {
		f.t.Fatalf("%d reminders arrived", n)
	}
	payload := f.platform().heard("the second try", notice, told("CollectionNotice", "created", "failed", "sending", "sent")...)
	f.carries("CollectionNotice", payload, "amount", "attempts", "automatic", "created_at", "created_by_id", "customer_id", "days_overdue", "invoice_ids",
		"message", "oldest_invoice_id", "sent_at", "stage", "status", "subject", "to_email", "updated_at")
	if payload["amount"] != 110.0 || payload["attempts"] != 2.0 || payload["to_email"] != address || payload["automatic"] != false || payload["sent_at"] == nil {
		f.t.Fatalf("the workflows read %v", payload)
	}
}

func (f booksFlow) taxZone() {
	home := f.one(`tax_zones WHERE company_id = $1 AND is_default`, f.companyID)
	f.tells(happening{
		what: "another zone becomes the default", entity: "TaxZone", record: home,
		do: func() answer {
			return f.create(f.first, "TaxZone", map[string]any{"name": "Abroad", "country_code": "DE", "is_default": true})
		},
		told: told("TaxZone", "updated"), holds: map[string]any{"is_default": false},
	})
}

// onEvent publishes a workflow that takes a step on each record of a type that
// an event is about, and returns how it ends.
func (f booksFlow) onEvent(event, entity, action string) (stop func()) {
	return staffFlow{peopleFlow{flowCompany: f.flowCompany}}.onEvent(event, entity, action)
}

func (f booksFlow) steps() {
	stop := f.onEvent("entity.created", "FundTransfer", "void")
	transfer := f.must("move money", f.moves(40)(), http.StatusOK).data["id"]
	f.soon("the workflow takes the transfer back", func() bool {
		row := f.read("FundTransfer", transfer)
		return row["status"] == "voided" && row["void_reason"] == "Tell us more"
	})
	stop()

	stop = f.onEvent("budget.approved", "Budget", "close")
	budget, _ := f.plan("The third shop in 2041")
	f.must("approve it", f.do(f.first, "approveBudget", map[string]any{"id": budget}), http.StatusOK)
	f.soon("the workflow closes the budget", func() bool { return f.read("Budget", budget)["status"] == "closed" })
	stop()
}

// actions: a rule on what people do reads the record they do it to, and what
// they ask for.
func (f booksFlow) actions() {
	printer := f.draftAsset("Printer", 600, time.Now().UTC())
	transfer := f.must("move money", f.moves(80)(), http.StatusOK).data["id"]
	set := f.must("opening balances", f.do(f.first, "saveOpeningBalances", map[string]any{
		"cutover_date": "2018-12-31", "lines": []any{map[string]any{"label": "1010", "debit": 5}, map[string]any{"label": "3000", "credit": 5}}, "documents": []any{},
	}), http.StatusOK)
	for _, action := range []struct {
		function, field, cell string
		payload               map[string]any
	}{
		{"acquireAsset", "purchase_cost", `> 500`, map[string]any{"id": printer, "payment_method": "bank"}},
		{"disposeAsset", "current_value", `600`, map[string]any{"id": printer, "reason": "Broken"}},
		{"voidFundTransfer", "amount", `80`, map[string]any{"transfer_id": transfer, "reason": "Twice"}},
		{"postOpeningBalances", "cutover_date", `"2018-12-31"`, map[string]any{"id": set.data["id"], "revision": set.data["revision"]}},
		{"reverseOpeningBalances", "request.reason", `"Wrong"`, map[string]any{"id": set.data["id"], "reason": "Wrong"}},
	} {
		f.forbids(action.function, action.field, action.cell, action.payload)
		f.must(action.function+" without the rule", f.do(f.first, action.function, action.payload), http.StatusOK)
	}
}
