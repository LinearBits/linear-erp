//go:build integration

package http_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOnlineOrderPageOpensOnlyWhenItCanWork(t *testing.T) {
	r := newRestaurant(t)
	r.exec(`DELETE FROM online_order_pages WHERE tenant_id = $1`, r.tenantID)
	if got := r.do("getOnlineOrderPage", nil); got["open"] != false || got["link"] != "" || got["table_service"] != true {
		t.Fatalf("a new company's page = %v", got)
	}
	refused := func(change map[string]any, want string) {
		t.Helper()
		body := map[string]any{}
		for key, value := range r.page {
			body[key] = value
		}
		for key, value := range change {
			body[key] = value
		}
		if _, err := r.ask(r.till.scoped, "saveOnlineOrderPage", body); err == nil || !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), want) {
			t.Errorf("%v saved: %v, want a refusal that says %q", change, err, want)
		}
	}
	refused(map[string]any{"takeaway": false, "delivery": false}, "collection, delivery")
	refused(map[string]any{"hours": []any{}}, "opening hours")
	refused(map[string]any{"category_ids": []string{}}, "on the menu")
	refused(map[string]any{"category_ids": []string{}, "product_ids": []string{uuid.NewString()}}, "on the menu")
	refused(map[string]any{"delivery_product_id": uuid.NewString()}, "no longer exists")
	refused(map[string]any{"warehouse_id": uuid.NewString()}, "no longer exists")
	refused(map[string]any{"min_order": -1}, "zero or more")
	r.flags["pos_hospitality_mode"] = false
	refused(nil, "Hospitality & KDS mode")
	r.save(map[string]any{"open": false})
	r.flags["pos_hospitality_mode"] = true

	link := r.save(map[string]any{"open": true})["link"].(string)
	show := func(link string) (int, string) {
		code, _, raw := r.visit("10.0.0.9", http.MethodGet, "/order-pages/"+link, nil)
		return code, raw
	}
	code, page := show(link)
	if code != http.StatusOK || !strings.Contains(page, "Ring the bell.") || !strings.Contains(page, `"delivery_fee":15`) {
		t.Fatalf("page: %d %s", code, page)
	}
	for _, private := range []string{r.tenantID, r.companyID, "cost", "warehouse", "stock"} {
		if strings.Contains(page, private) {
			t.Errorf("the page shows %q: %s", private, page)
		}
	}
	// Whatever is wrong with a link, a visitor is told the same.
	_, unknown := show(strings.Repeat("x", 16))
	same := func(what, link string) {
		t.Helper()
		if code, raw := show(link); code != http.StatusNotFound || raw != unknown {
			t.Errorf("%s: %d %s", what, code, raw)
		}
	}
	r.save(map[string]any{"open": false})
	same("a closed page", link)
	r.save(map[string]any{"open": true})
	r.flags["pos_hospitality_mode"] = false
	same("table service is off", link)
	r.flags["pos_hospitality_mode"] = true
	r.posOff = true
	same("the point of sale is off", link)
	r.posOff = false
	r.exec(`UPDATE tenants SET is_active = false WHERE id = $1`, r.tenantID)
	same("a suspended workspace", link)
	r.exec(`UPDATE tenants SET is_active = true WHERE id = $1`, r.tenantID)
	fresh := r.do("replaceOnlineOrderLink", nil)["link"].(string)
	same("a replaced link", link)
	if code, raw := show(fresh); code != http.StatusOK {
		t.Fatalf("the new link: %d %s", code, raw)
	}
	// A role held to one branch does not change the company's page.
	for _, name := range []string{"getOnlineOrderPage", "saveOnlineOrderPage", "replaceOnlineOrderLink"} {
		if _, err := r.ask(r.heldTo(testutil.SaleFixtureWarehouseID), name, r.pageFor(name)); !apperr.IsForbidden(err) {
			t.Errorf("%s for one branch = %v, want refused", name, err)
		}
	}
}

func (r *restaurant) pageFor(name string) any {
	if name == "saveOnlineOrderPage" {
		return r.page
	}
	return nil
}

func TestOnlineOrderMenuLeavesOutWhatNeedsTheTill(t *testing.T) {
	r := newRestaurant(t)
	r.exec(`UPDATE products SET category_id = $2 WHERE id = $1`, r.delivery, r.starters)
	r.save(map[string]any{"delivery_product_id": ""})
	hidden := map[string]string{}
	for name, change := range map[string]string{
		"Wine":     `requires_age_verification = true`,
		"Phone":    `track_serial_numbers = true`,
		"Vaccine":  `track_batches = true`,
		"Cheese":   `unit_of_measure = 'KG'`,
		"Voucher":  `product_type = 'gift_card'`,
		"Free":     `price = 0`,
		"Old":      `is_active = false`,
		"Archived": `archived = true`,
	} {
		hidden[name] = r.till.product(t, name, 10)
		r.exec(`UPDATE products SET category_id = $2, `+change+` WHERE id = $1`, hidden[name], r.mains)
	}
	other := r.till.product(t, "Not on the menu", 10)
	tea := r.till.product(t, "Tea", 10)
	r.exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, price, pricing_mode) VALUES ($1, $2, $3, $4, 'Small', $5, 8, 'fixed'), ($6, $2, $3, $4, 'Pot', $7, 25, 'fixed')`,
		"small-"+tea, r.tenantID, r.companyID, tea, "S-"+tea[:8], "pot-"+tea, "P-"+tea[:8])
	r.save(map[string]any{"product_ids": []string{tea}, "sold_out_ids": []string{r.soup}})

	_, page, _ := r.visit("10.0.0.1", http.MethodGet, "/order-pages/"+r.link, nil)
	items := map[string]map[string]any{}
	for _, item := range page["items"].([]any) {
		row := item.(map[string]any)
		items[row["id"].(string)] = row
	}
	if len(items) != 4 || items[r.soup]["sold_out"] != true || items[tea]["price"] != 8.0 || len(items[tea]["variants"].([]any)) != 2 || items[r.burger]["price"] != 100.0 {
		t.Fatalf("menu: %v", items)
	}
	if got := page["categories"].([]any); len(got) != 3 || !strings.HasPrefix(got[0].(map[string]any)["name"].(string), "Starters") || got[2].(map[string]any)["name"] != "Other" {
		t.Fatalf("categories: %v", got)
	}

	refused := func(want string, l map[string]any) {
		t.Helper()
		code, _, raw := r.visit("10.0.0.1", http.MethodPost, "/order-pages/"+r.link+"/quote", map[string]any{"order_type": "takeaway", "lines": []any{l}})
		if code != http.StatusUnprocessableEntity || !strings.Contains(raw, want) {
			t.Errorf("%v: %d %s, want %q", l, code, raw, want)
		}
	}
	for name, id := range hidden {
		if items[id] != nil {
			t.Errorf("%s is on the menu", name)
		}
		refused("no longer on the menu", dish(id, 1))
	}
	refused("no longer on the menu", dish(other, 1))
	refused("sold out", dish(r.soup, 1))
	refused("Choose which", dish(tea, 1))
	refused("Choose at least 1 of Size", dish(r.burger, 1))
	refused("Choose at most 1 of Size", dish(r.burger, 1, r.regular, r.large))
	refused("no longer on the menu", dish(r.burger, 1, r.regular, uuid.NewString()))
	refused("Reload the page", dish(r.burger, 1, r.regular, r.cheese, r.cheese))
	refused("no longer on the menu", map[string]any{"product_id": tea, "variant_id": "small-" + tea, "quantity": 1, "option_ids": []string{r.cheese}})
	refused("1 to 50", dish(r.burger, 0, r.regular))
	refused("1 to 50", dish(r.burger, 51, r.regular))

	// Sold out is for today: the day after, it is back without anybody's help.
	r.now = r.now.Add(30 * time.Hour)
	if code, _, raw := r.visit("10.0.0.3", http.MethodPost, "/order-pages/"+r.link+"/quote", map[string]any{"order_type": "takeaway", "lines": []any{dish(r.soup, 1)}}); code != http.StatusOK {
		t.Fatalf("the soup the day after: %d %s", code, raw)
	}
}

// What the guest is shown is what checkout charges, and nothing the browser
// says about money changes it.
func TestOnlineOrderCostsWhatTheTillCharges(t *testing.T) {
	r := newRestaurant(t)
	seedSaleJournalChart(r.ctx, t, r.db, r.tenantID, r.companyID, []saleJournalAccount{
		{"2200", "Sales Tax Payable", "liability", "sales_tax_payable"},
		{"4110", "Service Charge Income", "revenue", "service_charge_revenue"},
	})
	r.till.salesTax(t, 14)
	r.till.posSetting(t, r.companyID, "service_charge_pct", "12")
	r.till.posSetting(t, r.companyID, "service_charge_delivery", "true")
	lines := []map[string]any{dish(r.burger, 2, r.large, r.cheese), dish(r.soup, 1)}

	collect, bring := r.quote("takeaway", lines...), r.quote("delivery", lines...)
	// 2 x (100 + 30 + 10) + 40 = 320, and 14% tax.
	if collect["subtotal"] != 320.0 || collect["service_charge"] != 0.0 || collect["tax"] != 44.8 || collect["total"] != 364.8 {
		t.Fatalf("collection = %v", collect)
	}
	// The fee of 15 is goods like any other: charged for service and taxed.
	if bring["subtotal"] != 335.0 || bring["service_charge"] != 40.2 || bring["total"] != 427.73 {
		t.Fatalf("delivery = %v", bring)
	}
	for _, kind := range []string{"takeaway", "delivery"} {
		order := r.place(r.basket(kind, lines...))
		r.accept(order)
		sale, err := r.sell(r.sale(order))
		if err != nil {
			t.Fatalf("%s at the till: %v", kind, err)
		}
		if paid, asked := r.text(`SELECT total::float8::text FROM sales WHERE id = $1`, sale), r.text(`SELECT total::float8::text FROM online_orders WHERE id = $1`, order.id); paid != asked {
			t.Fatalf("%s: paid %s, the guest was shown %s", kind, paid, asked)
		}
	}

	// A lower total, or a price on a line, is not what the shop is asked for.
	cheap := r.basket("takeaway", lines...)
	cheap["total"] = 1
	if code, _, raw := r.send("10.2.0.1", cheap); code != http.StatusConflict || !strings.Contains(raw, "price_changed") {
		t.Fatalf("a made-up total: %d %s", code, raw)
	}
	priced := r.basket("takeaway", dish(r.soup, 1))
	priced["lines"].([]map[string]any)[0]["unit"] = 0.01
	if code, _, raw := r.send("10.2.0.1", priced); code == http.StatusOK {
		if got := r.text(`SELECT total::float8::text FROM online_orders WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT 1`, r.tenantID); got != "45.6" {
			t.Fatalf("a price on a line changed the total to %s: %s", got, raw)
		}
	}
	// The price goes up between looking and sending: the guest is asked again.
	stale := r.basket("takeaway", dish(r.soup, 1))
	r.exec(`UPDATE products SET price = 50 WHERE id = $1`, r.soup)
	if code, _, raw := r.send("10.2.0.1", stale); code != http.StatusConflict || !strings.Contains(raw, `"total":57`) {
		t.Fatalf("an old price: %d %s", code, raw)
	}
	r.save(map[string]any{"min_order": 60})
	if short := r.quote("delivery", dish(r.soup, 1)); short["missing"] != 10.0 {
		t.Fatalf("the fee counted towards the smallest order: %v", short)
	}
	if code, _, raw := r.send("10.2.0.1", r.basket("delivery", dish(r.soup, 1))); code != http.StatusUnprocessableEntity || !strings.Contains(raw, "10.00") {
		t.Fatalf("a small order: %d %s", code, raw)
	}
}

func TestOnlineOrderIsTakenOnceAndWithinLimits(t *testing.T) {
	r := newRestaurant(t)
	body := r.basket("delivery", dish(r.soup, 2))
	var wg sync.WaitGroup
	answers := make([]map[string]any, 4)
	for i := range answers {
		wg.Go(func() { _, answers[i], _ = r.send(fmt.Sprintf("10.3.0.%d", i+1), body) })
	}
	wg.Wait()
	for _, a := range answers {
		if a["number"] == nil || a["number"] != answers[0]["number"] || a["token"] != answers[0]["token"] {
			t.Fatalf("one request made different orders: %v", answers)
		}
	}
	if n := r.text(`SELECT count(*)::text FROM online_orders WHERE tenant_id = $1`, r.tenantID); n != "1" {
		t.Fatalf("%s orders, want 1", n)
	}
	// Who does not know the phone number gets nothing out of a request id.
	stolen := map[string]any{}
	for key, value := range body {
		stolen[key] = value
	}
	stolen["phone"] = "0111 222 333"
	if code, _, raw := r.send("10.3.0.9", stolen); code != http.StatusUnprocessableEntity || strings.Contains(raw, "token") {
		t.Fatalf("another guest's request: %d %s", code, raw)
	}

	for what, change := range map[string]map[string]any{
		"no name":        {"name": " "},
		"no phone":       {"phone": "call me"},
		"no address":     {"address": ""},
		"a long note":    {"note": strings.Repeat("x", 301)},
		"a hidden field": {"website": "http://spam.example.com"},
		"a short id":     {"request_id": "1"},
		"dine in":        {"order_type": "dine_in"},
		"a past time":    {"wanted_at": r.now.Add(-time.Hour).Format(time.RFC3339)},
		"an odd time":    {"wanted_at": r.now.Truncate(15 * time.Minute).Add(2*time.Hour + time.Minute).Format(time.RFC3339)},
		"next week":      {"wanted_at": r.now.Truncate(15 * time.Minute).Add(7 * 24 * time.Hour).Format(time.RFC3339)},
		"empty basket":   {"lines": []any{}},
	} {
		bad := r.basket("delivery", dish(r.soup, 1))
		for key, value := range change {
			bad[key] = value
		}
		r.guests++
		if code, _, raw := r.send(fmt.Sprintf("10.3.1.%d", r.guests), bad); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", what, code, raw)
		}
	}
	later := r.basket("takeaway", dish(r.soup, 1))
	later["wanted_at"] = r.now.Truncate(15 * time.Minute).Add(2 * time.Hour).Format(time.RFC3339)
	r.place(later)

	// Three orders under way for one phone, however it is written.
	for i := range 4 {
		again := r.basket("takeaway", dish(r.soup, 1))
		again["phone"] = []string{"0100-555-777", "0100 555 777", "(0100) 555777", "0100555777"}[i]
		r.guests++
		code, _, raw := r.send(fmt.Sprintf("10.3.2.%d", r.guests), again)
		if (i < 3) != (code == http.StatusOK) || (i == 3 && code != http.StatusConflict) {
			t.Fatalf("order %d of one phone: %d %s", i+1, code, raw)
		}
	}
	// Sixty orders in an hour are all a page takes.
	r.exec(`INSERT INTO online_orders (tenant_id, company_id, order_number, secret_hash, request_hash, order_type, phone, lines)
		SELECT $1, $2, 'SEED-' || n, md5(n::text) || md5('a' || n), md5('b' || n) || md5('c' || n), 'takeaway', 'x' || n, '[]' FROM generate_series(1, 60) n`, r.tenantID, r.companyID)
	if code, _, raw := r.send("10.3.3.1", r.basket("takeaway", dish(r.soup, 1))); code != http.StatusConflict {
		t.Fatalf("the 61st order in an hour: %d %s", code, raw)
	}
	r.exec(`DELETE FROM online_orders WHERE tenant_id = $1 AND order_number LIKE 'SEED-%'`, r.tenantID)
	// And one address gets no further than its twenty.
	last := 0
	for range 21 {
		last, _, _ = r.send("10.3.4.1", map[string]any{})
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("the 21st request of one address: %d", last)
	}
}

func TestOnlineOrderHoursAreTheCompanysOwn(t *testing.T) {
	r := newRestaurant(t)
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	was := r.text(`SELECT COALESCE(timezone, '') FROM companies WHERE id = $1`, r.companyID)
	r.exec(`UPDATE companies SET timezone = 'Asia/Tokyo' WHERE id = $1`, r.companyID)
	t.Cleanup(func() { r.exec(`UPDATE companies SET timezone = NULLIF($2, '') WHERE id = $1`, r.companyID, was) })
	// A Monday in Tokyo, open 11:00 to 14:00; it is Sunday evening in London.
	r.now = time.Date(2027, 3, 1, 8, 0, 0, 0, loc).UTC()
	r.save(map[string]any{"hours": []any{map[string]any{"day": 1, "from": "11:00", "to": "14:00"}}, "prep_minutes": 40})
	_, page, raw := r.visit("10.0.0.1", http.MethodGet, "/order-pages/"+r.link, nil)
	times := page["times"].([]any)
	if page["open_now"] != false || len(times) != 13 || times[0] != "2027-03-01T11:00:00+09:00" || times[12] != "2027-03-01T14:00:00+09:00" {
		t.Fatalf("at 8:00: %s", raw)
	}
	if code, _, raw := r.send("10.4.0.1", r.basket("takeaway", dish(r.soup, 1))); code != http.StatusUnprocessableEntity || !strings.Contains(raw, "closed right now") {
		t.Fatalf("as soon as possible at 8:00: %d %s", code, raw)
	}
	r.now = time.Date(2027, 3, 1, 12, 10, 0, 0, loc).UTC()
	_, page, raw = r.visit("10.0.0.1", http.MethodGet, "/order-pages/"+r.link, nil)
	if times = page["times"].([]any); page["open_now"] != true || times[0] != "2027-03-01T13:00:00+09:00" {
		t.Fatalf("at 12:10 with 40 minutes to prepare: %s", raw)
	}
	order := r.basket("takeaway", dish(r.soup, 1))
	order["wanted_at"] = times[0]
	sent := r.place(order)
	body := r.at(sent)
	body["minutes"] = 0
	r.do("acceptOnlineOrder", body)
	if got := r.guest(sent.token); got["ready_at"] != times[0] || got["wanted_at"] != times[0] {
		t.Fatalf("an order for 13:00 = %v", got)
	}
	if notes := r.text(`SELECT notes FROM pos_kitchen_tickets k JOIN online_orders o ON o.kitchen_ticket_id = k.id WHERE o.id = $1`, sent.id); !strings.Contains(notes, "Ready by 13:00") {
		t.Fatalf("the kitchen reads %q", notes)
	}
}

func TestOnlineOrderIsAcceptedOnceAndFollowed(t *testing.T) {
	r := newRestaurant(t)
	order := r.place(r.basket("delivery", dish(r.burger, 2, r.regular, r.bacon)))
	if got := r.guest(order.token); got["status"] != "new" || got["number"] != order.number || got["token"] != nil {
		t.Fatalf("the guest sees %v", got)
	}
	list := r.do("listOnlineOrders", map[string]any{"register_id": r.till.register})
	if rows := list["orders"].([]any); list["open"] != true || len(rows) != 1 || rows[0].(map[string]any)["phone"] == "" {
		t.Fatalf("the till sees %v", list)
	}

	second, secondSession := r.secondTill(testutil.SaleFixtureWarehouseID)
	bodies := []map[string]any{r.at(order), r.at(order)}
	bodies[0]["minutes"] = 25
	bodies[1]["register_id"], bodies[1]["session_id"], bodies[1]["minutes"] = second, secondSession, 40
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range bodies {
		wg.Go(func() { _, errs[i] = r.ask(r.till.scoped, "acceptOnlineOrder", bodies[i]) })
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("two tills accepted at once: %v, %v", errs[0], errs[1])
	}
	for _, err := range errs {
		if err != nil && !strings.Contains(err.Error(), "already dealt with") {
			t.Fatalf("the second till was told %v", err)
		}
	}
	ticket := func(column string) string {
		return r.text(`SELECT string_agg(`+column+`::text, '|') FROM pos_kitchen_tickets WHERE tenant_id = $1 AND table_label = $2`, r.tenantID, "Online "+order.number)
	}
	if ticket("order_type") != "delivery" || !strings.Contains(ticket("notes"), "Third floor") {
		t.Fatalf("kitchen tickets: %s, %s", ticket("order_type"), ticket("notes"))
	}
	if items := r.text(`SELECT string_agg(i.product_name || ' x' || i.quantity::float8 || ' ' || (i.modifiers->0->>'name'), '|') FROM pos_kitchen_ticket_items i
		JOIN online_orders o ON o.kitchen_ticket_id = i.ticket_id WHERE o.id = $1`, order.id); items != "Burger x2 Bacon" {
		t.Fatalf("the kitchen makes %q, want the burgers without the delivery fee", items)
	}
	if got := r.guest(order.token); got["status"] != "accepted" || got["ready_at"] == nil {
		t.Fatalf("the guest sees %v", got)
	}
	cancel := func(o placed) int {
		code, _, _ := r.visit("10.0.0.7", http.MethodPost, "/order-visits/cancel", map[string]any{"token": o.token})
		return code
	}
	if code := cancel(order); code != http.StatusConflict {
		t.Fatalf("cancelled an order in the kitchen: %d", code)
	}
	r.do("markOnlineOrderReady", r.at(order))
	if got := r.guest(order.token); got["status"] != "ready" {
		t.Fatalf("the guest sees %v", got)
	}
	// Nobody came for it: it leaves the till and the kitchen.
	gone := r.at(order)
	gone["reason"] = "Not collected"
	r.do("declineOnlineOrder", gone)
	if got := r.guest(order.token); got["status"] != "declined" || got["reason"] != "Not collected" || ticket("status") != "cancelled" {
		t.Fatalf("declined: %v, ticket %s", got, ticket("status"))
	}

	changed := r.place(r.basket("takeaway", dish(r.soup, 1)))
	if cancel(changed) != http.StatusOK || cancel(changed) != http.StatusOK || r.status(changed) != "cancelled" {
		t.Fatalf("a guest changed their mind: %s", r.status(changed))
	}
	if _, err := r.ask(r.till.scoped, "acceptOnlineOrder", r.at(changed)); err == nil {
		t.Fatal("a cancelled order was accepted")
	}
	for _, token := range []string{"", "x", strings.Repeat("A", 43), order.token + "A"} {
		if code, _, raw := r.visit("10.0.0.8", http.MethodPost, "/order-visits/view", map[string]any{"token": token}); code != http.StatusNotFound {
			t.Errorf("token %q: %d %s", token, code, raw)
		}
	}
}

func TestOnlineOrderStaysInItsCompanyAndBranch(t *testing.T) {
	r := newRestaurant(t)
	elsewhere := r.branch("Second branch")
	far, farSession := r.secondTill(elsewhere)
	r.save(map[string]any{"warehouse_id": testutil.SaleFixtureWarehouseID})
	order := r.place(r.basket("takeaway", dish(r.soup, 1)))

	atFar := map[string]any{"register_id": far, "order_id": order.id, "session_id": farSession, "minutes": 5}
	if rows := r.do("listOnlineOrders", map[string]any{"register_id": far})["orders"].([]any); len(rows) != 0 {
		t.Fatalf("another branch sees %v", rows)
	}
	if _, err := r.ask(r.till.scoped, "acceptOnlineOrder", atFar); !apperr.IsNotFound(err) {
		t.Fatalf("another branch accepted it: %v", err)
	}
	// Somebody who works in the other branch cannot use this one's till for it.
	if _, err := r.ask(r.heldTo(elsewhere), "listOnlineOrders", map[string]any{"register_id": r.till.register}); !apperr.IsForbidden(err) && !apperr.IsNotFound(err) {
		t.Fatalf("a role held to another branch: %v", err)
	}
	if _, err := r.ask(r.heldTo(testutil.SaleFixtureWarehouseID), "listOnlineOrders", map[string]any{"register_id": r.till.register}); err != nil {
		t.Fatalf("a role held to this branch: %v", err)
	}
	r.accept(order)
	wrong := r.sale(order)
	wrong.RegisterID, wrong.SessionID, wrong.WarehouseID = far, farSession, elsewhere
	if _, err := r.sell(wrong); err == nil || !strings.Contains(err.Error(), "another branch") {
		t.Fatalf("paid in another branch: %v", err)
	}

	// Another workspace, with a till of its own.
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(r.ctx, t, r.db, tenantID, companyID, "IT Other", "Other restaurant")
	register, session := uuid.NewString(), uuid.NewString()
	r.exec(`INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Theirs', 'open')`, register, tenantID, companyID)
	r.exec(`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, status, opening_balance) VALUES ($1, $2, $3, $4, 'open', 0)`,
		session, tenantID, companyID, register)
	theirs := tenant.WithScope(r.ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-other", Role: "tenant_admin"})
	list, err := r.ask(theirs, "listOnlineOrders", map[string]any{"register_id": register})
	if err != nil || list["open"] != false || len(list["orders"].([]any)) != 0 {
		t.Fatalf("another workspace sees %v, %v", list, err)
	}
	for _, name := range []string{"acceptOnlineOrder", "markOnlineOrderReady", "declineOnlineOrder"} {
		body := map[string]any{"register_id": register, "session_id": session, "order_id": order.id}
		if name == "declineOnlineOrder" {
			body["reason"] = "no"
		}
		if _, err := r.ask(theirs, name, body); !apperr.IsNotFound(err) {
			t.Errorf("%s of another workspace's order = %v", name, err)
		}
		body["register_id"] = r.till.register
		if _, err := r.ask(theirs, name, body); err == nil {
			t.Errorf("%s at another workspace's till worked", name)
		}
	}
	// Their page cannot offer our products or our branch.
	if _, err := r.ask(theirs, "saveOnlineOrderPage", r.page); err == nil {
		t.Fatal("another workspace's page offers our menu")
	}
	if got := r.status(order); got != "accepted" {
		t.Fatalf("the order is %s", got)
	}
}

func TestOnlineOrderIsPaidOnce(t *testing.T) {
	r := newRestaurant(t)
	order := r.place(r.basket("takeaway", dish(r.soup, 2)))
	if _, err := r.sell(r.sale(order)); err == nil || !strings.Contains(err.Error(), "Accept the online order") {
		t.Fatalf("paid before it was accepted: %v", err)
	}
	r.accept(order)

	// Two tills take the money at the same time.
	second, secondSession := r.secondTill(testutil.SaleFixtureWarehouseID)
	reqs := []salestypes.ProcessSaleRequest{r.sale(order), r.sale(order)}
	reqs[1].RegisterID, reqs[1].SessionID = second, secondSession
	ids, errs := make([]string, 2), make([]error, 2)
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Go(func() { ids[i], errs[i] = r.sell(reqs[i]) })
	}
	wg.Wait()
	winner := 0
	if errs[0] != nil {
		winner = 1
	}
	if errs[winner] != nil || errs[1-winner] == nil || !strings.Contains(errs[1-winner].Error(), "already paid") {
		t.Fatalf("two tills at once: %v, %v", errs[0], errs[1])
	}
	sales := func() string {
		return r.text(`SELECT count(*)::text FROM sales WHERE tenant_id = $1 AND total = 80 AND created_at > now() - interval '5 minutes'
			AND items::text LIKE '%' || $2 || '%'`, r.tenantID, r.soup)
	}
	if got := r.text(`SELECT sale_id FROM online_orders WHERE id = $1`, order.id); got != ids[winner] || sales() != "1" || r.guest(order.token)["status"] != "completed" {
		t.Fatalf("order of sale %s, sold %s times, want %s once", got, sales(), ids[winner])
	}
	// The answer got lost and the till sends the same sale again.
	if again, err := r.sell(reqs[winner]); err != nil || again != ids[winner] || sales() != "1" {
		t.Fatalf("the same sale again = %s, %v", again, err)
	}
	// Declining it now would lie to the guest.
	gone := r.at(order)
	gone["reason"] = "too late"
	if _, err := r.ask(r.till.scoped, "declineOnlineOrder", gone); err == nil {
		t.Fatal("a paid order was declined")
	}

	// A voided sale gives the order back to be paid or called off.
	if _, err := r.till.services.sales.VoidSale(r.till.scoped, salestypes.VoidSaleRequest{SaleID: ids[winner], Reason: "wrong card"}); err != nil {
		t.Fatal(err)
	}
	if got := r.status(order); got != "ready" {
		t.Fatalf("after the void the order is %s", got)
	}
	paid, err := r.sell(r.sale(order))
	if err != nil || r.status(order) != "completed" {
		t.Fatalf("paid again after the void: %v, %s", err, r.status(order))
	}

	// A sale taken offline and sent later is money the guest has given: it is
	// booked, the order keeps the sale it has, and somebody is told.
	at := time.Now().Add(-time.Minute)
	late := r.sale(order)
	late.QueuedAt = &at
	extra, err := r.sell(late)
	if err != nil {
		t.Fatalf("an offline sale of a paid order: %v", err)
	}
	if got := r.text(`SELECT sale_id FROM online_orders WHERE id = $1`, order.id); got != paid {
		t.Fatalf("the order moved from sale %s to %s", paid, got)
	}
	if n := r.text(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1 AND action = 'online_order_sale_not_linked' AND metadata::text LIKE '%' || $2 || '%'`, r.tenantID, extra); n != "1" {
		t.Fatalf("%s notes about the second sale, want 1", n)
	}
	// One that can be linked is.
	offline := r.place(r.basket("takeaway", dish(r.soup, 1)))
	r.accept(offline)
	late = r.sale(offline)
	late.QueuedAt = &at
	if _, err := r.sell(late); err != nil || r.status(offline) != "completed" {
		t.Fatalf("an offline sale of an accepted order: %v, %s", err, r.status(offline))
	}
	// A sale that names an order which does not exist is refused.
	made := r.till.cashSale(40, r.soup)
	made.OnlineOrderID, made.Total = uuid.NewString(), decimal.NewFromInt(40)
	if _, err := r.sell(made); err == nil {
		t.Fatal("a made-up order was paid")
	}
}

func TestOnlineOrdersForgetTheirGuests(t *testing.T) {
	r := newRestaurant(t)
	old, fresh, open := r.basket("delivery", dish(r.soup, 1)), r.basket("delivery", dish(r.soup, 1)), r.basket("delivery", dish(r.soup, 1))
	old["lines"].([]map[string]any)[0]["note"] = "for Nour Private"
	orders := []placed{r.place(old), r.place(fresh), r.place(open)}
	for _, o := range orders {
		r.accept(o)
	}
	for _, o := range orders[:2] {
		if _, err := r.sell(r.sale(o)); err != nil {
			t.Fatal(err)
		}
	}
	r.exec(`UPDATE online_orders SET finished_at = now() - interval '91 days' WHERE id = $1`, orders[0].id)
	if err := online.ForgetGuests(tenant.BypassContext(r.ctx), r.app); err != nil {
		t.Fatal(err)
	}
	about := func(o placed) string {
		return r.text(`SELECT concat_ws('/', o.guest_name, o.phone, o.address, o.note, o.lines::text, k.notes) FROM online_orders o
			LEFT JOIN pos_kitchen_tickets k ON k.id = o.kitchen_ticket_id WHERE o.id = $1`, o.id)
	}
	for _, private := range []string{"Nour", "0100", "Nile", "Third floor"} {
		if got := about(orders[0]); strings.Contains(got, private) {
			t.Errorf("an old order keeps %q: %s", private, got)
		}
		for _, o := range orders[1:] {
			if got := about(o); !strings.Contains(got, private) {
				t.Errorf("a recent order lost %q: %s", private, got)
			}
		}
	}
	if got := r.text(`SELECT total::float8::text FROM online_orders WHERE id = $1`, orders[0].id); got != "55" {
		t.Fatalf("what was sold went too: %s", got)
	}
}

// What a stranger types reaches a screen, a printer and a phone: it is stored as
// plain text, and one phone number is one however its digits are written.
func TestOnlineOrderTextFromStrangersIsCleaned(t *testing.T) {
	r := newRestaurant(t)
	body := r.basket("delivery", dish(r.soup, 1))
	body["name"], body["address"], body["note"] = "Nour\x00 \x1bp0\u202eprivate", "12 Nile\x00 Street\r\nCairo", "Ring\x07 twice\nthen wait"
	body["phone"] = "٠١٠٠ ٥٥٥ ٠١٩٩"
	body["lines"].([]map[string]any)[0]["note"] = "no\x00 salt"
	order := r.place(body)
	got := r.text(`SELECT concat_ws('|', guest_name, phone, address, note, lines->0->>'note') FROM online_orders WHERE id = $1`, order.id)
	if want := "Nour p0private|0100 555 0199|12 Nile Street\nCairo|Ring twice\nthen wait|no salt"; got != want {
		t.Fatalf("stored %q, want %q", got, want)
	}
	for i, phone := range []string{"0100-555-0199", "۰۱۰۰۵۵۵۰۱۹۹", "٠١٠٠٥٥٥٠١٩٩"} {
		again := r.basket("takeaway", dish(r.soup, 1))
		again["phone"] = phone
		if code, _, raw := r.send(fmt.Sprintf("10.4.0.%d", i+1), again); (i < 2) != (code == http.StatusOK) || (i == 2 && code != http.StatusConflict) {
			t.Fatalf("order %d of one phone: %d %s", i+2, code, raw)
		}
	}
	blank := r.basket("takeaway", dish(r.soup, 1))
	blank["name"] = "\u202e\x00"
	if code, _, raw := r.send("10.4.0.9", blank); code != http.StatusUnprocessableEntity {
		t.Fatalf("a name of nothing: %d %s", code, raw)
	}
}

// A browser that sends the same request to two restaurants has an order at each.
func TestOnlineOrderRequestIsOnePerRestaurant(t *testing.T) {
	r := newRestaurant(t)
	body := r.basket("takeaway", dish(r.soup, 1))
	first := r.place(body)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(r.ctx, t, r.db, tenantID, companyID, "IT Other", "Other restaurant")
	soup := uuid.NewString()
	r.exec(`INSERT INTO products SELECT (jsonb_populate_record(p, jsonb_build_object('id', $2::text, 'tenant_id', $3::text, 'company_id', $4::text, 'category_id', NULL))).*
		FROM products p WHERE id = $1`, r.soup, soup, tenantID, companyID)
	theirs := map[string]any{}
	for key, value := range r.page {
		theirs[key] = value
	}
	theirs["category_ids"], theirs["product_ids"], theirs["delivery"], theirs["delivery_product_id"] = []string{}, []string{soup}, false, ""
	page, err := r.ask(tenant.WithScope(r.ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-other", Role: "tenant_admin"}), "saveOnlineOrderPage", theirs)
	if err != nil {
		t.Fatal(err)
	}
	body["lines"] = []map[string]any{dish(soup, 1)}
	code, second, raw := r.visit("10.5.0.1", http.MethodPost, "/order-pages/"+page["link"].(string), body)
	if code != http.StatusOK || second["token"] == first.token || r.guest(second["token"].(string))["status"] != "new" || r.guest(first.token)["number"] != first.number {
		t.Fatalf("the same request at another restaurant: %d %s", code, raw)
	}
}

// An order the tills forgot does not keep its guest's details, and does not
// stand in the way of that guest's next order.
func TestOnlineOrderNobodyFinishedIsClosed(t *testing.T) {
	r := newRestaurant(t)
	untouched, accepted, recent := r.basket("delivery", dish(r.soup, 1)), r.basket("delivery", dish(r.soup, 1)), r.basket("delivery", dish(r.soup, 1))
	for _, body := range []map[string]any{accepted, recent} {
		body["phone"] = untouched["phone"]
	}
	orders := []placed{r.place(untouched), r.place(accepted), r.place(recent)}
	r.accept(orders[1])
	next := r.basket("delivery", dish(r.soup, 1))
	next["phone"] = untouched["phone"]
	if code, _, raw := r.send("10.2.0.1", next); code != http.StatusConflict {
		t.Fatalf("a fourth order under way from one phone: %d %s", code, raw)
	}
	for _, o := range orders[:2] {
		r.exec(`UPDATE online_orders SET created_at = now() - interval '3 days', updated_at = now() - interval '3 days' WHERE id = $1`, o.id)
	}
	if code, _, raw := r.send("10.2.0.2", next); code != http.StatusOK {
		t.Fatalf("orders the tills forgot days ago keep the guest from ordering: %d %s", code, raw)
	}

	forget := func() {
		t.Helper()
		if err := online.ForgetGuests(tenant.BypassContext(r.ctx), r.app); err != nil {
			t.Fatal(err)
		}
	}
	forget()
	if got := r.status(orders[0]) + r.status(orders[1]); got != "newaccepted" {
		t.Fatalf("orders of some days ago were closed: %s", got)
	}
	for _, o := range orders[:2] {
		r.exec(`UPDATE online_orders SET updated_at = now() - interval '91 days' WHERE id = $1`, o.id)
	}
	forget()
	for _, o := range orders[:2] {
		got := r.text(`SELECT concat_ws('/', o.status, (o.finished_at IS NOT NULL)::text, o.guest_name || o.phone || o.address || o.note, k.notes)
			FROM online_orders o LEFT JOIN pos_kitchen_tickets k ON k.id = o.kitchen_ticket_id WHERE o.id = $1`, o.id)
		if strings.TrimRight(got, "/") != "cancelled/true" {
			t.Errorf("an order nobody touched for 90 days: %s", got)
		}
	}
	if got := r.text(`SELECT status || '/' || guest_name FROM online_orders WHERE id = $1`, orders[2].id); got != "new/Nour Private" {
		t.Errorf("a recent order: %s", got)
	}

	// One whose sale was voided after its guest was forgotten waits again, and is
	// closed in its turn although there is nobody left to forget.
	r.accept(orders[2])
	sale, err := r.sell(r.sale(orders[2]))
	if err != nil {
		t.Fatal(err)
	}
	r.exec(`UPDATE online_orders SET finished_at = now() - interval '91 days' WHERE id = $1`, orders[2].id)
	forget()
	if _, err := r.till.services.sales.VoidSale(r.till.scoped, salestypes.VoidSaleRequest{SaleID: sale, Reason: "wrong card"}); err != nil {
		t.Fatal(err)
	}
	r.exec(`UPDATE online_orders SET updated_at = now() - interval '91 days' WHERE id = $1`, orders[2].id)
	forget()
	if got := r.status(orders[2]); got != "cancelled" {
		t.Errorf("a forgotten order whose sale was voided stays %s forever", got)
	}
}

// Somebody at the till without a shift of their own sees what is waiting and
// can change none of it.
func TestOnlineOrdersWithoutAShiftAreOnlySeen(t *testing.T) {
	r := newRestaurant(t)
	order := r.place(r.basket("takeaway", dish(r.soup, 1)))
	elsewhere := r.branch("Elsewhere")
	cashier := tenant.WithScope(r.ctx, tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID, UserID: "it-no-shift", Role: "cashier"})
	seen := func(ctx context.Context, body map[string]any) int {
		t.Helper()
		list, err := r.ask(ctx, "listOnlineOrders", body)
		if err != nil {
			t.Fatal(err)
		}
		return len(list["orders"].([]any))
	}
	if n := seen(cashier, map[string]any{}); n != 1 {
		t.Fatalf("a cashier without a till sees %d orders, want 1", n)
	}
	r.exec(`UPDATE online_orders SET warehouse_id = $2 WHERE id = $1`, order.id, elsewhere)
	if n := seen(r.heldTo(testutil.SaleFixtureWarehouseID), map[string]any{}); n != 0 {
		t.Fatalf("somebody held to one branch sees %d orders of another", n)
	}
	if n := seen(r.heldTo(elsewhere), map[string]any{}); n != 1 {
		t.Fatalf("somebody held to the order's branch sees %d orders, want 1", n)
	}
	r.exec(`UPDATE online_orders SET warehouse_id = NULL WHERE id = $1`, order.id)

	for _, name := range []string{"acceptOnlineOrder", "markOnlineOrderReady", "declineOnlineOrder"} {
		for _, session := range []string{"", r.till.session} {
			body := r.at(order)
			body["session_id"] = session
			if name == "declineOnlineOrder" {
				body["reason"] = "No."
			}
			if _, err := r.ask(cashier, name, body); err == nil {
				t.Errorf("%s without a shift (session %q): %v", name, session, err)
			}
		}
	}
	if got := r.status(order); got != "new" {
		t.Fatalf("the order is %s", got)
	}
}
