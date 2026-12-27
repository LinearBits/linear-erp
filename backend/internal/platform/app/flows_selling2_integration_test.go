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

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// What the tills and the desks for orders, returns and gift cards write is told
// to the company's workflows once, with the record as it is then, and a rule of
// its own can refuse it: then nothing of it stays. What has happened already,
// or only follows from what the rules let through, is told and stays.
func TestFlowsSellingRecords(t *testing.T) {
	mail := newMailbox(t)
	f := newCounterFlow(t)
	t.Run("a sale and its void", func(t *testing.T) { f.in(t).sales() })
	t.Run("what a sale takes along", func(t *testing.T) { f.in(t).baskets() })
	t.Run("goods brought back", func(t *testing.T) { f.in(t).goodsBack() })
	t.Run("money of a customer", func(t *testing.T) { f.in(t).money() })
	t.Run("a gift card", func(t *testing.T) { f.in(t).giftCards() })
	t.Run("unused gift cards", func(t *testing.T) { f.in(t).unusedCards() })
	t.Run("a return request", func(t *testing.T) { f.in(t).requests() })
	t.Run("a contract", func(t *testing.T) { f.in(t).contracts() })
	t.Run("an order and its goods", func(t *testing.T) { f.in(t).orders() })
	t.Run("goods set aside", func(t *testing.T) { f.in(t).setAside() })
	t.Run("a shift", func(t *testing.T) { f.in(t).shift() })
	t.Run("a kitchen ticket", func(t *testing.T) { f.in(t).kitchen() })
	t.Run("an order from the online page", func(t *testing.T) { f.in(t).online() })
	t.Run("what has happened already", func(t *testing.T) { f.in(t).facts() })
	t.Run("what a till asks before it takes the money", func(t *testing.T) { f.in(t).askedAhead() })
	t.Run("a rule without a row for it", func(t *testing.T) { f.in(t).gaps() })
	t.Run("a quotation", func(t *testing.T) { f.in(t).quotation(mail) })
	t.Run("a receipt by email", func(t *testing.T) { f.in(t).receipt(mail) })
	t.Run("a step of a workflow", func(t *testing.T) { f.in(t).step() })
	t.Run("rules on what people do", func(t *testing.T) { f.in(t).actions() })
	t.Run("the price of a member", func(t *testing.T) { f.in(t).members() })
	t.Run("a sale on account", func(t *testing.T) { f.in(t).account() })
	t.Run("a return that needs somebody else", func(t *testing.T) { f.in(t).creditNote() })
	t.Run("the fields a workflow is offered are the ones it gets", func(t *testing.T) { f.in(t).offers("Layaway", "OnlineOrder") })
}

// counterFlow is the shop of the tills with goods in stock, tables to serve and
// somebody who handles returns.
type counterFlow struct {
	documentsFlow
	clerk *flowCompany
	chair any
	// tables reads everything the ERP keeps of the shop, but not the logs of
	// what its rules decided and which commands failed: they keep a refusal too.
	tables string
}

func newCounterFlow(t *testing.T) counterFlow {
	f := counterFlow{documentsFlow: documentsFlow{newSellingFlow(t)}}
	f.exec(`INSERT INTO company_settings (id, tenant_id, company_id, key, value) VALUES ($1, $2, $3, 'feature_flags', '{"pos_hospitality_mode": true}')`,
		uuid.NewString(), f.tenantID, f.companyID)
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'sales', 'layaway', 'true')`,
		uuid.NewString(), f.tenantID, f.companyID)
	f.clerk = f.returnsClerk()
	f.tills[f.clerk.userID] = f.open(f.clerk)
	f.chair = f.must("a chair", f.create(f.first, "Product", map[string]any{
		"name": "Chair", "sku": "C-" + uuid.NewString()[:8], "price": 100, "track_inventory": true,
	}), http.StatusCreated).data["id"]
	f.exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available)
		VALUES ($1, $2, $3, $4, $5, 50, 50)`, uuid.NewString(), f.tenantID, f.companyID, f.chair, f.warehouse)
	var reads []string
	for _, table := range strings.Fields(f.text(`SELECT string_agg(relname, ' ') FROM pg_class JOIN pg_attribute ON attrelid = pg_class.oid AND attname = 'tenant_id'
		WHERE relkind = 'r' AND relnamespace = 'erp'::regnamespace AND relname <> 'logic_executions'`)) {
		reads = append(reads, fmt.Sprintf(`SELECT '%[1]s', md5(COALESCE(string_agg(r::text, '|' ORDER BY r::text), '')) FROM %[1]s r
			WHERE tenant_id = $1 AND to_jsonb(r)->>'entity_type' IS DISTINCT FROM 'command'`, table))
	}
	f.tables = strings.Join(reads, " UNION ALL ")
	return f
}

func (f counterFlow) in(t *testing.T) counterFlow {
	f.documentsFlow, f.clerk = f.documentsFlow.in(t), f.clerk.in(t)
	return f
}

func (f counterFlow) platform() platformFlow { return platformFlow{f.flowCompany} }

func (f counterFlow) clients() clientsFlow {
	return clientsFlow{customersFlow{flowCompany: f.flowCompany}}
}

// tells does what happens under the rule that refuses it, and then without the
// rule. It returns the record.
func (f counterFlow) tells(h happening) any {
	f.t.Helper()
	if h.rule != "" {
		f.refuses(h.what, h.rule, h.when, h.do)
		h.rule = ""
	}
	return f.clients().tells(h)
}

// refuses fails unless a rule of the company keeps this from happening: then
// no table of the ERP is any different.
func (f counterFlow) refuses(what, key string, when map[string]string, do func() answer) {
	f.t.Helper()
	f.platform().refuseWhen(key, shopSaysNo, when)
	f.keeps(what+", which the rule refuses", func() { f.refused(what+", which the rule refuses", do(), key, shopSaysNo) })
	f.turnOff(key)
}

// keeps fails when a table of the ERP is any different after do.
func (f counterFlow) keeps(what string, do func()) {
	f.t.Helper()
	before := f.everything()
	do()
	for table, now := range f.everything() {
		if before[table] != now {
			f.t.Errorf("%s: it still changed %s", what, table)
		}
	}
}

func (f counterFlow) everything() map[string]string {
	f.t.Helper()
	f.clients().allHeard()
	// The audit log is written a moment after what it is about.
	entries := -1
	f.soon("the audit log is written", func() bool {
		seen := entries
		entries = f.count("audit_logs WHERE tenant_id = $1", f.tenantID)
		return entries == seen
	})
	rows, err := f.pool.Query(f.t.Context(), f.tables, f.tenantID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var table, holds string
		if err := rows.Scan(&table, &holds); err != nil {
			f.t.Fatal(err)
		}
		out[table] = holds
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// tellsOnly fails unless the workflows were told exactly these changes of
// records while it happened, each of them once.
func (f counterFlow) tellsOnly(happens func(), changes ...string) {
	f.t.Helper()
	f.clients().allHeard()
	since := f.text(`SELECT max(created_at)::text FROM event_outbox WHERE tenant_id = $1`, f.tenantID)
	happens()
	f.clients().allHeard()
	slices.Sort(changes)
	want := strings.Join(changes, ", ")
	if told := f.text(`SELECT string_agg(told, ', ' ORDER BY told COLLATE "C") FROM (
		SELECT CASE WHEN event_type LIKE 'entity.%' THEN payload_json->>'entity_type' || substr(replace(event_type, '.', ' '), 7) ELSE event_type END
			|| CASE payload_json->>'record_change' WHEN 'updated' THEN COALESCE(' to ' || NULLIF(payload_json->>'new_status', ''), '') ELSE '' END AS told
		FROM event_outbox WHERE tenant_id = $1 AND created_at > $2::timestamptz AND payload_json ? 'record_change') changes`, f.tenantID, since); told != want {
		f.t.Errorf("the workflows were told %q, want %q", told, want)
	}
}

// at is what a till sends, with the shift of the person who works on it.
func (f counterFlow) at(who *flowCompany, fields map[string]any) map[string]any {
	till := f.tills[who.userID]
	out := map[string]any{"register_id": till.register, "session_id": till.session}
	maps.Copy(out, fields)
	return out
}

func (f counterFlow) sale(fields map[string]any) any {
	f.t.Helper()
	return f.takes("a sale", f.ring(f.cashier, fields)).data["sale_id"]
}

func (f counterFlow) givesBack(sale any, fields map[string]any) answer {
	f.t.Helper()
	body := f.at(f.flowCompany, map[string]any{
		"sale_id": sale, "idempotency_key": uuid.NewString(), "reason": "Too big", "refund_method": "cash",
		"items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "reason": "Too big"}},
	})
	maps.Copy(body, fields)
	return f.do(f.first, "processReturn", body)
}

func (f counterFlow) sales() {
	var sale any
	f.tellsOnly(func() {
		sale = f.tells(happening{
			what: "a sale", entity: "Sale", asSent: true, rule: "record.sale.create", when: map[string]string{"total": `> 50`, "payment_method": `"cash"`},
			do: func() answer {
				return f.ring(f.cashier, map[string]any{"customer_id": f.customer, "tip_amount": 5, "amount_received": 105})
			},
			made: f.clients().named("sale_id"), told: []string{"sale.created"},
			holds: map[string]any{"total": 100, "tip_amount": 5, "channel": "pos", "customer_id": f.customer},
		})
	}, soldWith("CommissionEntry created", "TipEntry created")...)
	void := f.clients().calls("processVoidTransaction", map[string]any{"sale_id": sale, "reason": "Rung up twice"})
	f.refuses("a void", "record.sale.void", map[string]string{"total": `> 50`}, void)
	f.tellsOnly(func() {
		f.tells(happening{
			what: "a void", entity: "Sale", record: sale, asSent: true, rule: "record.sale.status", when: becoming("voided"), do: void,
			told: []string{"sale.voided to voided"}, holds: map[string]any{"old_status": "completed", "void_reason": "Rung up twice", "total": 100},
		})
	}, voidedWith("CommissionEntry status_changed to voided", "LoyaltyLedger created", "TipEntry status_changed to voided")...)
}

// baskets: everything a sale takes along is told once, and once again when the
// sale is voided or its goods come back.
func (f counterFlow) baskets() {
	named := func(what string) string { return what + " " + uuid.NewString()[:8] }
	product := func(name string, fields map[string]any) any {
		row := map[string]any{"name": name, "sku": named("S"), "price": 100, "track_inventory": false}
		maps.Copy(row, fields)
		return f.must("a product", f.create(f.first, "Product", row), http.StatusCreated).data["id"]
	}
	phone, voucher := product("Phone", map[string]any{"track_inventory": true, "track_serial_numbers": true}), product("Voucher", map[string]any{"product_type": "gift_card"})
	f.exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available)
		VALUES ($1, $2, $3, $4, $5, 5, 5)`, uuid.NewString(), f.tenantID, f.companyID, phone, f.warehouse)
	unit := func() string {
		serial := named("SN")
		f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status) VALUES ($1, $2, $3, $4, $5, $6, 'available')`,
			uuid.NewString(), f.tenantID, f.companyID, phone, f.warehouse, serial)
		return serial
	}
	code := named("SAVE")
	f.must("a coupon", f.create(f.first, "Coupon", map[string]any{
		"code": code, "name": "Five off", "discount_type": "fixed_amount", "discount_value": 5, "status": "active",
	}), http.StatusCreated)
	spring, over := f.running("Spring", map[string]any{"promotion_type": "percentage", "discount_value": 10})
	defer over()
	builder := f.buyer(map[string]any{"allow_credit": true, "credit_limit": 1000})
	line := func(product any, fields map[string]any) map[string]any {
		out := map[string]any{"product_id": product, "quantity": 1, "unit_price": 100}
		maps.Copy(out, fields)
		return out
	}
	card := map[string]any{"items": []any{line(voucher, map[string]any{"is_gift_card": true})}}
	f.refuses("a gift card sold at a till", "record.giftcard.create", map[string]string{"initial_balance": `> 40`}, func() answer { return f.ring(f.cashier, card) })
	const earned, lost = "CommissionEntry created", "CommissionEntry status_changed to voided"
	for _, c := range []struct {
		sale         map[string]any
		sold, voided []string
	}{
		{map[string]any{
			"applied_promotions": []any{map[string]any{"promotion_id": spring}}, "coupon_code": code, "coupon_discount": 5, "discount": 15, "total": 85, "amount_received": 85,
		}, []string{earned, "CouponRedemption created", "SalePromotionClaim created"}, []string{lost, "CouponRedemption updated", "SalePromotionClaim updated"}},
		{map[string]any{"items": []any{line(phone, map[string]any{"serial_numbers": []any{unit()}})}},
			[]string{earned, "SerialNumber status_changed to sold"}, []string{lost, "SerialNumber status_changed to available"}},
		{card, []string{"gift_card.issued"}, []string{"GiftCard status_changed to CANCELLED"}},
		// The first card of a value typed at the till adds its product.
		{map[string]any{"items": []any{line("gift_card", map[string]any{"is_gift_card": true})}},
			[]string{"gift_card.issued", "product.created"}, []string{"GiftCard status_changed to CANCELLED"}},
		{map[string]any{"customer_id": builder, "payment_method": "account_credit", "amount_to_account": 100, "amount_received": 0},
			[]string{earned, "CustomerTransaction created"}, []string{lost, "CustomerTransaction created", "LoyaltyLedger created"}},
	} {
		var sale any
		f.tellsOnly(func() { sale = f.sale(c.sale) }, soldWith(c.sold...)...)
		f.tellsOnly(func() {
			f.takes("void it", f.do(f.first, "processVoidTransaction", map[string]any{"sale_id": sale, "reason": "Rung up twice"}))
		}, voidedWith(c.voided...)...)
	}

	serial := unit()
	sale := f.sale(map[string]any{"items": []any{line(phone, map[string]any{"serial_numbers": []any{serial}})}, "customer_id": builder})
	f.tellsOnly(func() {
		f.takes("the phone comes back", f.givesBack(sale, map[string]any{
			"refund_method": "store_credit", "items": []any{map[string]any{"product_id": phone, "quantity": 1, "serial_numbers": []any{serial}}},
		}))
	}, returnedWith("CustomerTransaction created", "SerialNumber status_changed to available")...)
}

// soldWith, voidedWith and returnedWith are what every sale, void and return
// tells, with what these ones tell besides.
func soldWith(more ...string) []string {
	return append(more, "Invoice created", "JournalEntry created", "Payment created", "Receipt created", "sale.created")
}

func voidedWith(more ...string) []string {
	return append(more, "JournalEntry created", "Payment created", "invoice.voided to voided", "sale.voided to voided")
}

func returnedWith(more ...string) []string {
	return append(more, "CommissionEntry created", "JournalEntry created", "Payment created", "Sale status_changed to refunded", "return.completed")
}

// money: what a customer pays outside a sale, and what they get back of an
// exchange, is told as a payment, and a rule on payments can refuse it.
func (f counterFlow) money() {
	builder := f.buyer(map[string]any{"allow_credit": true, "credit_limit": 1000})
	f.sale(map[string]any{"customer_id": builder, "payment_method": "account_credit", "amount_to_account": 100, "amount_received": 0})
	exchanged := f.takes("an exchange", f.givesBack(f.sale(nil), map[string]any{"refund_method": "exchange_credit"})).data["return"].(map[string]any)["id"]
	moves := func(function, kind string, payload map[string]any, told ...string) {
		f.t.Helper()
		do := func() answer { return f.do(f.first, function, f.at(f.flowCompany, payload)) }
		f.refuses(function, "record.payment.create", map[string]string{"payment_type": fmt.Sprintf("%q", kind)}, do)
		f.tellsOnly(func() { f.takes(function, do()) }, told...)
	}
	moves("settleCustomerDue", "customer_settlement",
		map[string]any{"customer_id": builder, "amount": 40, "payment_method": "cash", "idempotency_key": uuid.NewString()},
		"CustomerTransaction created", "Invoice status_changed to partially_paid", "JournalEntry created", "payment.received", "pos.cash.adjusted")
	moves("depositStoreCredit", "store_credit_deposit",
		map[string]any{"customer_id": builder, "amount": 30, "payment_method": "cash", "idempotency_key": uuid.NewString()},
		"CustomerTransaction created", "JournalEntry created", "payment.received", "pos.cash.adjusted")
	moves("refundExchangeCredit", "return_refund", map[string]any{"return_id": exchanged, "refund_method": "cash"},
		"JournalEntry created", "Payment created", "Payment status_changed to cancelled", "Return updated", "pos.cash.adjusted")

	visit := f.must("a reservation", f.create(f.first, "Reservation", map[string]any{
		"name": "Nour", "customer_id": f.customer, "party_size": 2, "reservation_time": time.Now().Add(5 * time.Hour).UTC().Format(time.RFC3339),
	}), http.StatusCreated).data["id"]
	f.exec(`UPDATE reservations SET deposit_status = 'due', deposit_amount = 40 WHERE id = $1`, visit)
	moves("takeReservationDeposit", "visit_deposit", map[string]any{"id": visit, "payment_method": "cash", "idempotency_key": uuid.NewString()},
		"JournalEntry created", "Reservation updated", "payment.received", "pos.cash.adjusted")
	f.exec(`UPDATE reservations SET status = 'cancelled' WHERE id = $1`, visit)
	moves("settleReservationDeposit", "visit_deposit_return",
		map[string]any{"id": visit, "outcome": "return", "payment_method": "cash", "idempotency_key": uuid.NewString()},
		"JournalEntry created", "Reservation updated", "payment.sent", "pos.cash.adjusted")
}

func (f counterFlow) goodsBack() {
	sale := f.sale(nil)
	f.tellsOnly(func() {
		f.tells(happening{
			what: "goods brought back", entity: "Return", asSent: true, rule: "record.return.create", when: map[string]string{"total": `> 50`},
			do:   func() answer { return f.givesBack(sale, nil) },
			made: func(got answer) any { return got.data["return"].(map[string]any)["id"] },
			told: []string{"return.completed"}, holds: map[string]any{"sale_id": sale, "total": 100},
		})
	}, returnedWith("pos.cash.adjusted")...)
}

func (f counterFlow) giftCards() {
	card := func(action string, body map[string]any) func() answer {
		return func() answer { return f.ask(http.MethodPost, f.first, "/api/v1/giftcards/"+action, body) }
	}
	mine := f.tills[f.userID].session
	var got answer
	id := f.tells(happening{
		what: "a gift card", entity: "GiftCard", asSent: true, rule: "record.giftcard.create", when: map[string]string{"initial_balance": `> 40`},
		do: func() answer {
			got = card("issue", map[string]any{"customer_id": f.customer, "amount": 50, "idempotency_key": "card", "payment_method": "cash", "session_id": mine})()
			return got
		},
		made: f.clients().named("id"), told: []string{"gift_card.issued"}, holds: map[string]any{"amount": 50, "balance": 50},
	})
	number, pin := fmt.Sprint(got.data["card_number"]), got.data["pin"]
	spend := func(what string) {
		f.t.Helper()
		checked := f.takes("the PIN", card("verify", map[string]any{"code": number, "pin": pin})())
		f.takes(what, f.ring(f.flowCompany, map[string]any{
			"amount_received": 50, "gift_card_redemptions": []any{map[string]any{"card_id": id, "amount": 50}},
			"gift_card_tokens": map[string]any{fmt.Sprint(id): checked.data["redemption_token"]},
		}))
	}
	f.tellsOnly(func() { spend("all of it") }, soldWith("CommissionEntry created", "Payment created", "gift_card.redeemed to EXHAUSTED")...)
	top := func(reference string) func() answer {
		return card("load/"+number, map[string]any{"amount": 25, "reference_type": "MANUAL_TOPUP", "reference_id": reference, "payment_method": "cash", "session_id": mine})
	}
	f.tells(happening{
		what: "a used-up card that is topped up", entity: "GiftCard", record: id, asSent: true, rule: "record.giftcard.status", when: becoming("ACTIVE"),
		do: top("first"), told: told("GiftCard", "ACTIVE"), holds: map[string]any{"old_status": "EXHAUSTED", "balance": 25},
	})
	f.tells(happening{
		what: "another top-up", entity: "GiftCard", record: id, asSent: true, do: top("second"), told: told("GiftCard", "updated"), holds: map[string]any{"balance": 50},
	})
	replace := card("replace/"+fmt.Sprint(id), map[string]any{"reason": "Lost"})
	f.refuses("a card that is given for a lost one", "record.giftcard.create", map[string]string{"balance": `50`}, replace)
	f.tells(happening{
		what: "a lost card", entity: "GiftCard", record: id, asSent: true, rule: "record.giftcard.status", when: becoming("CANCELLED"),
		do: replace, told: told("GiftCard", "CANCELLED"), holds: map[string]any{"balance": 0},
	})
	if f.count(`event_outbox WHERE tenant_id = $1 AND payload_json::text LIKE '%' || $2 || '%'`, f.tenantID, number) != 0 {
		f.t.Fatal("an event names the number of a card")
	}
}

// unusedCards: the night that ends the balances of old cards leaves the one a
// rule keeps, and goes on with the next.
func (f counterFlow) unusedCards() {
	old := func() (customer, card any) {
		customer = f.buyer(nil)
		card = f.must("a gift card", f.ask(http.MethodPost, f.first, "/api/v1/giftcards/issue", map[string]any{
			"customer_id": customer, "amount": 30, "idempotency_key": uuid.NewString(), "funding": "goodwill", "reason": "Opening week",
		}), http.StatusOK, http.StatusCreated).data["id"]
		f.exec(`UPDATE gift_cards SET issued_date = now() - interval '2 years', expiry_date = now() - interval '1 day' WHERE id = $1`, card)
		return customer, card
	}
	night := func() map[string]any {
		return f.takes("a night", f.ask(http.MethodPost, f.first, "/api/v1/giftcards/breakage", nil)).data
	}
	friend, kept := old()
	_, ended := old()
	f.platform().refuseWhen("record.giftcard.status", shopSaysNo, map[string]string{"new_status": `"EXPIRED"`, "customer_id": fmt.Sprintf("%q", friend)})
	ran := night()
	left, _ := ran["failed"].([]any)
	if ran["cards"] != 1.0 || len(left) != 1 || left[0].(map[string]any)["card_id"] != kept || left[0].(map[string]any)["reason"] != shopSaysNo {
		f.t.Fatalf("the night ended %v and left %v", ran["cards"], left)
	}
	if card := f.read("GiftCard", kept); card["status"] != "ACTIVE" || card["balance"] != 30.0 {
		f.t.Fatalf("the card the rule keeps is %v with %v", card["status"], card["balance"])
	}
	f.turnOff("record.giftcard.status")
	f.clients().hears(happening{
		what: "a card that ended", entity: "GiftCard", asSent: true, told: append([]string{"gift_card.issued"}, told("GiftCard", "EXPIRED")...), holds: map[string]any{"balance": 0},
	}, ended, 0)
	if ran := night(); ran["cards"] != 1.0 {
		f.t.Fatalf("the night after the rule ended %v cards", ran["cards"])
	}

	_, late := old()
	f.tellsOnly(func() {
		f.must("a top-up of a card past its date", f.ask(http.MethodPost, f.first, "/api/v1/giftcards/load/"+f.text(`SELECT card_number FROM gift_cards WHERE id = $1`, late), map[string]any{
			"amount": 10, "reference_type": "MANUAL_TOPUP", "reference_id": "late", "payment_method": "cash", "session_id": f.tills[f.userID].session,
		}), http.StatusUnprocessableEntity)
	}, "GiftCard status_changed to EXPIRED")
	if status := f.read("GiftCard", late)["status"]; status != "EXPIRED" {
		f.t.Fatalf("a card past its date is %v after somebody tried to top it up", status)
	}
}

func (f counterFlow) requests() {
	sale := f.sale(nil)
	request := f.tells(happening{
		what: "a return request", entity: "RmaRequest", asSent: true, rule: "record.rmarequest.create", when: map[string]string{"reason": `"Too big"`},
		do: func() answer { return f.sendsBack(sale) }, made: f.clients().named("id"),
		told: told("RmaRequest", "created"), holds: map[string]any{"sale_id": sale, "status": "draft"},
	})
	f.moves("RmaRequest", request, []move{
		{"submitted", "rma.submitted", f.clerk, "submitRmaRequest", map[string]any{"id": request}},
		{"approved", "rma.approved", f.manager, "approveRmaRequest", map[string]any{"id": request}},
		{"received", "", f.clerk, "receiveRmaRequest", f.arrives(request)},
		{"closed", "", f.manager, "settleRmaRequest", f.at(f.manager, map[string]any{"id": request, "outcome": "refund"})},
	})
	if got := f.read("RmaRequest", request)["credited_total"]; got != 100.0 {
		f.t.Fatalf("the customer got %v back", got)
	}

	request = f.asked(false)
	f.moves("RmaRequest", request, []move{{"rejected", "rma.rejected", f.manager, "rejectRmaRequest", map[string]any{"id": request, "reason": "Used"}}})
	request = f.asked(true)
	f.moves("RmaRequest", request, []move{
		{"closed", "", f.manager, "closeRmaRequest", map[string]any{"id": request, "reason": "It never came"}},
		{"approved", "", f.manager, "reopenRmaRequest", map[string]any{"id": request, "reason": "It came after all"}},
	})
}

// asked is a request to return a lamp that is submitted, and approved.
func (f counterFlow) asked(approved bool) any {
	f.t.Helper()
	request := f.takes("a return request", f.sendsBack(f.sale(nil))).data["id"]
	f.takes("submit it", f.clerk.do(f.first, "submitRmaRequest", map[string]any{"id": request}))
	if approved {
		f.takes("approve it", f.manager.do(f.first, "approveRmaRequest", map[string]any{"id": request}))
	}
	return request
}

// sendsBack asks to return the lamp of a sale.
func (f counterFlow) sendsBack(sale any) answer {
	return f.clerk.do(f.first, "createRmaFromDocument", map[string]any{"sale_id": sale, "reason": "Too big", "lines": []any{map[string]any{"line": 0, "quantity": 1}}})
}

func (f counterFlow) arrives(request any) map[string]any {
	f.t.Helper()
	return map[string]any{"id": request, "lines": []any{map[string]any{
		"item_id": f.text(`SELECT id FROM rma_items WHERE rma_request_id = $1`, request),
		"parts":   []any{map[string]any{"quantity": 1, "condition": "new", "disposition": "restock"}},
	}}}
}

// move is a function that gives a record a new status, which the workflows hear
// as event, or as the change of its kind of record.
type move struct {
	to, event string
	by        *flowCompany
	function  string
	payload   map[string]any
}

// moves takes a record from one status to the next: a rule on each refuses it.
func (f counterFlow) moves(entity string, record any, through []move) {
	f.t.Helper()
	for _, m := range through {
		heard := told(entity, m.to)
		if m.event != "" {
			heard = []string{m.event + " to " + m.to}
		}
		f.tells(happening{
			what: m.function, entity: entity, record: record, asSent: true,
			rule: "record." + strings.ToLower(entity) + ".status", when: becoming(m.to),
			do: func() answer { return m.by.do(f.first, m.function, m.payload) }, told: heard, holds: map[string]any{"status": m.to},
		})
	}
}

func (f counterFlow) contract(value float64) any {
	f.t.Helper()
	return f.must("a contract", f.create(f.first, "B2bContract", map[string]any{
		"contract_number": "C-" + uuid.NewString()[:8], "name": "Trade", "customer_id": f.buyer(nil), "contract_value": value,
	}), http.StatusCreated).data["id"]
}

func (f counterFlow) contracts() {
	contract := f.contract(900)
	f.moves("B2bContract", contract, []move{
		{"active", "", f.flowCompany, "activateContract", map[string]any{"id": contract}},
		{"terminated", "", f.flowCompany, "terminateContract", map[string]any{"id": contract, "reason": "They moved"}},
	})
	if why := f.read("B2bContract", contract)["termination_reason"]; why != "They moved" {
		f.t.Fatalf("the contract ended because of %v", why)
	}
}

// ordered is a confirmed order for so many chairs.
func (f counterFlow) order(chairs int) any {
	f.t.Helper()
	order := f.must("an order", f.create(f.first, "SalesOrder", map[string]any{
		"customer_id": f.customer, "status": "pending", "items": []any{map[string]any{"product_id": f.chair, "quantity": chairs, "unit_price": 100}},
	}), http.StatusCreated).data["id"]
	f.confirmed("an order", order, "confirmed", "")
	return order
}

func (f counterFlow) orders() {
	order := f.order(3)
	deposit := f.at(f.flowCompany, map[string]any{"sales_order_id": order, "amount": 40, "payment_method": "cash", "idempotency_key": uuid.NewString()})
	take := f.clients().calls("takeOrderDeposit", deposit)
	f.refuses("a deposit", "record.payment.create", map[string]string{"amount": `40`}, take)
	f.tellsOnly(func() {
		f.tells(happening{what: "a deposit", entity: "SalesOrder", record: order, asSent: true, do: take, told: told("SalesOrder", "updated")})
	}, "JournalEntry created", "SalesOrder updated", "payment.received", "pos.cash.adjusted")

	deliver := func(units int) func() answer {
		return f.clients().calls("createSalesDelivery", map[string]any{
			"sales_order_id": order, "warehouse_id": f.warehouse, "lines": []any{map[string]any{"line": 0, "quantity": units}},
		})
	}
	delivery := f.tells(happening{
		what: "a delivery", entity: "SalesDelivery", asSent: true, rule: "record.salesdelivery.create", when: map[string]string{"status": `"draft"`},
		do: deliver(1), made: f.clients().named("delivery_id"), told: told("SalesDelivery", "created"), holds: map[string]any{"sales_order_id": order},
	})
	f.moves("SalesDelivery", delivery, []move{
		{"dispatched", "", f.flowCompany, "dispatchSalesDelivery", map[string]any{"delivery_id": delivery}},
		{"delivered", "", f.flowCompany, "confirmSalesDelivery", map[string]any{"delivery_id": delivery}},
	})
	second := f.takes("another delivery", deliver(1)()).data["delivery_id"]
	f.moves("SalesDelivery", second, []move{{"cancelled", "", f.flowCompany, "cancelSalesDelivery", map[string]any{"delivery_id": second, "reason": "Next week"}}})

	bill := f.clients().calls("invoiceSalesOrder", map[string]any{"sales_order_id": order, "warehouse_id": f.warehouse})
	f.refuses("an order that is invoiced", "record.salesorder.status", becoming("invoiced"), bill)
	f.tellsOnly(func() { f.takes("invoice the order", bill()) }, "Invoice created", "Invoice status_changed to partially_paid",
		"JournalEntry created", "JournalEntry created", "SalesOrder status_changed to invoiced", "StockReservation status_changed to fulfilled")
}

func (f counterFlow) setAside() {
	// Goods set aside are an order, so a rule on orders holds them.
	aside := func() answer {
		return f.cashier.do(f.first, "createLayaway", f.at(f.cashier, map[string]any{
			"customer_id": f.customer, "lines": []any{map[string]any{"product_id": f.lamp, "quantity": 1}}, "total": 100, "amount": 20,
			"payment_method": "cash", "idempotency_key": "aside",
		}))
	}
	f.refuses("goods set aside", "record.salesorder.create", map[string]string{"total": `> 50`}, aside)
	var made answer
	f.tellsOnly(func() { made = f.takes("goods set aside", aside()) },
		"JournalEntry created", "Layaway created", "SalesOrder created", "SalesOrder updated", "payment.received", "pos.cash.adjusted", "sales_order.confirmed to confirmed")
	order := made.data["order"].(map[string]any)["sales_order_id"]
	f.tells(happening{
		what: "goods put back on sale", entity: "SalesOrder", record: order, asSent: true, rule: "record.salesorder.status", when: becoming("cancelled"),
		do: f.clients().calls("cancelLayaway", f.at(f.flowCompany, map[string]any{
			"sales_order_id": order, "reason": "Not needed", "payment_method": "cash", "idempotency_key": uuid.NewString(),
		})),
		// The money goes back before the order ends.
		told: []string{"SalesOrder updated", "sales_order.cancelled to cancelled"},
	})
	last := f.platform().heard("goods set aside", f.text(`SELECT id FROM layaways WHERE sales_order_id = $1`, order), append(told("Layaway", "created"), told("Layaway", "cancelled")...)...)
	if last["cancel_reason"] != "Not needed" || last["sales_order_id"] != order {
		f.t.Fatalf("the workflows were told %v", last)
	}
}

func (f counterFlow) shift() {
	branch := f.must("another shop", f.create(f.first, "Company", map[string]any{"name": "Branch", "currency": "USD"}), http.StatusCreated).data["id"]
	if n := f.count(`event_outbox WHERE company_id = $1 AND payload_json->>'entity_type' = 'Register' AND payload_json->>'record_change' = 'created' AND payload_json->>'code' = 'REG-01'`, branch); n != 1 {
		f.t.Fatalf("the first till of another shop was told %d times", n)
	}

	who := f.as("cashier")
	register := f.till(who)
	session := f.tells(happening{
		what: "a shift", entity: "CashierSession", asSent: true, rule: "record.cashiersession.create", when: map[string]string{"opening_balance": `> 50`},
		do:   func() answer { return f.startShift(who, register, 100) },
		made: func(got answer) any { return got.data["session"].(map[string]any)["id"] },
		told: []string{"pos.session.opened"}, holds: map[string]any{"opening_balance": 100, "register_id": register},
	})
	f.tells(happening{
		what: "cash to the safe", entity: "CashMovement", rule: "record.cashmovement.create", when: map[string]string{"movement_type": `"drop"`, "amount": `> 10`},
		do: func() answer {
			return who.do(f.first, "adjustRegisterCash", map[string]any{
				"register_id": register, "session_id": session, "movement_type": "drop", "amount": 20, "reason": "To the safe", "idempotency_key": "drop",
			})
		},
		made: f.clients().named("id"), told: []string{"pos.cash.adjusted"}, holds: map[string]any{"amount": 20, "reason": "To the safe", "session_id": session},
	})
	count := map[string]any{"action": "close_session", "session_id": session, "session_update": map[string]any{"closing_balance": 78}}
	f.refuses("the end of a shift", "record.cashiersession.status", map[string]string{"new_status": `"closed"`, "variance": `< 0`},
		func() answer { return who.do(f.first, "sessionOperations", count) })
	// What is missing from the drawer is a fact, whatever a rule on cash says.
	f.platform().refuseWhen("record.cashmovement.create", shopSaysNo, map[string]string{"amount": `> 0`})
	f.tellsOnly(func() {
		f.tells(happening{
			what: "the end of a shift", entity: "CashierSession", record: session, asSent: true, do: func() answer { return who.do(f.first, "sessionOperations", count) },
			told: []string{"pos.session.closed to closed"}, holds: map[string]any{"closing_balance": 78, "variance": -2},
		})
	}, "JournalEntry created", "Register status_changed to closed", "pos.cash.adjusted", "pos.session.closed to closed")
	f.turnOff("record.cashmovement.create")
}

func (f counterFlow) ticket(table string, guests int) func() answer {
	return func() answer {
		return f.cashier.do(f.first, "fireKitchenTicket", f.at(f.cashier, map[string]any{
			"table_label": table, "guest_count": guests, "items": []any{map[string]any{"product_id": f.lamp, "product_name": "Lamp", "quantity": 1}},
		}))
	}
}

func fired(got answer) any { return got.data["ticket"].(map[string]any)["id"] }

func (f counterFlow) kitchen() {
	ticket := f.tells(happening{
		what: "a ticket", entity: "POSKitchenTicket", rule: "record.poskitchenticket.create", when: map[string]string{"guest_count": `> 5`},
		do: f.ticket("Terrace", 6), made: fired, told: told("POSKitchenTicket", "created"), holds: map[string]any{"table_label": "Terrace", "status": "new"},
	})
	one := map[string]any{"ticket_id": ticket}
	f.moves("POSKitchenTicket", ticket, []move{
		{"in_prep", "", f.cashier, "updateKitchenTicketStatus", map[string]any{"ticket_id": ticket, "status": "in_prep"}},
		{"ready", "", f.cashier, "bumpKitchenTicket", one},
		{"served", "", f.cashier, "bumpKitchenTicket", one},
		{"in_prep", "", f.cashier, "recallKitchenTicket", one},
	})
	// The guests have paid, so their ticket is done.
	f.platform().refuseWhen("record.poskitchenticket.status", shopSaysNo, becoming("served"))
	f.tells(happening{
		what: "a ticket that is paid", entity: "POSKitchenTicket", record: ticket, told: told("POSKitchenTicket", "served"),
		do: func() answer {
			return f.cashier.do(f.first, "settleKitchenTickets", map[string]any{"sale_id": f.sale(nil), "ticket_ids": []any{ticket}, "mark_served": true})
		},
	})
	f.turnOff("record.poskitchenticket.status")
}

func (f counterFlow) online() {
	menu, hours := uuid.NewString(), []any{}
	for day := range 7 {
		hours = append(hours, map[string]any{"day": day, "from": "00:00", "to": "24:00"})
	}
	f.exec(`INSERT INTO categories (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Menu')`, menu, f.tenantID, f.companyID)
	f.exec(`UPDATE products SET category_id = $1 WHERE id = $2`, menu, f.lamp)
	f.takes("the page", f.do(f.first, "saveOnlineOrderPage", map[string]any{
		"open": true, "takeaway": true, "delivery": false, "hours": hours, "prep_minutes": 20, "min_order": 0, "message": "",
		"category_ids": []any{menu}, "product_ids": []any{}, "sold_out_ids": []any{}, "delivery_product_id": "", "warehouse_id": "",
	}))
	link := f.text(`SELECT link_token FROM online_order_pages WHERE company_id = $1`, f.companyID)
	guest := func() string {
		f.t.Helper()
		f.takes("a guest orders", f.ask(http.MethodPost, f.first, "/api/v1/public/order-pages/"+link, map[string]any{
			"order_type": "takeaway", "lines": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "option_ids": []any{}, "note": "For Nour"}}, "total": 100,
			"name": "Nour Private", "phone": "0100 123456789", "note": "Third floor", "request_id": uuid.NewString(),
		}))
		return f.text(`SELECT id FROM online_orders WHERE company_id = $1 AND status = 'new'`, f.companyID)
	}
	till := func(function, order string, fields map[string]any) func() answer {
		return func() answer {
			body := f.at(f.cashier, map[string]any{"order_id": order})
			maps.Copy(body, fields)
			return f.cashier.do(f.first, function, body)
		}
	}
	order := guest()
	accept := till("acceptOnlineOrder", order, map[string]any{"minutes": 20})
	f.refuses("an order the kitchen may not get", "record.poskitchenticket.create", map[string]string{"order_type": `"takeaway"`}, accept)
	f.tellsOnly(func() { f.takes("accept it", accept()) }, "OnlineOrder status_changed to accepted", "POSKitchenTicket created")
	f.takes("it is ready", till("markOnlineOrderReady", order, nil)())
	sale := f.sale(map[string]any{"online_order_id": order, "order_type": "takeaway"})
	last := f.platform().heard("an order that is collected", order,
		append(told("OnlineOrder", "created"), told("OnlineOrder", "accepted", "ready", "completed")...)...)
	if last["sale_id"] != sale || last["total"] != 100.0 || last["old_status"] != "ready" {
		f.t.Fatalf("the workflows were told %v", last)
	}

	order = guest()
	f.takes("decline it", till("declineOnlineOrder", order, map[string]any{"reason": "Sold out"})())
	last = f.platform().heard("an order the shop declined", order, append(told("OnlineOrder", "created"), told("OnlineOrder", "declined")...)...)
	if last["reason"] != "Sold out" {
		f.t.Fatalf("the workflows were told %v", last)
	}
	f.platform().keepsSecrets("an order", order, "Nour", "123456789", "Third floor")
}

// facts: what has happened outside the ERP is booked whatever a rule says, and
// what it says is kept for those who approve at the till.
func (f counterFlow) facts() {
	booked := func(what, table, rule string, id any, last map[string]any) {
		f.t.Helper()
		kept := f.text(`SELECT raw_payload->>'rule_objections' FROM `+table+` WHERE id = $1`, id)
		want := []any{map[string]any{"rule": rule, "rule_title": f.text(`SELECT raw_payload#>>'{rule_objections,0,rule_title}' FROM `+table+` WHERE id = $1`, id), "message": shopSaysNo}}
		if !f.clients().equal(last["rule_objections"], want) || !strings.Contains(kept, shopSaysNo) {
			f.t.Fatalf("%s: the workflows read the objections %v, and the record keeps %s", what, last["rule_objections"], kept)
		}
		for who, notices := range map[*flowCompany]int{f.manager: 1, f.cashier: 0} {
			if n := f.count("notifications WHERE type = 'rule_objection' AND entity_id = $1 AND auth_user_id = $2", id, who.userID); n != notices {
				f.t.Fatalf("%s: %d notices, want %d", what, n, notices)
			}
		}
	}
	key := "record.sale.create"
	f.platform().refuseWhen(key, shopSaysNo, map[string]string{"total": `> 50`})
	f.refused("a sale", f.ring(f.cashier, nil), key, shopSaysNo)
	sale := f.sale(map[string]any{"queued_at": time.Now().UTC().Format(time.RFC3339Nano)})
	booked("a sale made without a connection", "sales", key, sale, f.platform().heard("a sale made without a connection", sale, "sale.created"))
	f.turnOff(key)

	key = "record.return.create"
	sale = f.sale(map[string]any{"payment_method": "card"})
	back := func(confirmed bool) answer {
		return f.givesBack(sale, map[string]any{"refund_method": "card", "card_refund_confirmed": confirmed, "card_refund_reference": "T-100"})
	}
	f.platform().refuseWhen(key, shopSaysNo, map[string]string{"total": `> 50`})
	f.refused("a return", back(false), key, shopSaysNo)
	returned := f.takes("a return the card machine has paid back", back(true)).data["return"].(map[string]any)["id"]
	booked("a return the card machine has paid back", "returns", key, returned, f.platform().heard("the return", returned, "return.completed"))
	f.turnOff(key)

	sale = f.sale(map[string]any{"payment_method": "card"})
	f.takes("void it", f.do(f.first, "processVoidTransaction", map[string]any{"sale_id": sale, "reason": "Rung up twice"}))
	owed := f.text(`SELECT id FROM payments WHERE tenant_id = $1 AND status = 'pending'`, f.tenantID)
	f.platform().refuseWhen("record.payment.status", shopSaysNo, becoming("completed"))
	f.tells(happening{
		what: "a refund somebody has given back by hand", entity: "Payment", record: owed, asSent: true, told: told("Payment", "completed"),
		do: f.clients().calls("markPendingRefundManual", map[string]any{"payment_id": owed, "reference": "T-101"}),
	})
	f.turnOff("record.payment.status")
}

// askedAhead: a till asks the rules that could refuse a sale or a return before
// anybody takes or gives back money, and nothing is written for it.
func (f counterFlow) askedAhead() {
	voucher := f.must("a gift card to sell", f.create(f.first, "Product", map[string]any{
		"name": "Birthday card", "sku": "G-" + uuid.NewString()[:8], "price": 50, "product_type": "gift_card", "track_inventory": false,
	}), http.StatusCreated).data["id"]
	asks := func(fields map[string]any) func() map[string]any {
		return func() map[string]any {
			return f.takes("the till asks", f.cashier.do(f.first, "checkSaleApproval", f.cart(f.cashier, fields))).data
		}
	}
	sale := f.sale(nil)
	refused := map[string]any{"blocked": true, "message": shopSaysNo}
	for _, c := range []struct {
		what, rule string
		when       map[string]string
		ask        func() map[string]any
		hears      map[string]any
	}{
		{"a sale by card", "record.sale.create", map[string]string{"payment_method": `"card"`}, asks(map[string]any{"payment_method": "card"}), refused},
		{"a sale in cash", "record.sale.create", map[string]string{"payment_method": `"card"`}, asks(nil), map[string]any{"blocked": nil, "required": false}},
		{"a sale of a gift card", "record.giftcard.create", map[string]string{"initial_balance": `> 40`}, asks(map[string]any{
			"items": []any{map[string]any{"product_id": voucher, "quantity": 1, "unit_price": 50, "is_gift_card": true}}, "subtotal": 50, "total": 50, "amount_received": 50,
		}), refused},
		{"a return", "record.return.create", map[string]string{"total": `> 50`}, func() map[string]any {
			return f.takes("the till asks", f.do(f.first, "validateReturn", map[string]any{
				"sale_id": sale, "reason": "Too big", "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1}},
			})).data
		}, map[string]any{"valid": false, "reason": shopSaysNo}},
	} {
		f.platform().refuseWhen(c.rule, shopSaysNo, c.when)
		f.keeps("a till that asks about "+c.what, func() {
			got := c.ask()
			for name, want := range c.hears {
				if got[name] != want {
					f.t.Errorf("a till that asks about %s reads %v as its %s, want %v", c.what, got[name], name, want)
				}
			}
		})
		f.turnOff(c.rule)
	}
}

// gaps: a table without a row for what happens decides nothing, so the shop
// opens, sells, gives money back and closes as it does without the rule.
func (f counterFlow) gaps() {
	for _, c := range []struct {
		key, reads, cell, answers, says string
		do                              func(late *flowCompany) answer
	}{
		{"pos.session.open", "opening_float", `> 5000`, "allowed", `false`, func(late *flowCompany) answer { return f.startShift(late, f.till(late), 100) }},
		{"pos.session.close", "shortage", `> 5000`, "variance_action", `"block"`, func(late *flowCompany) answer {
			return late.do(f.first, "sessionOperations", map[string]any{
				"action": "close_session", "session_id": f.open(late).session, "session_update": map[string]any{"closing_balance": 98},
			})
		}},
		{"pos.checkout.validate", "cart_total", `> 5000`, "valid", `false`, func(*flowCompany) answer { return f.ring(f.cashier, nil) }},
		{"pos.overring.policy", "amount", `> 5000`, "requires_manager_pin", `true`, func(*flowCompany) answer { return f.ring(f.cashier, f.off(8, true, nil)) }},
		{"pos.return.policy", "return_value", `> 5000`, "allowed", `false`, func(*flowCompany) answer {
			return f.givesBack(f.takes("a sale", f.ring(f.flowCompany, nil)).data["sale_id"], nil)
		}},
	} {
		f.put(c.key, rule{reads: []string{c.reads}, answers: []string{c.answers}, rows: [][]string{{c.cell, c.says}}})
		f.takes(c.key, c.do(f.as("cashier")))
		f.turnOff(c.key)
	}

	const promotions = "promotions.apply"
	_, over := f.running("Spring", map[string]any{"promotion_type": "percentage", "discount_value": 10})
	defer over()
	f.put(promotions, rule{reads: []string{"channel"}, answers: []string{"max_total_discount_pct"}, rows: [][]string{{`"web"`, `5`}}})
	f.gets("a cart at the till", nil, "Spring 10")
	f.turnOff(promotions)
}

func (f counterFlow) quotation(mail *mailbox) {
	drafted := f.takes("an enquiry that asks for a price", f.do(f.first, "convertEnquiry", map[string]any{"enquiry_id": f.clients().asks("Salma"), "quotation": true}))
	f.platform().heard("the quotation it gets", drafted.data["quotation_id"], told("Quotation", "created")...)

	quotation := f.must("a quotation", f.create(f.first, "Quotation", map[string]any{
		"customer_id": f.customer, "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": 100}},
	}), http.StatusCreated).data["id"]
	f.tells(happening{
		what: "a quotation that is sent", entity: "Quotation", record: quotation, asSent: true, rule: "record.quotation.status", when: becoming("sent"),
		do:   f.clients().calls("emailSalesDocument", map[string]any{"document": "quotation", "id": quotation, "to": "ada@test.local"}),
		told: []string{"quotation.sent to sent"},
	})
	if n := mail.to("ada@test.local"); n != 1 {
		f.t.Fatalf("the customer got %d mails, want the one that the rule let through", n)
	}
}

// receipt: one that a rule refuses is not sent, and one that could not be sent
// is taken back, so the cashier sends the original and no copy.
func (f counterFlow) receipt(mail *mailbox) {
	template := func(name string) func() {
		return func() {
			f.must("a receipt template", f.create(f.first, "ReceiptTemplate", map[string]any{"name": name, "is_default": true}), http.StatusCreated)
		}
	}
	template("Plain")()
	f.tellsOnly(template("Festive"), "ReceiptTemplate created", "ReceiptTemplate updated")

	receipt := map[string]any{"sale_id": f.sale(nil), "to": "grace@test.local"}
	send := func() answer { return f.cashier.do(f.first, "emailSaleReceipt", receipt) }
	f.refuses("a receipt by email", "record.receipt.create", map[string]string{"format": `"email"`}, send)
	mail.closed.Store(true)
	f.tellsOnly(func() { f.must("a receipt nobody takes", send(), http.StatusInternalServerError, http.StatusConflict) }, "Receipt created", "Receipt deleted")
	mail.closed.Store(false)
	f.tellsOnly(func() {
		if got := f.takes("a receipt by email", send()).data["receipt_type"]; got != "original" {
			f.t.Fatalf("the customer got a %v", got)
		}
	}, "Receipt created")
	if n := mail.to("grace@test.local"); n != 1 {
		f.t.Fatalf("the customer got %d mails, want 1", n)
	}
}

// step: a workflow carries out an action of these records.
func (f counterFlow) step() {
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	path := f.automation("/workflows")
	made := f.must("save a workflow", f.ask(http.MethodPost, f.first, path, map[string]any{
		"name": "A new contract starts at once", "trigger": "erp_event", "enabled": true,
		"nodes": []map[string]any{
			{"id": "trigger", "name": "A contract is made", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{input("eventName", "entity.created"), input("entityType", "B2bContract")}},
			{"id": "start", "name": "Start it", "type": "erp-record-action", "x": 420, "y": 160, "inputs": []map[string]any{
				input("entityType", "B2bContract"), input("entityId", "{{entity.id}}"), input("action", "activate"),
			}},
		},
		"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "start"}},
	}), http.StatusCreated)
	one := path + "/" + fmt.Sprint(made.data["id"])
	f.must("publish it", f.ask(http.MethodPost, f.first, one+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
	contract := f.contract(100)
	f.soon("the workflow starts the contract", func() bool { return f.read("B2bContract", contract)["status"] == "active" })
	f.must("delete it", f.ask(http.MethodDelete, f.first, one, nil), http.StatusOK, http.StatusNoContent)
}

// actions: a rule on what people do reads the record they do it to.
func (f counterFlow) actions() {
	contract, order, ticket := f.contract(900), f.order(3), fired(f.takes("a ticket", f.ticket("Bar", 4)()))
	f.takes("start the contract", f.do(f.first, "activateContract", map[string]any{"id": contract}))
	request := f.asked(true)
	shift := f.open(f.as("cashier")).session
	sold := f.sale(nil)
	for _, a := range []struct {
		function, field, cell string
		by                    *flowCompany
		payload               map[string]any
	}{
		{"updateKitchenTicketStatus", "guest_count", `> 3`, f.cashier, map[string]any{"ticket_id": ticket, "status": "ready"}},
		{"bumpKitchenTicket", "table_label", `"Bar"`, f.cashier, map[string]any{"ticket_id": ticket}},
		{"recallKitchenTicket", "status", `"served"`, f.cashier, map[string]any{"ticket_id": ticket}},
		{"takeOrderDeposit", "total", `> 200`, f.flowCompany, f.at(f.flowCompany, map[string]any{"sales_order_id": order, "amount": 20, "payment_method": "cash", "idempotency_key": uuid.NewString()})},
		{"createSalesDelivery", "total", `> 200`, f.flowCompany, map[string]any{"sales_order_id": order, "warehouse_id": f.warehouse, "lines": []any{map[string]any{"line": 0, "quantity": 1}}}},
		{"invoiceSalesOrder", "total", `> 200`, f.flowCompany, map[string]any{"sales_order_id": order, "warehouse_id": f.warehouse}},
		{"closeRmaRequest", "reason", `"Too big"`, f.manager, map[string]any{"id": request, "reason": "It never came"}},
		{"processReturn", "payment_method", `"cash"`, f.flowCompany, f.at(f.flowCompany, map[string]any{
			"sale_id": sold, "idempotency_key": uuid.NewString(), "reason": "Too big", "refund_method": "cash", "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1}},
		})},
		{"processVoidTransaction", "total", `100`, f.flowCompany, map[string]any{"sale_id": f.sale(nil), "reason": "Rung up twice"}},
		{"adjustRegisterCash", "opening_balance", `100`, f.flowCompany, f.at(f.flowCompany, map[string]any{"movement_type": "drop", "amount": 5, "reason": "To the safe", "idempotency_key": uuid.NewString()})},
		{"sessionOperations", "opening_balance", `100`, f.manager, map[string]any{"action": "force_close_session", "session_id": shift, "updates": map[string]any{"status": "force_closed", "notes": "Went home"}}},
		{"terminateContract", "contract_value", `> 500`, f.flowCompany, map[string]any{"id": contract, "reason": "They moved"}},
	} {
		do := func() answer { return a.by.do(f.first, a.function, a.payload) }
		f.refuses(a.function, "action."+a.function, map[string]string{a.field: a.cell}, do)
		f.takes(a.function+" without the rule", do())
	}
}

// members: the company's own price rule is told what a member gets, and it is
// given once.
func (f counterFlow) members() {
	const key = "pricing.resolve"
	tier := f.must("a membership", f.create(f.first, "MembershipTier", map[string]any{
		"name": "Friends", "status": "active", "period_months": 12, "price": 0, "discount_percent": 10,
	}), http.StatusCreated).data["id"]
	friend := f.buyer(nil)
	f.must("a member", f.create(f.first, "Member", map[string]any{"customer_id": friend, "membership_tier_id": tier, "status": "active"}), http.StatusCreated)
	pays := func(what string, want float64) {
		f.t.Helper()
		got := f.takes(what, f.do(f.first, "resolvePrice", map[string]any{"product_id": f.lamp, "customer_id": friend, "quantity": 1, "channel": "pos"}))
		if price, _ := conv.AsFloat64(got.data["final_price"]); price != want {
			f.t.Fatalf("%s: a member pays %v, want %v", what, got.data["final_price"], want)
		}
		f.takes(what+", at the till", f.ring(f.cashier, map[string]any{
			"customer_id": friend, "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": want}}, "subtotal": want, "total": want, "amount_received": want,
		}))
	}
	pays("without a rule", 90)
	for what, answers := range map[string][]string{
		"a rule that leaves the price as it is": {``, `base_price`, `"list"`, ``},
		"a rule that takes the discount off":    {``, `base_price * (100 - member_discount_pct) / 100`, `"friends"`, `false`},
	} {
		f.put(key, rule{reads: []string{"member_discount_pct"}, answers: []string{"unit_price", "price_source", "customer_discount"}, rows: [][]string{answers}})
		pays(what, 90)
	}
	f.turnOff(key)

	f.exec(`UPDATE members SET expires_at = CURRENT_DATE - 10 WHERE customer_id = $1`, friend)
	pays("a membership that is over", 100)
	f.put(tierKey, rule{reads: []string{"days_expired"}, answers: []string{"qualified_tier", "discount_pct", "renewal_allowed", "grace_days"}, rows: [][]string{{``, ``, ``, ``, `30`}}})
	pays("a membership in the days of grace of the company's rule", 90)
	f.turnOff(tierKey)
}

// account: what a customer buys at the till on account falls due by the terms
// the company's own rule gives.
func (f counterFlow) account() {
	const key = "finance.payment_terms"
	builder := f.buyer(map[string]any{"allow_credit": true, "credit_limit": 1000})
	due := func() string {
		f.t.Helper()
		sale := f.sale(map[string]any{"customer_id": builder, "payment_method": "account_credit", "amount_to_account": 100, "amount_received": 0})
		return f.text(`SELECT COALESCE(payment_terms, '') || ' ' || COALESCE((due_at::date - invoice_date::date)::text, 'never') FROM invoices WHERE sale_id = $1`, sale)
	}
	before := due()
	f.put(key, rule{reads: []string{"invoice_total"}, answers: []string{"due_days", "payment_terms_label"}, rows: [][]string{{`> 50`, `45`, `""`}, {``, `0`, `""`}}})
	if got := due(); got != "net_45 45" {
		f.t.Fatalf("under the rule the sale falls due as %q", got)
	}
	f.turnOff(key)
	if got := due(); got != before {
		f.t.Fatalf("after the rule the sale falls due as %q, and %q before it", got, before)
	}
}

// creditNote: a return request that ends in a credit note of an invoice waits
// for the person the company's credit note rule asks for.
func (f counterFlow) creditNote() {
	const key = "finance.credit_note_policy"
	invoice := f.must("an invoice", f.clerk.create(f.first, "Invoice", map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": f.customer, "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": 100}},
	}), http.StatusCreated).data["id"]
	request := f.takes("a return request", f.clerk.do(f.first, "createRmaFromDocument", map[string]any{
		"invoice_id": invoice, "reason": "Too big", "lines": []any{map[string]any{"line": 0, "quantity": 1}},
	})).data["id"]
	f.takes("submit it", f.clerk.do(f.first, "submitRmaRequest", map[string]any{"id": request}))
	f.takes("approve it", f.manager.do(f.first, "approveRmaRequest", map[string]any{"id": request}))
	f.takes("it arrives", f.clerk.do(f.first, "receiveRmaRequest", f.arrives(request)))
	f.put(key, rule{reads: []string{"credit_amount"}, answers: []string{"allowed", "requires_approval", "reason"}, rows: [][]string{{`>= 50`, `true`, `true`, `"From 50 on a second person looks"`}, {``, `true`, `false`, `""`}}})
	settle := func(who *flowCompany) answer {
		return who.do(f.first, "settleRmaRequest", map[string]any{"id": request, "outcome": "credit_note"})
	}
	f.keeps("a clerk who may not settle it", func() {
		f.because(key, f.says("the clerk settles it", settle(f.clerk), http.StatusUnprocessableEntity,
			"This credit note needs a supervisor: From 50 on a second person looks. Ask a manager to settle this return request"))
	})
	f.takes("a manager settles it", settle(f.manager))
	f.turnOff(key)
}
