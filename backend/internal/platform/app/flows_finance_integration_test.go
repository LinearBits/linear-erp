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
	"github.com/shopspring/decimal"
)

// The tax a company charges, when its invoices are due, who may issue them and
// who approves what it books follow its own rules at once, and are as they
// always were without one.
func TestFlowsFinance(t *testing.T) {
	f := newFinanceFlow(t)
	t.Run("the tax of a product category", func(t *testing.T) { f.in(t).taxRule() })
	t.Run("when a sales invoice is due", func(t *testing.T) { f.in(t).termsRule() })
	t.Run("credit on an invoice without an order", func(t *testing.T) { f.in(t).creditRule() })
	t.Run("the lowest price on an invoice without an order", func(t *testing.T) { f.in(t).minPriceRule() })
	t.Run("a discount on an invoice without an order", func(t *testing.T) { f.in(t).discountRule() })
	t.Run("who approves what is booked", func(t *testing.T) { f.in(t).approvals() })
}

// financeFlow is a shop in California with a chart of accounts and a tax zone
// of 10%, and 4% more on food. accountant keeps its books.
type financeFlow struct {
	*flowCompany
	accountant *flowCompany
	accounts   map[string]string
}

func newFinanceFlow(t *testing.T) financeFlow {
	c := newFlowCompany(t, 1)
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	zone := c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{
		"name": "Home", "country_code": "US", "state_code": "CA", "is_default": true,
	}), http.StatusCreated).data["id"]
	for _, tax := range []map[string]any{
		{"name": "Sales tax", "rate": 10, "priority": 1},
		{"name": "Food levy", "rate": 4, "priority": 2, "product_category": "food"},
	} {
		tax["tax_zone_id"] = zone
		c.must("a tax", c.create(c.first, "TaxRule", tax), http.StatusCreated)
	}
	f := financeFlow{flowCompany: c, accountant: c.as("accountant"), accounts: map[string]string{}}
	rows, err := c.pool.Query(t.Context(), `SELECT account_code, id::text FROM chart_of_accounts WHERE company_id = $1`, c.companyID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var code, id string
		if err := rows.Scan(&code, &id); err != nil {
			t.Fatal(err)
		}
		f.accounts[code] = id
	}
	return f
}

func (f financeFlow) in(t *testing.T) financeFlow {
	f.flowCompany, f.accountant = f.flowCompany.in(t), f.accountant.in(t)
	return f
}

// product is a service, so no stock is needed to sell it.
func (f financeFlow) product(name string, fields map[string]any) string {
	f.t.Helper()
	row := map[string]any{
		"name": name + " " + uuid.NewString()[:8], "sku": "F-" + uuid.NewString()[:8], "price": 100,
		"product_type": "service", "track_inventory": false,
	}
	maps.Copy(row, fields)
	return fmt.Sprint(f.must("a product", f.create(f.first, "Product", row), http.StatusCreated).data["id"])
}

func (f financeFlow) client(fields map[string]any) string {
	f.t.Helper()
	row := map[string]any{"full_name": "Client " + uuid.NewString()[:8]}
	maps.Copy(row, fields)
	return fmt.Sprint(f.must("a customer", f.create(f.first, "Customer", row), http.StatusCreated).data["id"])
}

// invoice is a sales invoice of one line, saved by who.
func (f financeFlow) invoice(who *flowCompany, status, customer string, line, fields map[string]any) answer {
	f.t.Helper()
	row := map[string]any{"invoice_type": "sales", "status": status, "customer_id": customer, "items": []any{line}}
	maps.Copy(row, fields)
	return who.create(f.first, "Invoice", row)
}

func (f financeFlow) issue(who *flowCompany, invoice any) answer {
	f.t.Helper()
	return who.edit(f.first, "Invoice", invoice, map[string]any{"status": "sent"})
}

func piece(product string, quantity, price float64) map[string]any {
	return map[string]any{"product_id": product, "quantity": quantity, "unit_price": price}
}

// says fails unless the answer is a refusal of the request in these words.
func (f financeFlow) says(what string, got answer, words string) {
	f.t.Helper()
	if got.status < 400 || got.status > 499 || !strings.Contains(got.message, words) {
		f.t.Fatalf("%s: answered %d %q, want a refusal that says %q\n%s", what, got.status, got.message, words, got.body)
	}
}

// ruledBy is whether the record names a rule of the company's own that decided
// on it, as its page shows them.
func ruledBy(record map[string]any, key string) bool {
	payload, _ := record["raw_payload"].(map[string]any)
	return strings.Contains(fmt.Sprint(payload["logic_applied"]), key)
}

func sameMoney(t *testing.T, what string, got any, want string) {
	t.Helper()
	amount, err := decimal.NewFromString(fmt.Sprint(got))
	if err != nil || !amount.Equal(decimal.RequireFromString(want)) {
		t.Errorf("%s: %v, want %s", what, got, want)
	}
}

func (f financeFlow) taxRule() {
	const key = "tax.determine_rate"
	type good struct {
		id, category string
		rate         any
	}
	warehouse, register := uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Shop floor')`, warehouse, f.tenantID, f.companyID)
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Till', 'open')`,
		register, f.tenantID, f.companyID, warehouse)
	f.exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status) VALUES ($1, $2, $3, $4, 'Rana', 'active')`,
		uuid.NewString(), f.tenantID, f.companyID, f.userID)
	// Each of them costs 100, so the tax of one is its rate.
	var goods []good
	for name, own := range map[string]good{
		"Bread": {category: "food"}, "Atlas": {category: "Books"}, "Lamp": {}, "Wine": {category: "food", rate: 20.0}, "Stamps": {category: "exempt"},
	} {
		own.id = f.product(name, map[string]any{
			"tax_category": own.category, "tax_rate": own.rate, "product_type": "standard", "track_inventory": true,
		})
		f.exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available)
			VALUES ($1, $2, $3, $4, $5, 50, 50)`, uuid.NewString(), f.tenantID, f.companyID, own.id, warehouse)
		goods = append(goods, own)
	}
	supplier := f.must("a supplier", f.create(f.first, "Vendor", map[string]any{"name": "Mill " + uuid.NewString()[:8]}), http.StatusCreated).data["id"]
	buyer, exempt := f.client(nil), f.client(map[string]any{"tax_exempt": true})
	opened := f.must("open the till", f.do(f.first, "openPosSession", map[string]any{"register_id": register, "opening_balance": 100}), http.StatusOK)
	session, _ := opened.data["session"].(map[string]any)

	// ring sells one of each. The tax is worked out before the payment from the
	// rates the till is given, as its screen does (checkout.ts), and the server
	// books the sale only when its own total is the same.
	ring := func(what, customer, want string) map[string]any {
		f.t.Helper()
		rates := f.must("the till's rates", f.do(f.first, "getSaleTaxRates", map[string]any{}), http.StatusOK).data
		included := rates["prices_include_tax"] == true
		subtotal, tax, hundred := decimal.Zero, decimal.Zero, decimal.NewFromInt(100)
		var items []any
		for _, g := range goods {
			rate, _ := rates["default_rate"].(float64)
			categories, _ := rates["category_rates"].(map[string]any)
			for name, of := range categories {
				if strings.EqualFold(name, g.category) {
					rate, _ = of.(float64)
				}
			}
			if own, has := g.rate.(float64); has {
				rate = own
			}
			if g.category == "exempt" || customer == exempt {
				rate = 0
			}
			lineTax := decimal.NewFromFloat(rate)
			if included {
				lineTax = hundred.Sub(hundred.Div(decimal.NewFromInt(1).Add(lineTax.Div(hundred))))
			}
			subtotal, tax = subtotal.Add(hundred), tax.Add(lineTax.Round(2))
			items = append(items, piece(g.id, 1, 100))
		}
		total := subtotal
		if !included {
			total = total.Add(tax)
		}
		sold := f.must(what, f.do(f.first, "processSaleTransaction", map[string]any{
			"register_id": register, "session_id": session["id"], "warehouse_id": warehouse, "customer_id": customer,
			"idempotency_key": uuid.NewString(), "payment_method": "cash", "items": items,
			"subtotal": subtotal, "tax": tax, "total": total, "amount_received": total,
		}), http.StatusOK)
		sale := f.read("Sale", sold.data["sale_id"])
		sameMoney(f.t, what+", as the till shows it", tax, want)
		sameMoney(f.t, what+", as it is booked", sale["tax"], want)
		return sale
	}
	documents := func(when, customer, sales, purchases string) {
		f.t.Helper()
		var items []any
		for _, g := range goods {
			items = append(items, piece(g.id, 1, 100))
		}
		for _, doc := range []struct {
			entity, tax, want string
			fields            map[string]any
		}{
			{"Quotation", "tax_amount", sales, map[string]any{"customer_id": customer}},
			{"SalesOrder", "tax_amount", sales, map[string]any{"customer_id": customer}},
			{"Invoice", "tax", sales, map[string]any{"customer_id": customer, "invoice_type": "sales"}},
			{"PurchaseOrder", "tax_total", purchases, map[string]any{"supplier_id": supplier}},
			{"Invoice", "tax", purchases, map[string]any{"supplier_id": supplier, "invoice_type": "purchase"}},
		} {
			if doc.want == "" {
				continue
			}
			doc.fields["items"] = items
			if doc.entity == "Invoice" {
				doc.fields["status"] = "draft"
			}
			what := fmt.Sprintf("%s, tax on a %s %v", when, doc.entity, doc.fields["invoice_type"])
			saved := f.must(what, f.create(f.first, doc.entity, doc.fields), http.StatusCreated)
			sameMoney(f.t, what, f.read(doc.entity, saved.data["id"])[doc.tax], doc.want)
		}
	}
	pricesIncludeTax := func(on bool) {
		f.t.Helper()
		f.exec(`UPDATE companies SET prices_include_tax = $2 WHERE id = $1`, f.companyID, on)
	}

	ring("a sale without a rule", buyer, "54")
	documents("without a rule", buyer, "54", "54")

	f.put(key, rule{
		reads:   []string{"channel", "product_category", "state_code"},
		answers: []string{"apply_zero_tax", "taxable_shipping", "rate_override_pct", "reason"},
		rows: [][]string{
			{`"purchase"`, ``, ``, `false`, `true`, `7`, `"What we buy"`},
			{``, `"books"`, `"CA"`, `true`, `true`, `-1`, `"No tax on books here"`},
			{`"pos"`, `"food"`, ``, `false`, `true`, `5`, `"Food over the counter"`},
			{``, `"food"`, ``, `false`, `true`, `6`, `"Food"`},
			{``, ``, ``, `false`, `true`, `-1`, `""`},
		},
	})
	// Bread 5, the atlas nothing, the lamp the zone's 10, the wine its own 20.
	if sale := ring("a sale under the rule", buyer, "35"); !ruledBy(sale, key) {
		f.t.Errorf("the sale does not name the rule: %v", sale["raw_payload"])
	}
	documents("under the rule", buyer, "36", "41")
	ring("a sale to an exempt customer", exempt, "0")
	documents("under the rule, exempt", exempt, "0", "")
	pricesIncludeTax(true)
	ring("a sale at prices with tax", buyer, "30.52")
	documents("under the rule, at prices with tax", buyer, "31.42", "")
	pricesIncludeTax(false)

	line := piece(goods[slices.IndexFunc(goods, func(g good) bool { return g.category == "Books" })].id, 1, 100)
	invoice := f.must("an invoice for a book", f.invoice(f.accountant, "sent", buyer, line, nil), http.StatusCreated)
	if row := f.read("Invoice", invoice.data["id"]); !ruledBy(row, key) || !strings.Contains(fmt.Sprint(row["raw_payload"]), "No tax on books here") {
		f.t.Errorf("the invoice does not say why it has no tax: %v", row["raw_payload"])
	}

	f.turnOff(key)
	ring("a sale after the rule", buyer, "54")
	documents("after the rule", buyer, "54", "54")
}

// dueIn is how many days after its date an invoice is due.
func (f financeFlow) dueIn(invoice map[string]any) int {
	f.t.Helper()
	day := func(field string) time.Time {
		text := fmt.Sprint(invoice[field])
		at, err := time.Parse(time.DateOnly, text[:min(len(text), len(time.DateOnly))])
		if err != nil {
			f.t.Fatalf("%s of the invoice is %q", field, text)
		}
		return at
	}
	return int(day("due_at").Sub(day("invoice_date")).Hours() / 24)
}

func (f financeFlow) termsRule() {
	const key = "finance.payment_terms"
	f.exec(`INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date)
		VALUES ($1, $2, $3, 'EUR', 'USD', 1.5, CURRENT_DATE - 1)`, uuid.NewString(), f.tenantID, f.companyID)
	item := f.product("Advice", map[string]any{"tax_category": "exempt"})
	plain, gold := f.client(nil), f.client(map[string]any{"loyalty_tier": "Gold"})
	agreed := f.client(map[string]any{"loyalty_tier": "Gold", "payment_terms": "net_90"})

	bill := func(what, customer string, price float64, fields map[string]any, terms string, days int) map[string]any {
		f.t.Helper()
		saved := f.must(what, f.invoice(f.accountant, "sent", customer, piece(item, 1, price), fields), http.StatusCreated)
		row := f.read("Invoice", saved.data["id"])
		if row["payment_terms"] != terms || f.dueIn(row) != days {
			f.t.Errorf("%s: %v, due after %d days; want %s, after %d", what, row["payment_terms"], f.dueIn(row), terms, days)
		}
		return row
	}
	ordered := func(what, customer string, fields map[string]any, terms string, days int) {
		f.t.Helper()
		row := map[string]any{"customer_id": customer, "items": []any{piece(item, 1, 100)}}
		maps.Copy(row, fields)
		order := f.must("an order", f.create(f.first, "SalesOrder", row), http.StatusCreated).data["id"]
		f.must("confirm the order", f.edit(f.first, "SalesOrder", order, map[string]any{"status": "confirmed"}), http.StatusOK)
		billed := f.must(what, f.do(f.first, "invoiceSalesOrder", map[string]any{"sales_order_id": order}), http.StatusOK)
		invoice := f.read("Invoice", billed.data["invoice_id"])
		if invoice["payment_terms"] != terms || f.dueIn(invoice) != days {
			f.t.Errorf("%s: %v, due after %d days; want %s, after %d", what, invoice["payment_terms"], f.dueIn(invoice), terms, days)
		}
	}
	usual := func(when string) {
		f.t.Helper()
		bill("a small invoice "+when, plain, 100, nil, "net_15", 15)
		bill("a gold customer's "+when, gold, 100, nil, "net_15", 15)
		bill("a large one "+when, plain, 5000, nil, "net_30", 30)
		ordered("an order's invoice "+when, gold, nil, "net_30", 30)
	}
	usual("without a rule")

	f.put(key, rule{
		reads:   []string{"customer_tier", "currency", "invoice_total"},
		answers: []string{"due_days", "payment_terms_label"},
		rows: [][]string{
			{`"gold"`, ``, ``, `60`, `"Sixty days for our gold customers"`},
			{``, `"EUR"`, `> 140`, `10`, `""`},
			{``, `"EUR"`, ``, `3`, `""`},
			{``, ``, `> 1000`, `45`, `"Net 45"`},
			{``, ``, ``, `0`, `""`},
		},
	})
	row := bill("a gold customer's", gold, 100, nil, "Sixty days for our gold customers", 60)
	if !ruledBy(row, key) {
		f.t.Errorf("the invoice does not name the rule: %v", row["raw_payload"])
	}
	bill("100 euros are 150 of the company's money", plain, 100, map[string]any{"currency": "EUR"}, "net_10", 10)
	bill("50 euros are 75", plain, 50, map[string]any{"currency": "EUR"}, "net_3", 3)
	bill("a large one", plain, 5000, nil, "net_45", 45)
	bill("a small one", plain, 100, nil, "immediate", 0)
	bill("terms the customer agreed to", agreed, 100, nil, "net_90", 90)
	bill("terms somebody chose", gold, 100, map[string]any{"payment_terms": "net_7"}, "net_7", 7)
	ordered("a gold customer's order", gold, nil, "Sixty days for our gold customers", 60)
	ordered("terms agreed on the order", gold, map[string]any{"payment_terms": "net_7"}, "net_7", 7)

	draft := f.must("a draft", f.invoice(f.accountant, "draft", plain, piece(item, 1, 100), nil), http.StatusCreated).data["id"]
	f.must("a larger draft", f.accountant.edit(f.first, "Invoice", draft, map[string]any{"items": []any{piece(item, 50, 100)}}), http.StatusOK)
	f.must("issue the draft", f.issue(f.accountant, draft), http.StatusOK)
	if row := f.read("Invoice", draft); row["payment_terms"] != "net_45" || f.dueIn(row) != 45 {
		f.t.Errorf("a draft that grew is due after %d days, %v", f.dueIn(row), row["payment_terms"])
	}

	f.turnOff(key)
	usual("after the rule")
}

func (f financeFlow) creditRule() {
	const key = "sales.credit_check"
	item := f.product("Repairs", map[string]any{"tax_category": "exempt"})
	customer := f.client(map[string]any{"credit_limit": 100, "allow_credit": true})
	bill := func(who *flowCompany, status string, price float64) answer {
		f.t.Helper()
		return f.invoice(who, status, customer, piece(item, 1, price), nil)
	}
	f.must("credit is not checked on invoices", bill(f.accountant, "sent", 90), http.StatusCreated)
	other := f.client(map[string]any{"credit_limit": 1200, "allow_credit": true})
	f.must("most of another customer's credit", f.invoice(f.accountant, "sent", other, piece(item, 1, 746.07), nil), http.StatusCreated)

	f.put(key, rule{
		reads:   []string{"order_total", "open_balance"},
		answers: []string{"approved", "limit_remaining", "rejection_reason"},
		rows: [][]string{
			{`> 300`, ``, `false`, `0`, `"Call before you bill more than 300"`},
			{`< 10`, `> 0`, `false`, `0`, `"Settle the last invoice first"`},
			{``, ``, `true`, `0`, `""`},
		},
	})
	const needs = "This invoice needs a supervisor: "
	f.namesRule("a large invoice", bill(f.accountant, "sent", 400), key, "past their credit limit of 100.00 (they owe 90.00): Call before you bill more than 300. Save it as a draft for a supervisor to issue")
	f.namesRule("a small one of somebody who owes", bill(f.accountant, "sent", 5), key, needs+"Settle the last invoice first")
	allowed := f.must("past the limit, and the rule approves it", bill(f.accountant, "sent", 200), http.StatusCreated)
	if row := f.read("Invoice", allowed.data["id"]); !ruledBy(row, key) {
		f.t.Errorf("the invoice does not name the rule: %v", row["raw_payload"])
	}
	draft := f.must("a draft of it", bill(f.accountant, "draft", 400), http.StatusCreated).data["id"]
	f.namesRule("the accountant issues the draft", f.issue(f.accountant, draft), key, "Call before you bill more than 300")
	f.must("a supervisor issues the draft", f.issue(f.as("supervisor"), draft), http.StatusOK)

	f.put(key, rule{
		reads: []string{"order_total"}, answers: []string{"approved", "limit_remaining", "rejection_reason"},
		rows: [][]string{{`> available_credit`, `false`, `0`, `"Order exceeds available credit"`}, {``, `true`, `0`, `""`}},
	})
	f.namesRule("a cent more than is left", f.invoice(f.accountant, "sent", other, piece(item, 1, 453.94), nil), key, "Order exceeds available credit")
	f.must("exactly what is left", f.invoice(f.accountant, "sent", other, piece(item, 1, 453.93), nil), http.StatusCreated)
	unlimited, late := f.client(nil), f.client(nil)
	f.must("a rule about the credit left lets a customer without a limit through", f.invoice(f.accountant, "sent", unlimited, piece(item, 1, 90000), nil), http.StatusCreated)

	ago := func(days int) string { return time.Now().UTC().AddDate(0, 0, -days).Format(time.DateOnly) }
	f.must("an invoice that is 20 days late", f.invoice(f.accountant, "sent", late, piece(item, 1, 50), map[string]any{"invoice_date": ago(40), "due_at": ago(20)}), http.StatusCreated)
	f.put(key, rule{
		reads: []string{"has_credit_limit", "overdue_days"}, answers: []string{"approved", "limit_remaining", "rejection_reason"},
		rows: [][]string{{`false`, `20`, `false`, `0`, `"Settle the old invoice first"`}, {``, ``, `true`, `0`, `""`}},
	})
	f.namesRule("another one of a customer who is late", f.invoice(f.accountant, "sent", late, piece(item, 1, 50), nil), key, needs+"Settle the old invoice first")
	f.must("one of a customer who is not", f.invoice(f.accountant, "sent", unlimited, piece(item, 1, 50), nil), http.StatusCreated)

	f.turnOff(key)
	f.must("a large invoice after the rule", bill(f.accountant, "sent", 400), http.StatusCreated)
}

func (f financeFlow) minPriceRule() {
	const key = "pricing.min_price_guard"
	guarded := f.product("Survey", map[string]any{"min_price": 80, "tax_category": "exempt"})
	free := f.product("Drawing", map[string]any{"tax_category": "exempt"})
	customer := f.client(nil)
	bill := func(who *flowCompany, status, product string, quantity, price float64) answer {
		f.t.Helper()
		return f.invoice(who, status, customer, piece(product, quantity, price), nil)
	}
	const below = " below the minimum price. Save it as a draft for a supervisor to issue"
	f.must("above the product's minimum", bill(f.accountant, "sent", guarded, 1, 85), http.StatusCreated)
	f.says("below the product's minimum", bill(f.accountant, "sent", guarded, 1, 70), below)
	f.must("a product without a minimum", bill(f.accountant, "sent", free, 1, 1), http.StatusCreated)

	f.put(key, rule{
		reads:   []string{"product_id", "quantity", "final_price"},
		answers: []string{"allowed", "floor_price", "reason"},
		rows: [][]string{
			{`"` + free + `"`, `< 2`, ``, `false`, `0`, `"Drawings go in pairs"`},
			{`"` + free + `"`, ``, ``, `true`, `40`, `""`},
			{``, ``, `> 1000`, `false`, `0`, `"check_the_price"`},
			{``, `>= 10`, ``, `true`, `50`, `""`},
			{``, ``, ``, `true`, `90`, `""`},
		},
	})
	f.namesRule("above the product's minimum and below the rule's", bill(f.accountant, "sent", guarded, 1, 85), key, below)
	f.must("a price for ten", bill(f.accountant, "sent", guarded, 10, 60), http.StatusCreated)
	f.namesRule("a price with a digit too many", bill(f.accountant, "sent", guarded, 1, 8500), key, ": check the price. Save it as a draft for a supervisor to issue")
	f.namesRule("a price the rule does not allow for one", bill(f.accountant, "sent", free, 1, 500), key, "Drawings go in pairs. Save it as a draft for a supervisor to issue")
	f.namesRule("a minimum the product does not have", bill(f.accountant, "sent", free, 2, 30), key, below)
	draft := f.must("a draft of it", bill(f.accountant, "draft", free, 2, 30), http.StatusCreated).data["id"]
	f.must("a supervisor issues the draft", f.issue(f.as("supervisor"), draft), http.StatusOK)

	poster := f.product("Poster", map[string]any{"min_price": 1.1, "tax_category": "exempt"})
	f.put(key, rule{
		reads: []string{"final_price"}, answers: []string{"allowed", "reason"},
		rows: [][]string{{`< min_price`, `false`, `"Not under the minimum"`}, {``, `true`, `""`}},
	})
	f.namesRule("three a cent under the minimum", bill(f.accountant, "sent", poster, 3, 1.09), key, "Not under the minimum")
	f.must("three at the minimum", bill(f.accountant, "sent", poster, 3, 1.1), http.StatusCreated)

	f.turnOff(key)
	f.must("above the product's minimum, after the rule", bill(f.accountant, "sent", guarded, 1, 85), http.StatusCreated)
	f.must("a product without a minimum, after the rule", bill(f.accountant, "sent", free, 1, 1), http.StatusCreated)
}

func (f financeFlow) discountRule() {
	const key = "sales.discount_approval"
	item := f.product("Training", map[string]any{"tax_category": "exempt"})
	customer, seller := f.client(nil), f.as("sales_rep")
	bill := func(who *flowCompany, status string, quantity, percent float64) answer {
		f.t.Helper()
		line := piece(item, quantity, 100)
		line["discount"], line["discount_type"] = percent, "percent"
		return f.invoice(who, status, customer, line, nil)
	}
	f.must("nobody asks about a discount", bill(f.accountant, "sent", 2, 40), http.StatusCreated)

	f.put(key, rule{
		reads:   []string{"role", "discount_pct", "sale_total", "role_limit_pct"},
		answers: []string{"requires_manager", "auto_approve", "rejection_reason"},
		rows: [][]string{
			{`"sales_rep"`, `<= 30`, `> 150`, ``, `false`, `true`, `""`},
			{``, `<= 10`, ``, `>= 25`, `false`, `true`, `""`},
			{``, `<= 5`, ``, ``, `false`, `true`, `""`},
			{``, ``, ``, ``, `true`, `false`, `"Ask Mona about a discount like this."`},
		},
	})
	f.must("past the seller's own limit of 15%, and the rule approves it", bill(seller, "sent", 2, 20), http.StatusCreated)
	f.namesRule("past what it approves", bill(seller, "sent", 2, 40), key, "covers 40%, and yours is 15%: Ask Mona about a discount like this. Save it as a draft")
	f.namesRule("within the limit, and the rule holds it on a small sale", bill(seller, "sent", 1, 10), key, "This invoice needs a manager: Ask Mona about a discount like this. Save it as a draft")
	f.must("a discount anybody may give", bill(f.accountant, "sent", 2, 5), http.StatusCreated)
	f.namesRule("one the accountant may not", bill(f.accountant, "sent", 2, 10), key, "This invoice needs a manager or administrator whose discount limit covers 10%, and yours is 0%: Ask Mona")
	f.must("one anybody may give whose limit is 25%", bill(f.as("supervisor"), "sent", 2, 10), http.StatusCreated)
	draft := f.must("a draft of it", bill(f.accountant, "draft", 2, 20), http.StatusCreated).data["id"]
	f.namesRule("a supervisor's limit covers it, but the rule wants a manager", f.issue(f.as("supervisor"), draft), key, "This invoice needs a manager: Ask Mona about a discount like this.")
	f.must("a manager issues the draft", f.issue(f.as("manager"), draft), http.StatusOK)
	f.namesRule("a manager's own", bill(f.as("manager"), "sent", 2, 20), key, "This invoice needs another manager: Ask Mona about a discount like this. Save it as a draft for them to issue")
	f.must("an administrator's own", bill(f.as("company_admin"), "sent", 2, 20), http.StatusCreated)

	// A table begun from the platform's says so of every discount, and means
	// those over the person's limit.
	const over = "This discount is above your limit. A manager or supervisor must approve it."
	f.put(key, rule{
		reads: []string{"discount_pct"}, answers: []string{"requires_manager", "auto_approve", "rejection_reason"},
		rows: [][]string{{``, `true`, `false`, `"` + over + `"`}},
	})
	f.must("within the seller's limit", bill(seller, "sent", 2, 10), http.StatusCreated)
	f.namesRule("over it", bill(seller, "sent", 2, 20), key, "covers 20%, and yours is 15%: "+over)

	f.turnOff(key)
	f.must("nobody asks after the rule", bill(f.accountant, "sent", 2, 40), http.StatusCreated)
}

// booked is something that may need an approval: how the accountant books it,
// and its status once it is booked, while it waits and when it is sent back.
type booked struct {
	kind, entity         string
	book                 func(amount float64) string
	done, waits, refused string
	// touch changes it while it waits, and locked is what that answers.
	touch  map[string]any
	locked string
}

func (f financeFlow) approvals() {
	// Money paid ahead to a supplier pays their next bill, so each has its own.
	supplier := func() any {
		f.t.Helper()
		return f.must("a supplier", f.create(f.first, "Vendor", map[string]any{"name": "Press " + uuid.NewString()[:8]}), http.StatusCreated).data["id"]
	}
	bank := f.accounts["1010"]
	everything := []booked{
		{
			kind: "supplier_bill", entity: "Invoice", done: "sent", waits: "draft", refused: "draft",
			touch:  map[string]any{"items": []any{map[string]any{"description": "Leaflets", "quantity": 1, "unit_price": 9000, "tax_rate": 0}}},
			locked: "This bill is waiting for approval.",
			book: func(amount float64) string {
				return fmt.Sprint(f.must("a supplier bill", f.accountant.create(f.first, "Invoice", map[string]any{
					"invoice_type": "purchase", "status": "sent", "supplier_id": supplier(),
					"items": []any{map[string]any{"description": "Leaflets", "quantity": 1, "unit_price": amount, "tax_rate": 0}},
				}), http.StatusCreated).data["id"])
			},
		},
		{
			kind: "journal_entry", entity: "JournalEntry", done: "posted", waits: "pending", refused: "draft",
			touch: map[string]any{"description": "Changed"}, locked: "This journal is waiting for approval.",
			book: func(amount float64) string {
				id := f.must("a journal", f.accountant.create(f.first, "JournalEntry", map[string]any{
					"journal_date": time.Now().UTC().Format(time.DateOnly), "description": "Rent accrual", "status": "draft",
					"entries": []any{
						map[string]any{"account_id": f.accounts["6100"], "debit": amount, "credit": 0},
						map[string]any{"account_id": f.accounts["2100"], "debit": 0, "credit": amount},
					},
				}), http.StatusCreated).data["id"]
				f.must("post the journal", f.accountant.do(f.first, "postJournal", map[string]any{"journal_id": id}), http.StatusOK)
				return fmt.Sprint(id)
			},
		},
		{
			kind: "supplier_payment", entity: "Payment", done: "completed", waits: "pending", refused: "cancelled",
			touch: map[string]any{"status": "completed"}, locked: "This payment is waiting for approval.",
			book: func(amount float64) string {
				return fmt.Sprint(f.must("a payment to a supplier", f.accountant.create(f.first, "Payment", map[string]any{
					"payment_type": "disbursement", "supplier_id": supplier(), "amount": amount, "payment_method": "bank_transfer",
					"payment_account_id": bank, "status": "completed", "paid_at": time.Now().UTC().Format(time.RFC3339),
				}), http.StatusCreated).data["id"])
			},
		},
		{
			kind: "customer_refund", entity: "Payment", done: "completed", waits: "pending", refused: "cancelled",
			book: func(amount float64) string {
				customer := f.client(nil)
				f.must("money the customer paid ahead", f.accountant.create(f.first, "Payment", map[string]any{
					"payment_type": "receipt", "customer_id": customer, "amount": amount, "payment_method": "bank_transfer",
					"payment_account_id": bank, "status": "completed", "paid_at": time.Now().UTC().Format(time.RFC3339),
				}), http.StatusCreated)
				return fmt.Sprint(f.must("give it back", f.accountant.do(f.first, "refundCredit", map[string]any{
					"side": "customer", "party_id": customer, "amount": amount, "payment_account_id": bank, "idempotency_key": uuid.NewString(),
				}), http.StatusOK).data["payment_id"])
			},
		},
	}
	unasked := func(when string) {
		f.t.Helper()
		for _, of := range everything {
			if got := f.read(of.entity, of.book(5000))["status"]; got != of.done {
				f.t.Errorf("%s, a %s is %v", when, of.kind, got)
			}
		}
	}
	unasked("without a chain or a rule")

	f.t.Run("by an approval chain", func(t *testing.T) {
		f := f.in(t)
		var chains []any
		for _, of := range everything {
			chains = append(chains, f.must("a chain", f.create(f.first, "ApprovalChain", map[string]any{
				"name": "Chain " + of.kind, "record_type": of.kind, "min_amount": 1000, "is_active": true,
				"stages": []any{map[string]any{"name": "Approval", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1}},
			}), http.StatusCreated).data["id"])
		}
		for _, of := range everything {
			f.approved(of)
		}
		for _, chain := range chains {
			f.must("retire the chain", f.edit(f.first, "ApprovalChain", chain, map[string]any{"is_active": false}), http.StatusOK)
		}
	})
	f.t.Run("by the company's rule", func(t *testing.T) {
		f := f.in(t)
		const key = "approval.route"
		answers := []string{"auto_approve", "primary_approver_role"}
		asked := rule{reads: []string{"entity_type", "amount"}, answers: answers}
		for _, of := range everything {
			asked.rows = append(asked.rows, []string{`"` + of.kind + `"`, `>= 1000`, `false`, `"supervisor"`}, []string{`"` + of.kind + `"`, ``, `true`, `""`})
		}
		asked.rows = append(asked.rows, []string{``, ``, `false`, `"company_admin"`})
		f.put(key, asked)
		for _, of := range everything {
			f.approved(of)
		}
		f.put(key, rule{reads: []string{"entity_type"}, answers: answers, rows: [][]string{
			{`"purchase_order"`, `false`, `"supervisor"`},
			{``, `false`, `"company_admin"`},
		}})
		unasked("under a rule that does not name it")
		f.turnOff(key)
		unasked("after the rule")
	})
}

// approved takes a kind of record through everything that can happen to a
// request for its approval. It is the same whether a chain or the company's
// approval.route rule sent it to the supervisor.
func (f financeFlow) approved(of booked) {
	f.t.Helper()
	supervisor := f.as("supervisor")
	status := func(id string) any { return f.read(of.entity, id)["status"] }
	want := func(what, id, want string) {
		f.t.Helper()
		if got := status(id); got != want {
			f.t.Fatalf("%s: the %s is %v, want %s", what, of.kind, got, want)
		}
	}
	if got := status(of.book(500)); got != of.done {
		f.t.Fatalf("a small %s is %v", of.kind, got)
	}

	// ask books a large one and returns it with its request.
	ask := func() (id, request string) {
		f.t.Helper()
		id = of.book(5000)
		want("waiting", id, of.waits)
		shown := func(who *flowCompany, decides bool) {
			f.t.Helper()
			items, _ := f.must("what waits for approval", who.do(f.first, "getPendingApprovals", map[string]any{
				"record_type": of.kind, "record_ids": []string{id},
			}), http.StatusOK).data["items"].([]any)
			if len(items) != 1 {
				f.t.Fatalf("a waiting %s is shown as %v", of.kind, items)
			}
			item, _ := items[0].(map[string]any)
			if request = fmt.Sprint(item["approval_id"]); item["record_id"] != id || item["can_decide"] != decides || item["requested_by_me"] == decides {
				f.t.Fatalf("a waiting %s is shown as %v", of.kind, item)
			}
		}
		shown(f.accountant, false)
		shown(supervisor, true)
		if n := f.count(`approval_workflows WHERE id = $1 AND entity_type = $2 AND status = 'pending'
			AND jsonb_array_length(chain->'stages') = 1 AND chain#>>'{stages,0,approver,role}' = 'supervisor'`, request, of.kind); n != 1 {
			f.t.Fatalf("the request of a %s does not go to the supervisor", of.kind)
		}
		return id, request
	}
	// mine is what became of the accountant's own request.
	mine := func(request, want string) {
		f.t.Helper()
		listed := f.must("the accountant's requests", f.accountant.do(f.first, "getMyApprovalRequests", map[string]any{
			"record_type": of.kind, "status": want,
		}), http.StatusOK)
		if !strings.Contains(listed.body, request) {
			f.t.Fatalf("the %s request of a %s is not among the accountant's: %s", want, of.kind, listed.body)
		}
	}
	decide := func(who *flowCompany, request, decision, reason string) answer {
		f.t.Helper()
		return who.do(f.first, "decideApprovalRequest", map[string]any{"approval_id": request, "decision": decision, "reason": reason})
	}

	id, request := ask()
	mine(request, "pending")
	if of.touch != nil {
		f.says("changed while it waits", f.accountant.edit(f.first, of.entity, id, of.touch), of.locked)
	}
	if got := decide(f.accountant, request, "approved", ""); got.status < 400 {
		f.t.Fatalf("whoever booked the %s approved it: %s", of.kind, got.body)
	}
	want("nobody decided", id, of.waits)
	f.must("approve", decide(supervisor, request, "approved", ""), http.StatusOK)
	want("approved", id, of.done)
	mine(request, "approved")

	id, request = ask()
	f.says("a rejection without a reason", decide(supervisor, request, "rejected", ""), "enter the reason for rejecting this request")
	f.must("reject", decide(supervisor, request, "rejected", "We have this already"), http.StatusOK)
	want("rejected", id, of.refused)
	mine(request, "rejected")

	id, request = ask()
	f.must("cancel", decide(f.flowCompany, request, "cancelled", "Entered twice"), http.StatusOK)
	want("cancelled", id, of.refused)
	mine(request, "cancelled")
}
