package onlinepay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

const (
	// StripeName is what Stripe is stored and addressed by.
	StripeName = "stripe"
	// StripeAPIBase is Stripe's REST API root.
	StripeAPIBase = "https://api.stripe.com"

	stripeTimeout = 15 * time.Second
	// stripeTolerance is how old a signed webhook may be: a copy of one that
	// was caught on its way is worth nothing later.
	stripeTolerance = 5 * time.Minute
	// stripeMaxMinor is the most Stripe charges in one payment, in every
	// currency it has no higher limit for.
	stripeMaxMinor = 99_999_999
)

var (
	stripeKey      = regexp.MustCompile(`^(sk|rk)_(test|live)_[A-Za-z0-9]{10,250}$`)
	stripeWhsec    = regexp.MustCompile(`^whsec_[A-Za-z0-9+/=_-]{16,250}$`)
	stripeSession  = regexp.MustCompile(`^cs_(test|live)_[A-Za-z0-9]{8,250}$`)
	stripePayment  = regexp.MustCompile(`^(pi|ch|py)_[A-Za-z0-9]{8,250}$`)
	stripeEventID  = regexp.MustCompile(`^evt_[A-Za-z0-9_]{8,250}$`)
	stripeCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Stripe counts these currencies in whole units and these in thousandths;
// every other one in hundredths.
var (
	stripeZeroDecimal = map[string]bool{
		"BIF": true, "CLP": true, "DJF": true, "GNF": true, "JPY": true, "KMF": true, "KRW": true, "MGA": true,
		"PYG": true, "RWF": true, "VND": true, "VUV": true, "XAF": true, "XOF": true, "XPF": true,
	}
	stripeThreeDecimal = map[string]bool{"BHD": true, "JOD": true, "KWD": true, "OMR": true, "TND": true}
	// stripeLedgerDiffers are the currencies Stripe counts differently from
	// this ledger and that are charged all the same, because the difference is
	// known: an amount is still refused unless it is exact in both.
	stripeLedgerDiffers = map[string]bool{"MGA": true}
	// stripeMinimum is the least Stripe charges, in its own minor units. A
	// currency that is not listed has a least amount too, which only Stripe
	// knows on the day.
	stripeMinimum = map[string]int64{
		"USD": 50, "AED": 200, "AUD": 50, "BGN": 100, "BRL": 50, "CAD": 50, "CHF": 50, "CZK": 1500, "DKK": 250,
		"EUR": 50, "GBP": 30, "HKD": 400, "HUF": 17500, "INR": 50, "JPY": 50, "MXN": 1000, "MYR": 200, "NOK": 300,
		"NZD": 50, "PLN": 200, "RON": 200, "SEK": 300, "SGD": 50, "THB": 1000,
	}
)

// Stripe is Stripe Checkout in payment mode: the payer types the card on
// Stripe's page.
type Stripe struct {
	egress  Egress
	baseURL string
}

// NewStripe returns Stripe reached through egress; baseURL "" is Stripe's own.
func NewStripe(egress Egress, baseURL string) *Stripe {
	if baseURL == "" {
		baseURL = StripeAPIBase
	}
	return &Stripe{egress: egress, baseURL: strings.TrimRight(baseURL, "/")}
}

var _ Provider = (*Stripe)(nil)

func (*Stripe) Name() string  { return StripeName }
func (*Stripe) Title() string { return "Stripe" }

// StripeAPIVersion pins every outbound Stripe API call to a reviewed contract
// version so merchant account upgrades cannot silently change response shapes.
const StripeAPIVersion = "2025-08-27.basil"

func (*Stripe) WebhookEvents() []string {
	return []string{
		"checkout.session.completed",
		"checkout.session.async_payment_succeeded",
		"checkout.session.async_payment_failed",
		"checkout.session.expired",
		"charge.refunded",
		"charge.refund.updated",
		"refund.failed",
	}
}

func (*Stripe) CheckKey(secretKey string) (KeyInfo, error) {
	switch {
	case strings.HasPrefix(secretKey, "pk_"):
		return KeyInfo{}, errors.New("this is the publishable key; paste the secret key or a restricted key, which starts with sk_ or rk_")
	case strings.HasPrefix(secretKey, "whsec_"):
		return KeyInfo{}, errors.New("this is a signing secret; paste the secret key or a restricted key, which starts with sk_ or rk_")
	case !stripeKey.MatchString(secretKey):
		return KeyInfo{}, errors.New("paste the secret key or a restricted key from Stripe; it starts with sk_ or rk_")
	}
	return KeyInfo{Live: strings.Contains(secretKey[:8], "_live_")}, nil
}

func (*Stripe) CheckWebhookSecret(secret string) error {
	if !stripeWhsec.MatchString(secret) {
		return errors.New("paste the signing secret of the webhook endpoint; it starts with whsec_")
	}
	return nil
}

func (s *Stripe) Verify(ctx context.Context, secretKey string) error {
	var out struct {
		Object string `json:"object"`
	}
	return s.call(ctx, http.MethodGet, "/v1/checkout/sessions?limit=1", secretKey, "", nil, &out)
}

func stripeExponent(currency string) int32 {
	switch {
	case stripeZeroDecimal[currency]:
		return 0
	case stripeThreeDecimal[currency]:
		return 3
	}
	return 2
}

func (*Stripe) Minor(amount decimal.Decimal, currency string) (int64, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !stripeCurrency.MatchString(currency) {
		return 0, &NotChargeable{"the currency is not known"}
	}
	exp := stripeExponent(currency)
	// Charging a currency by the wrong number of decimals charges a hundred
	// times too much or too little, so one Stripe may count differently from
	// the ledger is not charged at all.
	if int(exp) != money.Decimals(currency) && !stripeLedgerDiffers[currency] {
		return 0, &NotChargeable{currency + " cannot be paid online"}
	}
	minor := amount.Shift(exp)
	if !minor.Equal(minor.Truncate(0)) {
		return 0, &NotChargeable{"the amount has more decimals than " + currency + " is charged in"}
	}
	if !minor.IsPositive() || minor.GreaterThan(decimal.NewFromInt(stripeMaxMinor)) {
		return 0, &NotChargeable{"the amount is outside what one online payment can be"}
	}
	n := minor.IntPart()
	if exp == 3 && n%10 != 0 {
		return 0, &NotChargeable{currency + " is charged online to two decimals only"}
	}
	if least, ok := stripeMinimum[currency]; ok && n < least {
		return 0, &NotChargeable{"the amount is below the least that can be paid online"}
	}
	return n, nil
}

func (*Stripe) Major(minor int64, currency string) decimal.Decimal {
	return decimal.New(minor, -stripeExponent(strings.ToUpper(strings.TrimSpace(currency))))
}

func (*Stripe) PaymentURL(paymentID string, live bool) string {
	if !stripePayment.MatchString(paymentID) {
		return ""
	}
	if live {
		return "https://dashboard.stripe.com/payments/" + paymentID
	}
	return "https://dashboard.stripe.com/test/payments/" + paymentID
}

type stripeSessionBody struct {
	ID            string          `json:"id"`
	Object        string          `json:"object"`
	URL           string          `json:"url"`
	Status        string          `json:"status"`
	PaymentStatus string          `json:"payment_status"`
	PaymentIntent json.RawMessage `json:"payment_intent"`
	AmountTotal   int64           `json:"amount_total"`
	Currency      string          `json:"currency"`
	ExpiresAt     int64           `json:"expires_at"`
	Reference     string          `json:"client_reference_id"`
}

// stripeID reads a field that is an id, or the object the id was expanded to.
func stripeID(raw json.RawMessage) string {
	var id string
	if json.Unmarshal(raw, &id) == nil {
		return id
	}
	var object struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &object)
	return object.ID
}

// checkout reads a session. Money counts as taken on Stripe's word that it
// was paid and on nothing else.
func (b stripeSessionBody) checkout(eventType string) (*Checkout, error) {
	if b.Object != "checkout.session" || !stripeSession.MatchString(b.ID) {
		return nil, errors.New("onlinepay: stripe sent something that is not a checkout session")
	}
	out := &Checkout{
		ID: b.ID, URL: b.URL, AmountMinor: b.AmountTotal, Currency: strings.ToUpper(b.Currency),
		PaymentID: stripeID(b.PaymentIntent), Reference: b.Reference,
	}
	if out.PaymentID != "" && !stripePayment.MatchString(out.PaymentID) {
		return nil, errors.New("onlinepay: stripe sent a payment id of an unknown form")
	}
	var expandedPI struct {
		LatestCharge struct {
			BalanceTransaction struct {
				Fee      int64  `json:"fee"`
				Currency string `json:"currency"`
			} `json:"balance_transaction"`
		} `json:"latest_charge"`
	}
	if len(b.PaymentIntent) > 0 && json.Unmarshal(b.PaymentIntent, &expandedPI) == nil {
		if expandedPI.LatestCharge.BalanceTransaction.Fee > 0 {
			out.FeeMinor = expandedPI.LatestCharge.BalanceTransaction.Fee
			out.FeeCurrency = strings.ToUpper(strings.TrimSpace(expandedPI.LatestCharge.BalanceTransaction.Currency))
		}
	}
	if b.ExpiresAt > 0 {
		out.ExpiresAt = time.Unix(b.ExpiresAt, 0).UTC()
	}
	switch {
	case eventType == "checkout.session.async_payment_failed":
		out.State = CheckoutFailed
	case b.Status == "expired" || eventType == "checkout.session.expired":
		out.State = CheckoutExpired
	case b.Status == "open":
		out.State = CheckoutOpen
	case b.Status == "complete" && b.PaymentStatus == "paid":
		out.State = CheckoutPaid
	case b.Status == "complete" && b.PaymentStatus == "unpaid":
		out.State = CheckoutProcessing
	case b.Status == "complete":
		// Completed with nothing to pay: no money moved.
		out.State = CheckoutFailed
	default:
		return nil, fmt.Errorf("onlinepay: stripe session in unknown state %q", b.Status)
	}
	if out.State == CheckoutPaid && out.PaymentID == "" {
		return nil, errors.New("onlinepay: stripe session is paid and names no payment")
	}
	return out, nil
}

func (s *Stripe) CreateCheckout(ctx context.Context, secretKey string, req CheckoutRequest) (*Checkout, error) {
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("client_reference_id", req.Key)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(req.Currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(req.AmountMinor, 10))
	form.Set("line_items[0][price_data][product_data][name]", req.Description)
	form.Set("payment_intent_data[description]", req.Description)
	form.Set("payment_intent_data[metadata][attempt]", req.Key)
	form.Set("metadata[attempt]", req.Key)
	form.Set("success_url", req.SuccessURL)
	form.Set("cancel_url", req.CancelURL)
	if !req.ExpiresAt.IsZero() {
		form.Set("expires_at", strconv.FormatInt(req.ExpiresAt.Unix(), 10))
	}
	var body stripeSessionBody
	if err := s.call(ctx, http.MethodPost, "/v1/checkout/sessions", secretKey, "checkout-"+req.Key, form, &body); err != nil {
		return nil, err
	}
	out, err := body.checkout("")
	if err != nil {
		return nil, err
	}
	// A page that asks for another amount than was asked for is not shown.
	if out.AmountMinor != req.AmountMinor || !strings.EqualFold(out.Currency, req.Currency) {
		return nil, errors.New("onlinepay: stripe opened a checkout for another amount")
	}
	if page, err := url.Parse(out.URL); out.State == CheckoutOpen && (err != nil || page.Scheme != "https" || page.Host == "") {
		return nil, errors.New("onlinepay: stripe opened a checkout without a page")
	}
	return out, nil
}

func (s *Stripe) Checkout(ctx context.Context, secretKey, id string) (*Checkout, error) {
	if !stripeSession.MatchString(id) {
		return nil, errors.New("onlinepay: not a stripe checkout session id")
	}
	var body stripeSessionBody
	if err := s.call(ctx, http.MethodGet, "/v1/checkout/sessions/"+id+"?expand[]=payment_intent.latest_charge.balance_transaction", secretKey, "", nil, &body); err != nil {
		return nil, err
	}
	if body.ID != id {
		return nil, errors.New("onlinepay: stripe answered with another checkout session")
	}
	return body.checkout("")
}

func (s *Stripe) ExpireCheckout(ctx context.Context, secretKey, id string) error {
	if !stripeSession.MatchString(id) {
		return errors.New("onlinepay: not a stripe checkout session id")
	}
	var body stripeSessionBody
	if err := s.call(ctx, http.MethodPost, "/v1/checkout/sessions/"+id+"/expire", secretKey, "", url.Values{}, &body); err != nil {
		return err
	}
	if body.ID != id || body.Status != "expired" {
		return errors.New("onlinepay: stripe did not end the checkout session")
	}
	return nil
}

func (s *Stripe) Refund(ctx context.Context, secretKey string, req RefundRequest) (*Refund, error) {
	if !stripePayment.MatchString(req.PaymentID) || req.AmountMinor < 0 || req.Key == "" {
		return nil, errors.New("onlinepay: a refund needs its payment and a key of its own")
	}
	form := url.Values{}
	if strings.HasPrefix(req.PaymentID, "pi_") {
		form.Set("payment_intent", req.PaymentID)
	} else {
		form.Set("charge", req.PaymentID)
	}
	if req.AmountMinor > 0 {
		form.Set("amount", strconv.FormatInt(req.AmountMinor, 10))
	}
	var body struct {
		ID       string `json:"id"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Status   string `json:"status"`
	}
	if err := s.call(ctx, http.MethodPost, "/v1/refunds", secretKey, "refund-"+req.Key, form, &body); err != nil {
		var refused *ProviderError
		if errors.As(err, &refused) && (refused.Code == "charge_already_refunded" || strings.Contains(refused.Message, "greater than unrefunded amount")) {
			return nil, ErrAlreadyRefunded
		}
		return nil, err
	}
	switch {
	case body.ID == "":
		return nil, errors.New("onlinepay: stripe did not make the refund")
	case body.Status == "failed" || body.Status == "canceled":
		return nil, refundNotMade(body.Status)
	}
	return &Refund{ID: body.ID, AmountMinor: body.Amount, Currency: strings.ToUpper(body.Currency), Status: body.Status}, nil
}

func (*Stripe) ParseWebhook(payload []byte, header http.Header, secret string, now time.Time) (*Event, error) {
	if err := verifyStripeSignature(payload, header.Get("Stripe-Signature"), secret, now, stripeTolerance); err != nil {
		return nil, err
	}
	var body struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &body); err != nil || !stripeEventID.MatchString(body.ID) || body.Type == "" {
		return nil, errors.New("onlinepay: stripe sent an event that cannot be read")
	}
	event := &Event{ID: body.ID, Type: body.Type, Kind: EventOther}
	switch body.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded",
		"checkout.session.async_payment_failed", "checkout.session.expired":
		var session stripeSessionBody
		if err := json.Unmarshal(body.Data.Object, &session); err != nil {
			return nil, errors.New("onlinepay: stripe sent a checkout session that cannot be read")
		}
		checkout, err := session.checkout(body.Type)
		if err != nil {
			return nil, err
		}
		event.Kind, event.Checkout = EventCheckout, checkout
	case "charge.refunded":
		var charge struct {
			ID             string          `json:"id"`
			PaymentIntent  json.RawMessage `json:"payment_intent"`
			AmountRefunded int64           `json:"amount_refunded"`
			Currency       string          `json:"currency"`
		}
		if err := json.Unmarshal(body.Data.Object, &charge); err != nil {
			return nil, errors.New("onlinepay: stripe sent a charge that cannot be read")
		}
		event.PaymentID = stripeID(charge.PaymentIntent)
		if event.PaymentID == "" {
			event.PaymentID = charge.ID
		}
		if !stripePayment.MatchString(event.PaymentID) || charge.AmountRefunded <= 0 {
			return nil, errors.New("onlinepay: stripe sent a refund that cannot be read")
		}
		event.Kind, event.RefundedMinor, event.Currency = EventRefund, charge.AmountRefunded, strings.ToUpper(charge.Currency)
	case "charge.refund.updated", "refund.failed":
		var refund struct {
			ID            string          `json:"id"`
			PaymentIntent json.RawMessage `json:"payment_intent"`
			Charge        json.RawMessage `json:"charge"`
			Amount        int64           `json:"amount"`
			Currency      string          `json:"currency"`
			Status        string          `json:"status"`
			FailureReason string          `json:"failure_reason"`
		}
		if err := json.Unmarshal(body.Data.Object, &refund); err != nil {
			return nil, errors.New("onlinepay: stripe sent a refund update that cannot be read")
		}
		if refund.Status != "failed" && refund.Status != "canceled" {
			return event, nil
		}
		event.PaymentID = stripeID(refund.PaymentIntent)
		if event.PaymentID == "" {
			event.PaymentID = stripeID(refund.Charge)
		}
		if !stripePayment.MatchString(event.PaymentID) {
			return nil, errors.New("onlinepay: stripe sent a failed refund that cannot be read")
		}
		event.Kind = EventRefundFailed
		event.RefundID = refund.ID
		event.RefundedMinor = refund.Amount
		event.Currency = strings.ToUpper(refund.Currency)
		event.FailureReason = strings.TrimSpace(refund.FailureReason)
	}
	return event, nil
}

// verifyStripeSignature checks the Stripe-Signature header: t is when Stripe
// signed, each v1 an HMAC-SHA256 of "t.payload" under the endpoint's secret.
// Stripe sends two v1 while a secret is being replaced.
func verifyStripeSignature(payload []byte, header, secret string, now time.Time, tolerance time.Duration) error {
	if secret == "" || header == "" {
		return ErrSignature
	}
	var stamp string
	var signatures [][]byte
	for part := range strings.SplitSeq(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			stamp = value
		case "v1":
			if raw, err := hex.DecodeString(value); err == nil {
				signatures = append(signatures, raw)
			}
		}
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || len(signatures) == 0 {
		return ErrSignature
	}
	if age := now.Sub(time.Unix(seconds, 0)); age > tolerance || age < -tolerance {
		return ErrSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp))
	mac.Write([]byte{'.'})
	mac.Write(payload)
	want := mac.Sum(nil)
	matched := false
	for _, got := range signatures {
		if hmac.Equal(got, want) {
			matched = true
		}
	}
	if !matched {
		return ErrSignature
	}
	return nil
}

func (s *Stripe) call(ctx context.Context, method, path, secretKey, idempotencyKey string, form url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, stripeTimeout)
	defer cancel()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("onlinepay: stripe request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+secretKey)
	req.Header.Set("Stripe-Version", StripeAPIVersion)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := s.egress.Do(ctx, req)
	if err != nil {
		// The error of a failed request can quote the request; the key is in a
		// header, which it does not.
		return fmt.Errorf("onlinepay: stripe could not be reached: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("onlinepay: read stripe's answer: %w", err)
	}
	if resp.StatusCode >= 300 {
		var failure struct {
			Error struct {
				Code    string `json:"code"`
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &failure)
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			return ErrKeyRefused
		case resp.StatusCode == http.StatusForbidden:
			return ErrKeyPermission
		case resp.StatusCode == http.StatusConflict && failure.Error.Code == "idempotency_key_in_use":
			return ErrBusy
		}
		message := strings.TrimSpace(failure.Error.Message)
		if message == "" {
			message = "no reason given"
		}
		if len(message) > 300 {
			message = message[:300]
		}
		return &ProviderError{Status: resp.StatusCode, Code: firstNonEmpty(failure.Error.Code, failure.Error.Type), Message: message}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("onlinepay: read stripe's answer: %w", err)
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
