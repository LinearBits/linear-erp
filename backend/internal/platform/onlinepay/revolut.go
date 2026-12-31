package onlinepay

import (
	"bytes"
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
	// RevolutName is what Revolut Business Merchant API is stored and addressed by.
	RevolutName = "revolut"
	// RevolutAPIBase is Revolut's live Merchant API root.
	RevolutAPIBase = "https://merchant.revolut.com"
	// RevolutSandboxAPIBase is Revolut's sandbox Merchant API root.
	RevolutSandboxAPIBase = "https://sandbox-merchant.revolut.com"
	// RevolutAPIVersion pins every outbound Revolut Merchant API request.
	RevolutAPIVersion = "2025-10-16"

	revolutTimeout   = 15 * time.Second
	revolutTolerance = 5 * time.Minute
	revolutMaxMinor  = 99_999_999

	// A stored key that does not say its mode is kept with one of these before it.
	revolutSandboxMark = "sandbox:"
	revolutLiveMark    = "live:"
)

var (
	revolutSandboxKey = regexp.MustCompile(`^sk_(sandbox|rev_test)_[A-Za-z0-9_-]{10,250}$`)
	revolutLiveKey    = regexp.MustCompile(`^sk_(live|rev_prod)_[A-Za-z0-9_-]{10,250}$`)
	revolutPlainKey   = regexp.MustCompile(`^sk_[A-Za-z0-9_-]{20,250}$`)
	revolutWhsec      = regexp.MustCompile(`^wsk_[A-Za-z0-9+/=_-]{16,250}$`)
	revolutOrderID    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	revolutCurrency   = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Revolut is Revolut Business Merchant API in hosted checkout mode: the payer
// completes payment on Revolut's checkout_url page and money goes straight to
// the company's Revolut merchant account.
type Revolut struct {
	egress         Egress
	baseURL        string
	sandboxBaseURL string
}

// NewRevolut returns Revolut reached through egress; empty base URLs default to
// Revolut's live and sandbox Merchant API hosts.
func NewRevolut(egress Egress, baseURL, sandboxBaseURL string) *Revolut {
	if baseURL == "" {
		baseURL = RevolutAPIBase
	}
	if sandboxBaseURL == "" {
		sandboxBaseURL = RevolutSandboxAPIBase
	}
	return &Revolut{
		egress:         egress,
		baseURL:        strings.TrimRight(baseURL, "/"),
		sandboxBaseURL: strings.TrimRight(sandboxBaseURL, "/"),
	}
}

var _ Provider = (*Revolut)(nil)

func (*Revolut) Name() string  { return RevolutName }
func (*Revolut) Title() string { return "Revolut" }

func (*Revolut) WebhookEvents() []string {
	return []string{
		"ORDER_COMPLETED",
		"ORDER_AUTHORISED",
		"ORDER_CANCELLED",
		"ORDER_FAILED",
	}
}

func (*Revolut) CheckKey(secretKey string) (KeyInfo, error) {
	switch {
	case strings.HasPrefix(secretKey, "pk_"):
		return KeyInfo{}, errors.New("this is the public key; paste the secret API key from Revolut (it starts with sk_)")
	case strings.HasPrefix(secretKey, "wsk_") || strings.HasPrefix(secretKey, "whsec_"):
		return KeyInfo{}, errors.New("this is a signing secret; paste the secret API key from Revolut")
	case strings.HasPrefix(secretKey, "sk_test_") || strings.HasPrefix(secretKey, "rk_"):
		return KeyInfo{}, errors.New("this looks like a Stripe key; paste a Revolut Merchant API secret key (it starts with sk_)")
	case revolutSandboxKey.MatchString(secretKey):
		return KeyInfo{Live: false}, nil
	case revolutLiveKey.MatchString(secretKey):
		return KeyInfo{Live: true}, nil
	case revolutPlainKey.MatchString(secretKey):
		return KeyInfo{ModeUnknown: true}, nil
	default:
		return KeyInfo{}, errors.New("paste a Revolut Merchant API secret key; it starts with sk_")
	}
}

func (*Revolut) CheckWebhookSecret(secret string) error {
	if !revolutWhsec.MatchString(secret) {
		return errors.New("paste the signing secret of the Revolut webhook; it starts with wsk_")
	}
	return nil
}

// KeyWithMode keeps the mode next to a key that does not say it.
func (*Revolut) KeyWithMode(secretKey string, live bool) string {
	if live {
		return revolutLiveMark + secretKey
	}
	return revolutSandboxMark + secretKey
}

// endpoint is where a stored key is used, and the key as Revolut knows it.
func (r *Revolut) endpoint(stored string) (root, secretKey string) {
	if key, ok := strings.CutPrefix(stored, revolutSandboxMark); ok {
		return r.sandboxBaseURL, key
	}
	if revolutSandboxKey.MatchString(stored) {
		return r.sandboxBaseURL, stored
	}
	return r.baseURL, strings.TrimPrefix(stored, revolutLiveMark)
}

func (r *Revolut) Verify(ctx context.Context, secretKey string) error {
	var out json.RawMessage
	return r.call(ctx, http.MethodGet, "/api/orders?limit=1", secretKey, "", nil, &out)
}

func (*Revolut) Minor(amount decimal.Decimal, currency string) (int64, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !revolutCurrency.MatchString(currency) {
		return 0, &NotChargeable{"the currency is not known"}
	}
	exp := int32(money.Decimals(currency))
	minor := amount.Shift(exp)
	if !minor.Equal(minor.Truncate(0)) {
		return 0, &NotChargeable{"the amount has more decimals than " + currency + " is charged in"}
	}
	if !minor.IsPositive() || minor.GreaterThan(decimal.NewFromInt(revolutMaxMinor)) {
		return 0, &NotChargeable{"the amount is outside what one online payment can be"}
	}
	return minor.IntPart(), nil
}

func (*Revolut) Major(minor int64, currency string) decimal.Decimal {
	return decimal.New(minor, -int32(money.Decimals(strings.ToUpper(strings.TrimSpace(currency)))))
}

func (*Revolut) PaymentURL(paymentID string, live bool) string {
	if !revolutOrderID.MatchString(paymentID) {
		return ""
	}
	if live {
		return "https://business.revolut.com/merchant/orders/" + paymentID
	}
	return "https://sandbox-business.revolut.com/merchant/orders/" + paymentID
}

type revolutOrderBody struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	State       string `json:"state"`
	Amount      *int64 `json:"amount"`
	TotalAmount *int64 `json:"total_amount"`
	Currency    string `json:"currency"`
	OrderAmount *struct {
		Value    int64  `json:"value"`
		Currency string `json:"currency"`
	} `json:"order_amount"`
	CheckoutURL         string `json:"checkout_url"`
	MerchantOrderExtRef string `json:"merchant_order_ext_ref"`
	MerchantOrderData   *struct {
		Reference string `json:"reference"`
	} `json:"merchant_order_data"`
	Payments []struct {
		ID       string `json:"id"`
		State    string `json:"state"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Fees     []struct {
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
		} `json:"fees"`
	} `json:"payments"`
}

func (b revolutOrderBody) amountAndCurrency() (int64, string) {
	currency := strings.ToUpper(strings.TrimSpace(b.Currency))
	if b.Amount != nil {
		return *b.Amount, currency
	}
	if b.OrderAmount != nil {
		if currency == "" {
			currency = strings.ToUpper(strings.TrimSpace(b.OrderAmount.Currency))
		}
		return b.OrderAmount.Value, currency
	}
	if b.TotalAmount != nil {
		return *b.TotalAmount, currency
	}
	return 0, currency
}

func (b revolutOrderBody) reference() string {
	if b.MerchantOrderData != nil && strings.TrimSpace(b.MerchantOrderData.Reference) != "" {
		return strings.TrimSpace(b.MerchantOrderData.Reference)
	}
	return strings.TrimSpace(b.MerchantOrderExtRef)
}

func (b revolutOrderBody) checkout() (*Checkout, error) {
	if !revolutOrderID.MatchString(b.ID) {
		return nil, errors.New("onlinepay: revolut sent something that is not an order")
	}
	amount, currency := b.amountAndCurrency()
	out := &Checkout{
		ID:          b.ID,
		URL:         b.CheckoutURL,
		AmountMinor: amount,
		Currency:    currency,
		Reference:   b.reference(),
	}
	switch strings.ToLower(strings.TrimSpace(b.State)) {
	case "pending":
		out.State = CheckoutOpen
	case "processing", "authorised", "authorized":
		out.State = CheckoutProcessing
	case "completed":
		out.State = CheckoutPaid
		// Revolut refunds target the parent order id: POST /api/orders/{id}/refund.
		out.PaymentID = b.ID
		var feeMinor int64
		var feeCurrency string
		for _, p := range b.Payments {
			if !strings.EqualFold(p.State, "completed") && !strings.EqualFold(p.State, "captured") {
				continue
			}
			for _, f := range p.Fees {
				if f.Amount <= 0 {
					continue
				}
				fc := strings.ToUpper(strings.TrimSpace(f.Currency))
				if feeCurrency == "" {
					feeCurrency = fc
				}
				if fc == feeCurrency {
					feeMinor += f.Amount
				}
			}
		}
		if feeMinor > 0 {
			out.FeeMinor = feeMinor
			out.FeeCurrency = feeCurrency
		}
	case "cancelled", "canceled":
		out.State = CheckoutExpired
	case "failed":
		out.State = CheckoutFailed
	default:
		return nil, fmt.Errorf("onlinepay: revolut order in unknown state %q", b.State)
	}
	return out, nil
}

func (r *Revolut) CreateCheckout(ctx context.Context, secretKey string, req CheckoutRequest) (*Checkout, error) {
	payload := map[string]any{
		"amount":      req.AmountMinor,
		"currency":    strings.ToUpper(strings.TrimSpace(req.Currency)),
		"description": req.Description,
		"merchant_order_data": map[string]string{
			"reference": req.Key,
		},
		"redirect_url": req.SuccessURL,
	}
	// Revolut Merchant API 2025-10-16 supports expire_pending_after as an
	// ISO 8601 duration string (default 30 days when omitted).
	expiresIn := req.ExpiresIn
	if expiresIn <= 0 && !req.ExpiresAt.IsZero() {
		expiresIn = time.Until(req.ExpiresAt)
	}
	if expiresIn >= time.Minute {
		payload["expire_pending_after"] = formatRevolutPendingExpiry(expiresIn)
	}
	var body revolutOrderBody
	if err := r.call(ctx, http.MethodPost, "/api/orders", secretKey, "checkout-"+req.Key, payload, &body); err != nil {
		return nil, err
	}
	out, err := body.checkout()
	if err != nil {
		return nil, err
	}
	if out.AmountMinor != req.AmountMinor || !strings.EqualFold(out.Currency, req.Currency) {
		return nil, errors.New("onlinepay: revolut opened an order for another amount")
	}
	if page, err := url.Parse(out.URL); out.State == CheckoutOpen && (err != nil || page.Scheme != "https" || page.Host == "") {
		return nil, errors.New("onlinepay: revolut opened an order without a checkout page")
	}
	return out, nil
}

func (r *Revolut) Checkout(ctx context.Context, secretKey, id string) (*Checkout, error) {
	if !revolutOrderID.MatchString(id) {
		return nil, errors.New("onlinepay: not a revolut order id")
	}
	var body revolutOrderBody
	if err := r.call(ctx, http.MethodGet, "/api/orders/"+id, secretKey, "", nil, &body); err != nil {
		return nil, err
	}
	if body.ID != id {
		return nil, errors.New("onlinepay: revolut answered with another order")
	}
	return body.checkout()
}

func (r *Revolut) ExpireCheckout(ctx context.Context, secretKey, id string) error {
	if !revolutOrderID.MatchString(id) {
		return errors.New("onlinepay: not a revolut order id")
	}
	var body revolutOrderBody
	if err := r.call(ctx, http.MethodPost, "/api/orders/"+id+"/cancel", secretKey, "", map[string]any{}, &body); err != nil {
		return err
	}
	state := strings.ToLower(strings.TrimSpace(body.State))
	if body.ID != id || (state != "cancelled" && state != "canceled") {
		return errors.New("onlinepay: revolut did not cancel the order")
	}
	return nil
}

func (r *Revolut) Refund(ctx context.Context, secretKey string, req RefundRequest) (*Refund, error) {
	if !revolutOrderID.MatchString(req.PaymentID) || req.AmountMinor <= 0 || req.Key == "" || !revolutCurrency.MatchString(strings.ToUpper(strings.TrimSpace(req.Currency))) {
		return nil, errors.New("onlinepay: a revolut refund needs its order id, positive amount, currency, and a key of its own")
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	payload := map[string]any{
		"amount":   req.AmountMinor,
		"currency": currency,
		"merchant_order_data": map[string]string{
			"reference": req.Key,
		},
	}
	var body revolutOrderBody
	if err := r.call(ctx, http.MethodPost, "/api/orders/"+req.PaymentID+"/refund", secretKey, "refund-"+req.Key, payload, &body); err != nil {
		var refused *ProviderError
		if errors.As(err, &refused) && isRevolutAlreadyRefunded(refused) {
			return nil, ErrAlreadyRefunded
		}
		return nil, err
	}
	state := strings.ToLower(strings.TrimSpace(body.State))
	switch {
	case !revolutOrderID.MatchString(body.ID):
		return nil, errors.New("onlinepay: revolut did not make the refund")
	case state == "failed" || state == "declined" || state == "cancelled" || state == "canceled":
		return nil, refundNotMade(state)
	}
	amount, gotCurrency := body.amountAndCurrency()
	if amount <= 0 {
		amount = req.AmountMinor
	}
	if gotCurrency == "" {
		gotCurrency = currency
	}
	return &Refund{ID: body.ID, AmountMinor: amount, Currency: gotCurrency, Status: state}, nil
}

func isRevolutAlreadyRefunded(err *ProviderError) bool {
	code := strings.ToLower(strings.TrimSpace(err.Code))
	msg := strings.ToLower(strings.TrimSpace(err.Message))
	switch code {
	case "order_already_refunded", "already_refunded", "refund_amount_exceeded", "amount_exceeds_refundable":
		return true
	}
	return strings.Contains(msg, "already refunded") || strings.Contains(msg, "exceeds refundable")
}

func (*Revolut) ParseWebhook(payload []byte, header http.Header, secret string, now time.Time) (*Event, error) {
	stamp := strings.TrimSpace(header.Get("Revolut-Request-Timestamp"))
	if err := verifyRevolutSignature(payload, stamp, header.Get("Revolut-Signature"), secret, now, revolutTolerance); err != nil {
		return nil, err
	}
	var body struct {
		Event               string `json:"event"`
		OrderID             string `json:"order_id"`
		MerchantOrderExtRef string `json:"merchant_order_ext_ref"`
	}
	if err := json.Unmarshal(payload, &body); err != nil || !revolutOrderID.MatchString(body.OrderID) || strings.TrimSpace(body.Event) == "" {
		return nil, errors.New("onlinepay: revolut sent an event that cannot be read")
	}
	eventType := strings.ToUpper(strings.TrimSpace(body.Event))
	event := &Event{
		ID:   "revolut:" + eventType + ":" + body.OrderID,
		Type: eventType,
		Kind: EventOther,
	}
	switch eventType {
	case "ORDER_COMPLETED", "ORDER_AUTHORISED", "ORDER_CANCELLED", "ORDER_FAILED":
		event.Kind = EventCheckout
		event.NeedsHydrate = true
		event.Checkout = &Checkout{
			ID:        body.OrderID,
			Reference: strings.TrimSpace(body.MerchantOrderExtRef),
		}
	}
	return event, nil
}

// verifyRevolutSignature checks Revolut-Request-Timestamp (Unix milliseconds)
// and Revolut-Signature (comma-separated v1=<hex> HMAC-SHA256 of
// "v1.<timestamp>.<raw_payload>").
func verifyRevolutSignature(payload []byte, stamp, header, secret string, now time.Time, tolerance time.Duration) error {
	if secret == "" || stamp == "" || header == "" {
		return ErrSignature
	}
	ms, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return ErrSignature
	}
	if age := now.Sub(time.UnixMilli(ms)); age > tolerance || age < -tolerance {
		return ErrSignature
	}
	var signatures [][]byte
	for part := range strings.SplitSeq(header, ",") {
		version, hexSig, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || version != "v1" {
			continue
		}
		if raw, err := hex.DecodeString(strings.TrimSpace(hexSig)); err == nil {
			signatures = append(signatures, raw)
		}
	}
	if len(signatures) == 0 {
		return ErrSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v1."))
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

func (r *Revolut) call(ctx context.Context, method, path, secretKey, idempotencyKey string, bodyPayload any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, revolutTimeout)
	defer cancel()
	var body io.Reader
	if bodyPayload != nil {
		encoded, err := json.Marshal(bodyPayload)
		if err != nil {
			return fmt.Errorf("onlinepay: revolut encode request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	root, bearer := r.endpoint(secretKey)
	req, err := http.NewRequestWithContext(ctx, method, root+path, body)
	if err != nil {
		return fmt.Errorf("onlinepay: revolut request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Revolut-Api-Version", RevolutAPIVersion)
	req.Header.Set("Accept", "application/json")
	if bodyPayload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := r.egress.Do(ctx, req)
	if err != nil {
		return fmt.Errorf("onlinepay: revolut could not be reached: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("onlinepay: read revolut's answer: %w", err)
	}
	if resp.StatusCode >= 300 {
		var failure struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			ErrorID string `json:"errorId"`
		}
		_ = json.Unmarshal(raw, &failure)
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			return ErrKeyRefused
		case resp.StatusCode == http.StatusForbidden:
			return ErrKeyPermission
		case resp.StatusCode == http.StatusConflict && strings.Contains(strings.ToLower(failure.Code), "idempotency"):
			return ErrBusy
		}
		message := strings.TrimSpace(failure.Message)
		if message == "" {
			message = "no reason given"
		}
		if len(message) > 300 {
			message = message[:300]
		}
		return &ProviderError{Status: resp.StatusCode, Code: strings.TrimSpace(failure.Code), Message: message}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("onlinepay: read revolut's answer: %w", err)
		}
	}
	return nil
}

const maxRevolutPendingExpiry = 30 * 24 * time.Hour

// formatRevolutPendingExpiry renders d as a whole-minute ISO 8601 duration
// (capped at Revolut's 30-day default maximum), rounding partial minutes up so
// the checkout does not expire before the requested timestamp.
func formatRevolutPendingExpiry(d time.Duration) string {
	if d > maxRevolutPendingExpiry {
		d = maxRevolutPendingExpiry
	}
	totalMinutes := int64((d + time.Minute - 1) / time.Minute)
	if totalMinutes < 1 {
		totalMinutes = 1
	}
	days := totalMinutes / (24 * 60)
	rem := totalMinutes % (24 * 60)
	hours := rem / 60
	minutes := rem % 60
	var b strings.Builder
	b.WriteByte('P')
	if days > 0 {
		fmt.Fprintf(&b, "%dD", days)
	}
	if hours > 0 || minutes > 0 {
		b.WriteByte('T')
		if hours > 0 {
			fmt.Fprintf(&b, "%dH", hours)
		}
		if minutes > 0 {
			fmt.Fprintf(&b, "%dM", minutes)
		}
	}
	return b.String()
}
