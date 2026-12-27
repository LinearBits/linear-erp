package onlinepay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

var (
	testKey     = "sk_test_" + strings.Repeat("2", 20) + "0000"
	testSecret  = "whsec_" + strings.Repeat("A", 24)
	otherSecret = "whsec_" + strings.Repeat("B", 24)
)

const (
	testSession = "cs_test_a1b2c3d4e5f6g7h8"
	testPayment = "pi_3FakeIntent000001"
)

// fakeStripe answers the calls the client makes and keeps them.
type fakeStripe struct {
	calls  []*http.Request
	bodies []url.Values
	answer func(r *http.Request, form url.Values) (int, string)
}

func (f *fakeStripe) Do(_ context.Context, r *http.Request) (*http.Response, error) {
	form := url.Values{}
	if r.Body != nil {
		raw, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(raw))
	}
	f.calls, f.bodies = append(f.calls, r), append(f.bodies, form)
	status, body := f.answer(r, form)
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func sign(payload []byte, secret string, at time.Time) http.Header {
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "." + string(payload)))
	return http.Header{"Stripe-Signature": {"t=" + stamp + ",v1=" + hex.EncodeToString(mac.Sum(nil))}}
}

func TestStripeSignature(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	payload := []byte(`{"id":"evt_1FakeEvent0001","type":"ping"}`)
	good := sign(payload, testSecret, now).Get("Stripe-Signature")
	stamp := strconv.FormatInt(now.Unix(), 10)

	cases := []struct {
		name    string
		payload []byte
		header  string
		secret  string
		now     time.Time
		ok      bool
	}{
		{"good", payload, good, testSecret, now, true},
		{"just inside the tolerance", payload, good, testSecret, now.Add(stripeTolerance), true},
		{"another company's secret", payload, good, otherSecret, now, false},
		{"body changed", append([]byte(" "), payload...), good, testSecret, now, false},
		{"stale", payload, good, testSecret, now.Add(stripeTolerance + time.Second), false},
		{"from the future", payload, good, testSecret, now.Add(-stripeTolerance - time.Second), false},
		{"no header", payload, "", testSecret, now, false},
		{"no secret", payload, good, "", now, false},
		{"no stamp", payload, strings.TrimPrefix(good, "t="+stamp+","), testSecret, now, false},
		{"signature is not hex", payload, "t=" + stamp + ",v1=zz", testSecret, now, false},
		{"old scheme only", payload, strings.Replace(good, "v1=", "v0=", 1), testSecret, now, false},
		{"second signature matches", payload, strings.Replace(good, ",v1=", ",v1=00ff,v1=", 1), testSecret, now, true},
	}
	for _, c := range cases {
		err := verifyStripeSignature(c.payload, c.header, c.secret, c.now, stripeTolerance)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok = %v", c.name, err, c.ok)
		}
		if err != nil && !errors.Is(err, ErrSignature) {
			t.Errorf("%s: err = %v, want ErrSignature", c.name, err)
		}
	}
}

func TestStripeMinorUnits(t *testing.T) {
	stripe := NewStripe(nil, "")
	cases := []struct {
		amount, currency string
		want             int64
	}{
		{"114", "EGP", 11400},
		{"114.5", "egp", 11450},
		{"0.5", "USD", 50},
		{"1999.99", "EUR", 199999},
		{"500", "JPY", 500},
		{"1200", "KRW", 1200},
		{"12.5", "KWD", 12500},
		{"3.45", "BHD", 3450},
		{"999999.99", "USD", 99_999_999},
	}
	for _, c := range cases {
		got, err := stripe.Minor(decimal.RequireFromString(c.amount), c.currency)
		if err != nil || got != c.want {
			t.Errorf("Minor(%s %s) = %d, %v; want %d", c.amount, c.currency, got, err, c.want)
		}
		if back := stripe.Major(got, c.currency); !back.Equal(decimal.RequireFromString(c.amount)) {
			t.Errorf("Major(%d %s) = %s, want %s", got, c.currency, back, c.amount)
		}
	}
	refused := []struct{ amount, currency, why string }{
		{"114.005", "EGP", "more decimals"},
		{"500.5", "JPY", "more decimals"},
		{"12.345", "KWD", "two decimals only"},
		{"0", "USD", "outside"},
		{"-5", "USD", "outside"},
		{"1000000", "USD", "outside"},
		{"0.49", "USD", "below the least"},
		{"49", "JPY", "below the least"},
		{"100", "ISK", "cannot be paid online"},
		{"100", "UGX", "cannot be paid online"},
		{"100", "", "not known"},
		{"100", "EURO", "not known"},
	}
	for _, c := range refused {
		_, err := stripe.Minor(decimal.RequireFromString(c.amount), c.currency)
		if _, ok := errors.AsType[*NotChargeable](err); !ok || !strings.Contains(err.Error(), c.why) {
			t.Errorf("Minor(%s %s) err = %v, want one about %q", c.amount, c.currency, err, c.why)
		}
	}
}

func TestStripeKeyForms(t *testing.T) {
	stripe := NewStripe(nil, "")
	for key, live := range map[string]bool{
		testKey: false, "rk_test_" + strings.Repeat("2", 20): false, "sk_live_" + strings.Repeat("2", 20) + "0000": true, "rk_live_" + strings.Repeat("2", 20): true,
	} {
		info, err := stripe.CheckKey(key)
		if err != nil || info.Live != live {
			t.Errorf("CheckKey(%s) = %+v, %v; want live=%v", key[:8], info, err, live)
		}
	}
	for _, key := range []string{"pk_test_" + strings.Repeat("1", 20) + "0000", testSecret, "sk_test_short", "hello", "sk_prod_51FakeKeyForTestsOnly0000", testKey + " x"} {
		if _, err := stripe.CheckKey(key); err == nil {
			t.Errorf("CheckKey accepted %q", key)
		}
	}
	if err := stripe.CheckWebhookSecret(testSecret); err != nil {
		t.Errorf("CheckWebhookSecret: %v", err)
	}
	for _, secret := range []string{testKey, "whsec_", "secret"} {
		if stripe.CheckWebhookSecret(secret) == nil {
			t.Errorf("CheckWebhookSecret accepted %q", secret)
		}
	}
}

func sessionJSON(status, paymentStatus, intent string) string {
	payment := "null"
	if intent != "" {
		payment = `"` + intent + `"`
	}
	return `{"id":"` + testSession + `","object":"checkout.session","url":"https://checkout.stripe.com/c/pay/` + testSession + `",` +
		`"status":"` + status + `","payment_status":"` + paymentStatus + `","payment_intent":` + payment + `,` +
		`"amount_total":11400,"currency":"egp","expires_at":1800003600,"client_reference_id":"attempt-1"}`
}

func TestStripeCreateCheckoutAsksForAHostedPaymentPage(t *testing.T) {
	fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, sessionJSON("open", "unpaid", "") }}
	stripe := NewStripe(fake, "https://stripe.test")
	expires := time.Unix(1_800_003_600, 0)
	got, err := stripe.CreateCheckout(context.Background(), testKey, CheckoutRequest{
		Key: "attempt-1", AmountMinor: 11400, Currency: "EGP", Description: "Invoice INV-7",
		SuccessURL: "https://shop.example.com/erp/shared?pay=done", CancelURL: "https://shop.example.com/erp/shared?pay=back", ExpiresAt: expires,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != testSession || got.State != CheckoutOpen || got.AmountMinor != 11400 || got.Currency != "EGP" ||
		got.Reference != "attempt-1" || !strings.HasPrefix(got.URL, "https://checkout.stripe.com/") || !got.ExpiresAt.Equal(expires) {
		t.Fatalf("checkout = %+v", got)
	}
	call, form := fake.calls[0], fake.bodies[0]
	if call.Method != http.MethodPost || call.URL.String() != "https://stripe.test/v1/checkout/sessions" ||
		call.Header.Get("Authorization") != "Bearer "+testKey || call.Header.Get("Idempotency-Key") != "checkout-attempt-1" {
		t.Fatalf("call = %s %s %v", call.Method, call.URL, call.Header)
	}
	for field, want := range map[string]string{
		"mode": "payment", "client_reference_id": "attempt-1", "line_items[0][quantity]": "1",
		"line_items[0][price_data][currency]": "egp", "line_items[0][price_data][unit_amount]": "11400",
		"line_items[0][price_data][product_data][name]": "Invoice INV-7",
		"success_url": "https://shop.example.com/erp/shared?pay=done", "cancel_url": "https://shop.example.com/erp/shared?pay=back",
		"expires_at": "1800003600", "payment_intent_data[metadata][attempt]": "attempt-1",
	} {
		if form.Get(field) != want {
			t.Errorf("form %s = %q, want %q", field, form.Get(field), want)
		}
	}
	// The payer types the card on Stripe's page: nothing about a card is sent.
	for field := range form {
		if strings.Contains(field, "card") || strings.Contains(field, "payment_method_data") {
			t.Errorf("the request carries %s", field)
		}
	}
}

func TestStripeCreateCheckoutRefusesAnotherAmountOrNoPage(t *testing.T) {
	req := CheckoutRequest{Key: "a", AmountMinor: 11400, Currency: "EGP", ExpiresAt: time.Unix(1_800_003_600, 0)}
	for name, body := range map[string]string{
		"another amount":   strings.Replace(sessionJSON("open", "unpaid", ""), "11400", "1140", 1),
		"another currency": strings.Replace(sessionJSON("open", "unpaid", ""), `"egp"`, `"usd"`, 1),
		"a page not https": strings.Replace(sessionJSON("open", "unpaid", ""), "https://checkout", "http://checkout", 1),
		"not a session":    `{"id":"` + testSession + `","object":"payment_link"}`,
	} {
		fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, body }}
		if got, err := NewStripe(fake, "").CreateCheckout(context.Background(), testKey, req); err == nil {
			t.Errorf("%s: accepted %+v", name, got)
		}
	}
}

func TestStripeErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		check  func(error) bool
	}{
		{401, `{"error":{"message":"Invalid API Key provided: sk_test_****0000"}}`, func(err error) bool { return errors.Is(err, ErrKeyRefused) }},
		{403, `{"error":{"message":"no permission"}}`, func(err error) bool { return errors.Is(err, ErrKeyPermission) }},
		{409, `{"error":{"code":"idempotency_key_in_use"}}`, func(err error) bool { return errors.Is(err, ErrBusy) }},
		{400, `{"error":{"code":"amount_too_small","message":"Amount must be at least 50 cents"}}`, func(err error) bool {
			pe, ok := errors.AsType[*ProviderError](err)
			return ok && pe.Status == 400 && pe.Code == "amount_too_small" && strings.Contains(pe.Message, "at least")
		}},
		{500, `oops`, func(err error) bool { _, ok := errors.AsType[*ProviderError](err); return ok }},
	}
	for _, c := range cases {
		fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return c.status, c.body }}
		err := NewStripe(fake, "").Verify(context.Background(), testKey)
		if err == nil || !c.check(err) {
			t.Errorf("status %d: err = %v", c.status, err)
		}
		if err != nil && strings.Contains(err.Error(), testKey) {
			t.Errorf("status %d: the error quotes the key", c.status)
		}
	}
	fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, `{"object":"list"}` }}
	if err := NewStripe(fake, "").Verify(context.Background(), testKey); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got := fake.calls[0]; got.Method != http.MethodGet || got.URL.Path != "/v1/checkout/sessions" || got.URL.Host != "api.stripe.com" {
		t.Fatalf("Verify called %s %s", got.Method, got.URL)
	}
}

func TestStripeCheckoutStates(t *testing.T) {
	cases := []struct {
		status, paymentStatus, intent string
		want                          CheckoutState
	}{
		{"open", "unpaid", "", CheckoutOpen},
		{"complete", "paid", testPayment, CheckoutPaid},
		{"complete", "unpaid", testPayment, CheckoutProcessing},
		{"complete", "no_payment_required", "", CheckoutFailed},
		{"expired", "unpaid", "", CheckoutExpired},
	}
	for _, c := range cases {
		fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) {
			return 200, sessionJSON(c.status, c.paymentStatus, c.intent)
		}}
		got, err := NewStripe(fake, "").Checkout(context.Background(), testKey, testSession)
		if err != nil || got.State != c.want || got.PaymentID != c.intent {
			t.Errorf("%s/%s: %+v, %v; want %s", c.status, c.paymentStatus, got, err, c.want)
		}
	}
	for name, body := range map[string]string{
		"paid without a payment": sessionJSON("complete", "paid", ""),
		"unknown state":          sessionJSON("pending", "unpaid", ""),
		"another session":        strings.Replace(sessionJSON("open", "unpaid", ""), testSession, "cs_test_zzzzzzzzzzzz", 1),
		"odd payment id":         sessionJSON("complete", "paid", "../../v1/refunds"),
	} {
		fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, body }}
		if got, err := NewStripe(fake, "").Checkout(context.Background(), testKey, testSession); err == nil {
			t.Errorf("%s: accepted %+v", name, got)
		}
	}
	fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, "{}" }}
	if _, err := NewStripe(fake, "").Checkout(context.Background(), testKey, "../refunds"); err == nil || len(fake.calls) != 0 {
		t.Fatalf("an id of another form was sent on: err=%v calls=%d", err, len(fake.calls))
	}
}

func TestStripeExpireCheckout(t *testing.T) {
	fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, sessionJSON("expired", "unpaid", "") }}
	if err := NewStripe(fake, "").ExpireCheckout(context.Background(), testKey, testSession); err != nil {
		t.Fatal(err)
	}
	if got := fake.calls[0]; got.Method != http.MethodPost || got.URL.Path != "/v1/checkout/sessions/"+testSession+"/expire" {
		t.Fatalf("called %s %s", got.Method, got.URL)
	}
	fake.answer = func(*http.Request, url.Values) (int, string) {
		return 200, sessionJSON("complete", "paid", testPayment)
	}
	if err := NewStripe(fake, "").ExpireCheckout(context.Background(), testKey, testSession); err == nil {
		t.Fatal("a session that was not ended counted as ended")
	}
	fake.answer = func(*http.Request, url.Values) (int, string) {
		return 400, `{"error":{"message":"Only Checkout Sessions with a status in [\"open\"] can be expired."}}`
	}
	if err := NewStripe(fake, "").ExpireCheckout(context.Background(), testKey, testSession); err == nil {
		t.Fatal("a refusal counted as ended")
	}
}

func TestStripeRefund(t *testing.T) {
	fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) {
		return 200, `{"id":"re_1FakeRefund","amount":5000,"currency":"egp","status":"succeeded"}`
	}}
	stripe := NewStripe(fake, "")
	got, err := stripe.Refund(context.Background(), testKey, RefundRequest{Key: "order-9", PaymentID: testPayment, AmountMinor: 5000})
	if err != nil || got.ID != "re_1FakeRefund" || got.AmountMinor != 5000 || got.Currency != "EGP" {
		t.Fatalf("refund = %+v, %v", got, err)
	}
	if form := fake.bodies[0]; form.Get("payment_intent") != testPayment || form.Get("amount") != "5000" ||
		fake.calls[0].Header.Get("Idempotency-Key") != "refund-order-9" || fake.calls[0].URL.Path != "/v1/refunds" {
		t.Fatalf("refund asked with %v %v", form, fake.calls[0].Header)
	}
	if _, err := stripe.Refund(context.Background(), testKey, RefundRequest{Key: "k", PaymentID: "ch_3FakeCharge0001"}); err != nil {
		t.Fatal(err)
	}
	if form := fake.bodies[1]; form.Get("charge") != "ch_3FakeCharge0001" || form.Has("amount") || form.Has("payment_intent") {
		t.Fatalf("a full refund of a charge asked with %v", form)
	}
	for _, bad := range []RefundRequest{{Key: "", PaymentID: testPayment}, {Key: "k", PaymentID: "x"}, {Key: "k", PaymentID: testPayment, AmountMinor: -1}} {
		if _, err := stripe.Refund(context.Background(), testKey, bad); err == nil {
			t.Errorf("refund accepted %+v", bad)
		}
	}
	fake.answer = func(*http.Request, url.Values) (int, string) { return 200, `{"id":"re_1","status":"failed"}` }
	var refused *ProviderError
	if _, err := stripe.Refund(context.Background(), testKey, RefundRequest{Key: "k2", PaymentID: testPayment}); !errors.As(err, &refused) {
		t.Fatalf("a failed refund: %v, want a refusal", err)
	}
	fake.answer = func(*http.Request, url.Values) (int, string) {
		return 400, `{"error":{"type":"invalid_request_error","message":"Refund amount ($20.00) is greater than unrefunded amount on charge ($10.00)"}}`
	}
	if _, err := stripe.Refund(context.Background(), testKey, RefundRequest{Key: "k4", PaymentID: testPayment}); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("more than what is left: %v", err)
	}
	fake.answer = func(*http.Request, url.Values) (int, string) {
		return 400, `{"error":{"code":"charge_already_refunded","message":"Charge has already been refunded."}}`
	}
	if _, err := stripe.Refund(context.Background(), testKey, RefundRequest{Key: "k3", PaymentID: testPayment}); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("money that is back already: %v", err)
	}
}

func eventJSON(id, kind, object string) []byte {
	return []byte(`{"id":"` + id + `","object":"event","type":"` + kind + `","data":{"object":` + object + `}}`)
}

func TestStripeParseWebhookEvents(t *testing.T) {
	stripe, now := NewStripe(nil, ""), time.Unix(1_800_000_000, 0)
	cases := []struct {
		kind, object string
		want         EventKind
		state        CheckoutState
	}{
		{"checkout.session.completed", sessionJSON("complete", "paid", testPayment), EventCheckout, CheckoutPaid},
		{"checkout.session.completed", sessionJSON("complete", "unpaid", testPayment), EventCheckout, CheckoutProcessing},
		{"checkout.session.async_payment_succeeded", sessionJSON("complete", "paid", testPayment), EventCheckout, CheckoutPaid},
		{"checkout.session.async_payment_failed", sessionJSON("complete", "unpaid", testPayment), EventCheckout, CheckoutFailed},
		{"checkout.session.expired", sessionJSON("expired", "unpaid", ""), EventCheckout, CheckoutExpired},
		{"customer.created", `{"id":"cus_1","object":"customer"}`, EventOther, ""},
	}
	for i, c := range cases {
		payload := eventJSON("evt_1FakeEvent000"+strconv.Itoa(i), c.kind, c.object)
		event, err := stripe.ParseWebhook(payload, sign(payload, testSecret, now), testSecret, now)
		if err != nil || event.Kind != c.want || event.Type != c.kind {
			t.Errorf("%s: %+v, %v", c.kind, event, err)
			continue
		}
		if c.want == EventCheckout && (event.Checkout == nil || event.Checkout.State != c.state || event.Checkout.ID != testSession ||
			event.Checkout.AmountMinor != 11400 || event.Checkout.Currency != "EGP" || event.Checkout.Reference != "attempt-1") {
			t.Errorf("%s: checkout = %+v, want state %s", c.kind, event.Checkout, c.state)
		}
	}

	refund := eventJSON("evt_1FakeRefundEvent", "charge.refunded",
		`{"id":"ch_3FakeCharge0001","object":"charge","payment_intent":"`+testPayment+`","amount":11400,"amount_refunded":4000,"currency":"egp"}`)
	event, err := stripe.ParseWebhook(refund, sign(refund, testSecret, now), testSecret, now)
	if err != nil || event.Kind != EventRefund || event.PaymentID != testPayment || event.RefundedMinor != 4000 || event.Currency != "EGP" {
		t.Fatalf("refund event = %+v, %v", event, err)
	}
	expanded := eventJSON("evt_1FakeRefundEvent", "charge.refunded",
		`{"id":"ch_3FakeCharge0001","payment_intent":{"id":"`+testPayment+`"},"amount_refunded":11400,"currency":"egp"}`)
	if event, err = stripe.ParseWebhook(expanded, sign(expanded, testSecret, now), testSecret, now); err != nil || event.PaymentID != testPayment {
		t.Fatalf("refund of an expanded payment = %+v, %v", event, err)
	}
	direct := eventJSON("evt_1FakeRefundEvent", "charge.refunded", `{"id":"ch_3FakeCharge0001","payment_intent":null,"amount_refunded":100,"currency":"usd"}`)
	if event, err = stripe.ParseWebhook(direct, sign(direct, testSecret, now), testSecret, now); err != nil || event.PaymentID != "ch_3FakeCharge0001" {
		t.Fatalf("refund of a charge without an intent = %+v, %v", event, err)
	}
}

func TestStripeParseWebhookRefusals(t *testing.T) {
	stripe, now := NewStripe(nil, ""), time.Unix(1_800_000_000, 0)
	paid := eventJSON("evt_1FakeEvent0001", "checkout.session.completed", sessionJSON("complete", "paid", testPayment))

	// Signed for another company: nothing of the message is read.
	if event, err := stripe.ParseWebhook(paid, sign(paid, otherSecret, now), testSecret, now); !errors.Is(err, ErrSignature) || event != nil {
		t.Fatalf("another company's signature: %+v, %v", event, err)
	}
	if _, err := stripe.ParseWebhook(paid, sign(paid, testSecret, now.Add(-time.Hour)), testSecret, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("a stale message: %v", err)
	}
	if _, err := stripe.ParseWebhook(paid, http.Header{}, testSecret, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("an unsigned message: %v", err)
	}
	for name, payload := range map[string][]byte{
		"not json":           []byte(`hello`),
		"no event id":        eventJSON("", "checkout.session.completed", sessionJSON("complete", "paid", testPayment)),
		"odd event id":       eventJSON("1; DROP", "checkout.session.completed", sessionJSON("complete", "paid", testPayment)),
		"paid, no payment":   eventJSON("evt_1FakeEvent0001", "checkout.session.completed", sessionJSON("complete", "paid", "")),
		"not a session":      eventJSON("evt_1FakeEvent0001", "checkout.session.completed", `{"id":"x","object":"charge"}`),
		"refund of nothing":  eventJSON("evt_1FakeEvent0001", "charge.refunded", `{"id":"ch_3FakeCharge0001","amount_refunded":0}`),
		"refund, no payment": eventJSON("evt_1FakeEvent0001", "charge.refunded", `{"id":"","amount_refunded":5}`),
	} {
		event, err := stripe.ParseWebhook(payload, sign(payload, testSecret, now), testSecret, now)
		if err == nil || errors.Is(err, ErrSignature) {
			t.Errorf("%s: %+v, %v; want a refusal that is not about the signature", name, event, err)
		}
	}
}

func TestStripePaymentURL(t *testing.T) {
	stripe := NewStripe(nil, "")
	if got := stripe.PaymentURL(testPayment, true); got != "https://dashboard.stripe.com/payments/"+testPayment {
		t.Errorf("live = %s", got)
	}
	if got := stripe.PaymentURL(testPayment, false); got != "https://dashboard.stripe.com/test/payments/"+testPayment {
		t.Errorf("test = %s", got)
	}
	if got := stripe.PaymentURL("javascript:alert(1)", true); got != "" {
		t.Errorf("an odd id made the link %s", got)
	}
}

func TestReturnable(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://shop.example.com/erp/shared":         true,
		"http://localhost:4321/erp/shared":            true,
		"http://127.0.0.1:4321/erp/my/abc":            true,
		"http://shop.example.com/erp/shared":          false,
		"https://shop.example.com/erp/shared#token":   false,
		"https://shop.example.com/erp/shared?token=1": false,
		"https://user:pw@shop.example.com/erp/shared": false,
		"javascript:alert(1)":                         false,
		"/erp/shared":                                 false,
		"":                                            false,
	} {
		if got := returnable(raw); got != want {
			t.Errorf("returnable(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestStripePinsAPIVersionHeader(t *testing.T) {
	fake := &fakeStripe{
		answer: func(r *http.Request, _ url.Values) (int, string) {
			if got := r.Header.Get("Stripe-Version"); got != StripeAPIVersion {
				t.Errorf("Stripe-Version = %q, want %q", got, StripeAPIVersion)
			}
			return http.StatusOK, `{"id":"` + testSession + `","object":"checkout.session","status":"open","payment_status":"unpaid","amount_total":1000,"currency":"usd","url":"https://checkout.stripe.com/pay/test"}`
		},
	}
	stripe := NewStripe(fake, "https://stripe.test")
	if _, err := stripe.Checkout(context.Background(), testKey, testSession); err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if len(fake.calls) != 1 || !strings.Contains(fake.calls[0].URL.RawQuery, "payment_intent.latest_charge.balance_transaction") {
		t.Fatalf("expected balance_transaction expand on Checkout GET, got %+v", fake.calls)
	}
}

func TestStripeParsesRefundFailedWebhookAndExpandedFee(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	stripe := NewStripe(nil, "")
	for _, eventType := range []string{"charge.refund.updated", "refund.failed"} {
		payload := []byte(`{"id":"evt_1FailEvent0001","type":"` + eventType + `","data":{"object":{"id":"re_1Fail","payment_intent":"` + testPayment + `","amount":500,"currency":"usd","status":"failed","failure_reason":"expired_or_canceled_card"}}}`)
		ev, err := stripe.ParseWebhook(payload, sign(payload, testSecret, now), testSecret, now)
		if err != nil {
			t.Fatalf("%s parse error: %v", eventType, err)
		}
		if ev.Kind != EventRefundFailed || ev.RefundID != "re_1Fail" || ev.PaymentID != testPayment || ev.RefundedMinor != 500 || ev.FailureReason != "expired_or_canceled_card" {
			t.Fatalf("%s unexpected event: %+v", eventType, ev)
		}
	}
	// Non-failed status stays EventOther.
	okPayload := []byte(`{"id":"evt_1SuccEvent0001","type":"charge.refund.updated","data":{"object":{"id":"re_1Ok","payment_intent":"` + testPayment + `","amount":500,"currency":"usd","status":"succeeded"}}}`)
	ev, err := stripe.ParseWebhook(okPayload, sign(okPayload, testSecret, now), testSecret, now)
	if err != nil || ev.Kind != EventOther {
		t.Fatalf("succeeded update should be EventOther, got %+v err=%v", ev, err)
	}
}
