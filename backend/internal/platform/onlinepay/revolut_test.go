package onlinepay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

type revolutFakeEgress struct {
	status int
	body   string
	calls  []*http.Request
	bodies []string
}

func (f *revolutFakeEgress) Do(_ context.Context, req *http.Request) (*http.Response, error) {
	f.calls = append(f.calls, req)
	if req.Body != nil {
		raw, _ := io.ReadAll(req.Body)
		f.bodies = append(f.bodies, string(raw))
	} else {
		f.bodies = append(f.bodies, "")
	}
	return &http.Response{
		StatusCode: f.status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(f.body)),
	}, nil
}

const (
	testRevolutSandboxKey = "sk_sandbox_RevolutTestKey00000001"
	testRevolutLiveKey    = "sk_rev_prod_RevolutLiveKey00000001"
	testRevolutSecret     = "wsk_RevolutSigningSecretForTests01"
	testRevolutOrderID    = "9fc01989-3f61-4484-a5d9-ffe768531be9"
	testRevolutRefundID   = "6a1353a8-3054-40ee-ab39-97a11e4c5f2a"
)

func signRevolut(payload []byte, secret string, at time.Time) http.Header {
	stamp := strconv.FormatInt(at.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v1."))
	mac.Write([]byte(stamp))
	mac.Write([]byte{'.'})
	mac.Write(payload)
	h := http.Header{}
	h.Set("Revolut-Request-Timestamp", stamp)
	h.Set("Revolut-Signature", "v1="+hex.EncodeToString(mac.Sum(nil)))
	return h
}

func TestRevolutCheckKeyAndWebhookSecret(t *testing.T) {
	rev := NewRevolut(nil, "", "")

	cases := []struct {
		key  string
		ok   bool
		live bool
	}{
		{testRevolutSandboxKey, true, false},
		{"sk_rev_test_1234567890abcd", true, false},
		{testRevolutLiveKey, true, true},
		{"sk_live_1234567890abcd", true, true},
		{"sk_test_1234567890abcd", false, false},
		{"rk_live_1234567890abcd", false, false},
		{"pk_sandbox_1234567890abcd", false, false},
		{testRevolutSecret, false, false},
		{"whsec_1234567890abcdef12", false, false},
		{"not-a-key", false, false},
	}
	for _, tc := range cases {
		info, err := rev.CheckKey(tc.key)
		if (err == nil) != tc.ok {
			t.Errorf("CheckKey(%q): err=%v, want ok=%v", tc.key, err, tc.ok)
		}
		if err == nil && info.Live != tc.live {
			t.Errorf("CheckKey(%q): live=%v, want %v", tc.key, info.Live, tc.live)
		}
	}

	plain := "sk_1234567890ABCdefGHIjklMNOpqrSTU_1234567890-Ab_cde"
	if info, err := rev.CheckKey(plain); err != nil || !info.ModeUnknown {
		t.Fatalf("a key without its mode: %+v, %v", info, err)
	}

	if err := rev.CheckWebhookSecret(testRevolutSecret); err != nil {
		t.Fatalf("CheckWebhookSecret valid: %v", err)
	}
	if err := rev.CheckWebhookSecret("whsec_not_revolut_secret"); err == nil {
		t.Fatalf("CheckWebhookSecret accepted Stripe whsec_")
	}
	if err := rev.CheckWebhookSecret("wsk_short"); err == nil {
		t.Fatalf("CheckWebhookSecret accepted too-short secret")
	}
}

func TestRevolutMinorAndMajor(t *testing.T) {
	rev := NewRevolut(nil, "", "")

	minor, err := rev.Minor(decimal.RequireFromString("114.50"), "EUR")
	if err != nil || minor != 11450 {
		t.Fatalf("Minor EUR: got %d, %v", minor, err)
	}
	if got := rev.Major(11450, "EUR"); !got.Equal(decimal.RequireFromString("114.50")) {
		t.Fatalf("Major EUR: got %s", got)
	}

	jpy, err := rev.Minor(decimal.RequireFromString("500"), "JPY")
	if err != nil || jpy != 500 {
		t.Fatalf("Minor JPY: got %d, %v", jpy, err)
	}
	if got := rev.Major(500, "JPY"); !got.Equal(decimal.RequireFromString("500")) {
		t.Fatalf("Major JPY: got %s", got)
	}

	kwd, err := rev.Minor(decimal.RequireFromString("12.345"), "KWD")
	if err != nil || kwd != 12345 {
		t.Fatalf("Minor KWD: got %d, %v", kwd, err)
	}
	if got := rev.Major(12345, "KWD"); !got.Equal(decimal.RequireFromString("12.345")) {
		t.Fatalf("Major KWD: got %s", got)
	}

	for _, bad := range []struct {
		amt string
		cur string
	}{
		{"0", "USD"},
		{"-1.00", "USD"},
		{"1.005", "USD"},
		{"1000000.00", "USD"},
		{"10.00", "US"},
	} {
		if _, err := rev.Minor(decimal.RequireFromString(bad.amt), bad.cur); err == nil {
			t.Errorf("Minor(%s, %s): want error", bad.amt, bad.cur)
		}
	}
}

func TestRevolutVerifyRoutesSandboxAndLive(t *testing.T) {
	fake := &revolutFakeEgress{status: http.StatusOK, body: `[]`}
	rev := NewRevolut(fake, "", "")

	if err := rev.Verify(context.Background(), testRevolutSandboxKey); err != nil {
		t.Fatalf("Verify sandbox: %v", err)
	}
	if got := fake.calls[0]; got.URL.Host != "sandbox-merchant.revolut.com" || got.URL.Path != "/api/orders" || got.Header.Get("Revolut-Api-Version") != RevolutAPIVersion {
		t.Fatalf("unexpected sandbox call: %s %s version=%s", got.Method, got.URL, got.Header.Get("Revolut-Api-Version"))
	}

	if err := rev.Verify(context.Background(), testRevolutLiveKey); err != nil {
		t.Fatalf("Verify live: %v", err)
	}
	if got := fake.calls[1]; got.URL.Host != "merchant.revolut.com" {
		t.Fatalf("unexpected live host: %s", got.URL.Host)
	}
	plain := "sk_1234567890ABCdefGHIjklMNOpqrSTU_1234567890-Ab_cde"
	for i, live := range []bool{false, true} {
		if err := rev.Verify(context.Background(), rev.KeyWithMode(plain, live)); err != nil {
			t.Fatal(err)
		}
		got, host := fake.calls[2+i], map[bool]string{false: "sandbox-merchant.revolut.com", true: "merchant.revolut.com"}[live]
		if got.URL.Host != host || got.Header.Get("Authorization") != "Bearer "+plain {
			t.Fatalf("live %v: asked %s with %q", live, got.URL.Host, got.Header.Get("Authorization"))
		}
	}

	for status, want := range map[int]error{
		http.StatusUnauthorized: ErrKeyRefused,
		http.StatusForbidden:    ErrKeyPermission,
	} {
		err := NewRevolut(&revolutFakeEgress{status: status, body: `{"message":"no"}`}, "", "").Verify(context.Background(), testRevolutSandboxKey)
		if !errors.Is(err, want) {
			t.Fatalf("Verify status %d: got %v, want %v", status, err, want)
		}
	}
}

func TestRevolutCreateCheckoutCheckoutAndExpire(t *testing.T) {
	fake := &revolutFakeEgress{
		status: http.StatusCreated,
		body: `{
			"id": "` + testRevolutOrderID + `",
			"type": "payment",
			"state": "pending",
			"amount": 11400,
			"currency": "EUR",
			"merchant_order_data": {"reference": "att-1"},
			"checkout_url": "https://sandbox-checkout.revolut.com/payment-link/abc"
		}`,
	}
	rev := NewRevolut(fake, "https://merchant.test", "https://sandbox-merchant.test")
	req := CheckoutRequest{
		Key:         "att-1",
		AmountMinor: 11400,
		Currency:    "EUR",
		Description: "Invoice INV-001",
		SuccessURL:  "https://shop.example.com/shared/tok?pay=done",
		CancelURL:   "https://shop.example.com/shared/tok?pay=back",
		ExpiresAt:   time.Unix(1_800_000_000, 0),
	}
	got, err := rev.CreateCheckout(context.Background(), testRevolutSandboxKey, req)
	if err != nil {
		t.Fatalf("CreateCheckout: %v", err)
	}
	if got.ID != testRevolutOrderID || got.State != CheckoutOpen || got.AmountMinor != 11400 || got.Currency != "EUR" || got.Reference != "att-1" {
		t.Fatalf("unexpected checkout: %+v", got)
	}
	if fake.calls[0].Header.Get("Idempotency-Key") != "checkout-att-1" {
		t.Fatalf("missing idempotency key: %q", fake.calls[0].Header.Get("Idempotency-Key"))
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(fake.bodies[0]), &sent); err != nil {
		t.Fatalf("unmarshal sent: %v", err)
	}
	if sent["redirect_url"] != req.SuccessURL {
		t.Fatalf("redirect_url=%v, want %s", sent["redirect_url"], req.SuccessURL)
	}

	// Mismatched amount or non-https checkout URL is rejected.
	for _, badBody := range []string{
		`{"id":"` + testRevolutOrderID + `","state":"pending","amount":999,"currency":"EUR","checkout_url":"https://checkout.revolut.com/x"}`,
		`{"id":"` + testRevolutOrderID + `","state":"pending","amount":11400,"currency":"EUR","checkout_url":"javascript:alert(1)"}`,
	} {
		if _, err := NewRevolut(&revolutFakeEgress{status: http.StatusCreated, body: badBody}, "", "").CreateCheckout(context.Background(), testRevolutSandboxKey, req); err == nil {
			t.Fatalf("expected CreateCheckout error for %s", badBody)
		}
	}

	// Checkout with completed state + processing fee.
	paidFake := &revolutFakeEgress{
		status: http.StatusOK,
		body: `{
			"id": "` + testRevolutOrderID + `",
			"state": "completed",
			"amount": 11400,
			"currency": "EUR",
			"merchant_order_ext_ref": "att-1",
			"payments": [{
				"id": "pay-1",
				"state": "completed",
				"amount": 11400,
				"currency": "EUR",
				"fees": [{"amount": 185, "currency": "EUR"}]
			}]
		}`,
	}
	paid, err := NewRevolut(paidFake, "", "").Checkout(context.Background(), testRevolutSandboxKey, testRevolutOrderID)
	if err != nil {
		t.Fatalf("Checkout paid: %v", err)
	}
	if paid.State != CheckoutPaid || paid.PaymentID != testRevolutOrderID || paid.FeeMinor != 185 || paid.FeeCurrency != "EUR" {
		t.Fatalf("unexpected paid checkout: %+v", paid)
	}

	// Path traversal rejected without outbound request.
	guardFake := &revolutFakeEgress{status: http.StatusOK, body: `{}`}
	if _, err := NewRevolut(guardFake, "", "").Checkout(context.Background(), testRevolutSandboxKey, "../refunds"); err == nil || len(guardFake.calls) != 0 {
		t.Fatalf("expected path traversal rejection without calling egress")
	}

	// ExpireCheckout cancels order.
	cancelFake := &revolutFakeEgress{
		status: http.StatusOK,
		body:   `{"id":"` + testRevolutOrderID + `","state":"cancelled","amount":11400,"currency":"EUR"}`,
	}
	if err := NewRevolut(cancelFake, "", "").ExpireCheckout(context.Background(), testRevolutSandboxKey, testRevolutOrderID); err != nil {
		t.Fatalf("ExpireCheckout: %v", err)
	}
	if cancelFake.calls[0].URL.Path != "/api/orders/"+testRevolutOrderID+"/cancel" {
		t.Fatalf("unexpected cancel path: %s", cancelFake.calls[0].URL.Path)
	}
}

func TestRevolutRefundAndPaymentURL(t *testing.T) {
	fake := &revolutFakeEgress{
		status: http.StatusCreated,
		body:   `{"id":"` + testRevolutRefundID + `","type":"refund","state":"pending","total_amount":5000,"currency":"EUR"}`,
	}
	rev := NewRevolut(fake, "", "")
	got, err := rev.Refund(context.Background(), testRevolutSandboxKey, RefundRequest{
		Key:         "ref-1",
		PaymentID:   testRevolutOrderID,
		AmountMinor: 5000,
		Currency:    "EUR",
	})
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if got.ID != testRevolutRefundID || got.AmountMinor != 5000 || got.Currency != "EUR" || got.Status != "pending" {
		t.Fatalf("unexpected refund: %+v", got)
	}
	if fake.calls[0].Header.Get("Idempotency-Key") != "refund-ref-1" {
		t.Fatalf("missing refund idempotency key")
	}

	already := NewRevolut(&revolutFakeEgress{status: http.StatusUnprocessableEntity, body: `{"code":"amount_exceeds_refundable","message":"Amount exceeds refundable"}`}, "", "")
	if _, err := already.Refund(context.Background(), testRevolutSandboxKey, RefundRequest{Key: "ref-2", PaymentID: testRevolutOrderID, AmountMinor: 5000, Currency: "EUR"}); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("expected ErrAlreadyRefunded, got %v", err)
	}

	if got := rev.PaymentURL(testRevolutOrderID, true); got != "https://business.revolut.com/merchant/orders/"+testRevolutOrderID {
		t.Fatalf("PaymentURL live: %s", got)
	}
	if got := rev.PaymentURL(testRevolutOrderID, false); got != "https://sandbox-business.revolut.com/merchant/orders/"+testRevolutOrderID {
		t.Fatalf("PaymentURL sandbox: %s", got)
	}
	if got := rev.PaymentURL("../bad", true); got != "" {
		t.Fatalf("PaymentURL bad id: %s", got)
	}
}

func TestRevolutParseWebhook(t *testing.T) {
	rev := NewRevolut(nil, "", "")
	now := time.Unix(1_800_000_000, 0).UTC()
	payload := []byte(`{"event":"ORDER_COMPLETED","order_id":"` + testRevolutOrderID + `","merchant_order_ext_ref":"att-1"}`)

	h := signRevolut(payload, testRevolutSecret, now)
	ev, err := rev.ParseWebhook(payload, h, testRevolutSecret, now)
	if err != nil {
		t.Fatalf("ParseWebhook valid: %v", err)
	}
	if ev.Kind != EventCheckout || !ev.NeedsHydrate || ev.Checkout == nil || ev.Checkout.ID != testRevolutOrderID || ev.Checkout.Reference != "att-1" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if !strings.HasPrefix(ev.ID, "revolut:ORDER_COMPLETED:") {
		t.Fatalf("unexpected event id: %s", ev.ID)
	}

	// Secret rotation: multiple comma-separated v1 signatures.
	hRot := signRevolut(payload, testRevolutSecret, now)
	hRot.Set("Revolut-Signature", "v1=deadbeef, "+hRot.Get("Revolut-Signature"))
	if _, err := rev.ParseWebhook(payload, hRot, testRevolutSecret, now); err != nil {
		t.Fatalf("ParseWebhook rotated: %v", err)
	}

	// Bad signature rejected.
	hBad := signRevolut(payload, "wsk_wrong_secret_1234567890", now)
	if _, err := rev.ParseWebhook(payload, hBad, testRevolutSecret, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("expected ErrSignature for wrong secret, got %v", err)
	}

	// Expired timestamp (>5m old) and future timestamp rejected.
	hOld := signRevolut(payload, testRevolutSecret, now.Add(-6*time.Minute))
	if _, err := rev.ParseWebhook(payload, hOld, testRevolutSecret, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("expected ErrSignature for old timestamp, got %v", err)
	}
	hFuture := signRevolut(payload, testRevolutSecret, now.Add(6*time.Minute))
	if _, err := rev.ParseWebhook(payload, hFuture, testRevolutSecret, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("expected ErrSignature for future timestamp, got %v", err)
	}

	// Unknown event returns EventOther.
	otherPayload := []byte(`{"event":"PAYOUT_COMPLETED","order_id":"` + testRevolutOrderID + `"}`)
	evOther, err := rev.ParseWebhook(otherPayload, signRevolut(otherPayload, testRevolutSecret, now), testRevolutSecret, now)
	if err != nil || evOther.Kind != EventOther {
		t.Fatalf("expected EventOther, got %+v, %v", evOther, err)
	}
}
