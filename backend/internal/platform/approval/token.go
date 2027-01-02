// Package approval issues and verifies short-lived manager approval tokens.
//
// A token is minted by the server only after it has verified an approver's PIN,
// badge or credentials and their approver authority. Money-moving operations
// that accept an approval (void, return, return-window override) require the
// token instead of a client-supplied approver id or boolean, so a caller can no
// longer elevate itself by naming any manager's id.
package approval

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TTL is how long a minted approval stays valid.
const TTL = 5 * time.Minute

// Actions a token can approve. The POS client names the action when it asks
// for the approval, and each consumer accepts only its own action.
const (
	ActionVoidSale     = "void_sale"
	ActionOpenSession  = "open_session"
	ActionCloseSession = "close_session_with_variance"
	// ActionForceCloseSession lets a manager or supervisor who is not signed in
	// at the till force-close one cashier session (resource = the session id),
	// e.g. "Clear cashier sessions" from the terminal login screen.
	ActionForceCloseSession    = "force_close_session"
	ActionReturnWindowOverride = "return_window_override"
	// ActionProcessReturn lets a cashier without refund authority process one
	// return of one sale, for the approved refund amount.
	ActionProcessReturn = "process_return"
	// ActionResetGiftCardPIN lets a cashier have a manager approve one gift
	// card PIN reset at the till (resource = the card id).
	ActionResetGiftCardPIN = "reset_gift_card_pin"
	// ActionResolveOfflineReturn lets a supervisor retry or discard one POS
	// offline return the server refused (resource = its idempotency key).
	ActionResolveOfflineReturn = "resolve_offline_return"
	// ActionDiscardOfflineSale lets a supervisor discard one POS offline sale
	// the server refuses to book (resource = its idempotency key, amount = its
	// total), so the session can close.
	ActionDiscardOfflineSale = "discard_offline_sale"
	// ActionCashRefund lets a return refund in cash what the sale took by
	// card or another non-cash tender (resource = the sale, amount = the
	// non-cash part paid out in cash).
	ActionCashRefund = "cash_refund"
	// ActionRefundDeposit lets a till pay back money held for a sales order, a
	// quotation or a layaway (resource = the document, amount = the refund).
	ActionRefundDeposit = "refund_deposit"
	// ActionApplyDiscount lets a cashier ring one sale on a session with a
	// manual discount above their role's cap (resource = the cashier session,
	// amount = the sale's manual discount).
	ActionApplyDiscount = "apply_discount"
	// ActionPettyCash lets a cashier who may not approve expenses pay one
	// expense from their drawer (resource = the session, amount = the payout).
	ActionPettyCash = "petty_cash"
	// ActionCashOut approves a drop past the company's cash-out limit
	// (Settings → POS, cash_out_approval_threshold), bound to the session and
	// the amount.
	ActionCashOut = "cash_out"
	// ActionTaxExemptOverride approves an order-level tax exemption at the till
	// (bound to the cashier session), always requiring a manager PIN or approval.
	ActionTaxExemptOverride = "tax_exempt_override"
	// ActionRedeemGiftCard is not a manager approval: a correct gift card PIN
	// mints it for the user who entered it, and checkout charges the card only
	// with it (resource = the card id).
	ActionRedeemGiftCard = "redeem_gift_card"
	// ActionMFAEnrollment is not a manager approval: login mints it for a user
	// whose password was just verified but who must enroll MFA first, and the
	// pre-login enrollment endpoints accept only this action.
	ActionMFAEnrollment = "mfa_enrollment"
)

// managerApprovalActions is the explicit allowlist of POS/manager approval
// actions that may be minted via manager PIN/badge verification or remote
// approval. Non-manager tokens (mfa_enrollment, redeem_gift_card) and unknown
// action strings are strictly excluded.
var managerApprovalActions = map[string]struct{}{
	ActionVoidSale:             {},
	ActionOpenSession:          {},
	ActionCloseSession:         {},
	ActionForceCloseSession:    {},
	ActionReturnWindowOverride: {},
	ActionProcessReturn:        {},
	ActionResetGiftCardPIN:     {},
	ActionResolveOfflineReturn: {},
	ActionDiscardOfflineSale:   {},
	ActionCashRefund:           {},
	ActionRefundDeposit:        {},
	ActionApplyDiscount:        {},
	ActionPettyCash:            {},
	ActionCashOut:              {},
	ActionTaxExemptOverride:    {},
}

// IsManagerApprovalAction reports whether action is an explicitly allowlisted
// manager/POS approval action.
func IsManagerApprovalAction(action string) bool {
	_, ok := managerApprovalActions[normalizeAction(action)]
	return ok
}

// Binding is what an approval authorizes: one action, optionally on one
// resource (sale, register, session) and for one amount.
type Binding struct {
	Action     string
	ResourceID string
	Amount     *float64
	// RequesterUserID, when set at issue, restricts Consume to that user. Remote
	// approvals set it so a token parked for the requesting POS is useless to
	// anyone else who can read the approval request.
	RequesterUserID string
	// OnBehalfOf records the absent approver when a stand-in decided a remote request.
	OnBehalfOf string
	// AmountTolerance (consumer side) widens the amount comparison, e.g. to one
	// currency minor unit; below the default it has no effect.
	AmountTolerance float64
	// AmountRequired (consumer side) rejects a token that carries no amount.
	AmountRequired bool
}

// Claims bind an approval to the approver, tenant, company and action.
type Claims struct {
	ApproverUserID string `json:"u"`
	// OnBehalfOf is set when a stand-in decided a remote request for an absent approver.
	OnBehalfOf string `json:"o,omitempty"`
	TenantID   string `json:"t"`
	CompanyID  string `json:"c"`
	ExpiresAt  int64  `json:"e"`
	// Nonce makes every token unique so Consume can enforce single use.
	Nonce      string   `json:"n,omitempty"`
	Action     string   `json:"a,omitempty"`
	ResourceID string   `json:"r,omitempty"`
	Amount     *float64 `json:"m,omitempty"`
	Requester  string   `json:"q,omitempty"`
}

// AuthorityUserID returns the user whose authority backs this approval:
// OnBehalfOf for a stand-in decision, otherwise ApproverUserID.
func (c Claims) AuthorityUserID() string {
	if strings.TrimSpace(c.OnBehalfOf) != "" {
		return strings.TrimSpace(c.OnBehalfOf)
	}
	return strings.TrimSpace(c.ApproverUserID)
}

var (
	mu   sync.RWMutex
	keys [][]byte // the one to sign with first

	ErrNoKey   = errors.New("approval signing key is not configured")
	ErrInvalid = errors.New("approval token is invalid")
	ErrExpired = errors.New("approval token has expired")
	ErrScope   = errors.New("approval token does not match this tenant or company")
	ErrUsed    = errors.New("approval token has already been used")
	ErrBinding = errors.New("approval token was issued for a different action")
	// ErrNonceClaim wraps a database error from claiming a nonce inside the
	// caller's transaction. That transaction is no longer usable, so a
	// consumer must return the error (letting the transaction retry or roll
	// back) instead of treating it as a refused approval.
	ErrNonceClaim = errors.New("approval nonce claim failed")
)

// SetSigningSecret derives the HMAC key from server secret material. It is
// called once at boot; an empty secret leaves tokens disabled (fail closed). A
// token signed with a previous secret, by a server that has not been restarted
// with the new one yet, is accepted too.
func SetSigningSecret(secret string, previous ...string) {
	mu.Lock()
	defer mu.Unlock()
	keys = nil
	if strings.TrimSpace(secret) == "" {
		return
	}
	for _, s := range append([]string{secret}, previous...) {
		mac := hmac.New(sha256.New, []byte(s))
		mac.Write([]byte("linearbits/approval-token/v1"))
		keys = append(keys, mac.Sum(nil))
	}
}

func signingKeys() [][]byte {
	mu.RLock()
	defer mu.RUnlock()
	return keys
}

func signedByAny(keys [][]byte, body string, sig []byte) bool {
	for _, k := range keys {
		if hmac.Equal(sig, sign(k, body)) {
			return true
		}
	}
	return false
}

// Issue mints a token for an approver that the caller has already verified,
// bound to the action (and resource/amount) the approver was shown.
func Issue(approverUserID, tenantID, companyID string, b Binding, now time.Time) (string, error) {
	k := signingKeys()
	if len(k) == 0 {
		return "", ErrNoKey
	}
	if strings.TrimSpace(approverUserID) == "" || normalizeAction(b.Action) == "" {
		return "", ErrInvalid
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	payload, err := json.Marshal(Claims{
		ApproverUserID: approverUserID,
		OnBehalfOf:     strings.TrimSpace(b.OnBehalfOf),
		TenantID:       tenantID,
		CompanyID:      companyID,
		ExpiresAt:      now.Add(TTL).Unix(),
		Nonce:          hex.EncodeToString(nonce),
		Action:         normalizeAction(b.Action),
		ResourceID:     strings.TrimSpace(b.ResourceID),
		Amount:         b.Amount,
		Requester:      strings.TrimSpace(b.RequesterUserID),
	})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + base64.RawURLEncoding.EncodeToString(sign(k[0], body)), nil
}

// Verify checks the signature, expiry and tenant/company binding and returns
// the approver the token was minted for.
func Verify(token, tenantID, companyID string, now time.Time) (Claims, error) {
	k := signingKeys()
	if len(k) == 0 {
		return Claims{}, ErrNoKey
	}
	body, sig, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || body == "" || sig == "" {
		return Claims{}, ErrInvalid
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !signedByAny(k, body, gotSig) {
		return Claims{}, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Claims{}, ErrInvalid
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.ApproverUserID == "" {
		return Claims{}, ErrInvalid
	}
	if now.Unix() > c.ExpiresAt {
		return Claims{}, ErrExpired
	}
	if c.TenantID != tenantID || c.CompanyID != companyID {
		return Claims{}, ErrScope
	}
	return c, nil
}

// NonceStore records consumed token nonces. Claim returns false when the nonce
// was already claimed. Implementations must be shared across replicas in
// production (see SetNonceStore); the default is process-local.
type NonceStore interface {
	Claim(ctx context.Context, nonce string, ttl time.Duration) (bool, error)
}

var (
	nonceMu    sync.RWMutex
	nonceStore NonceStore = newMemoryNonceStore()
)

// SetNonceStore installs the store used by Consume. A nil store restores the
// process-local default.
func SetNonceStore(store NonceStore) {
	nonceMu.Lock()
	defer nonceMu.Unlock()
	if store == nil {
		store = newMemoryNonceStore()
	}
	nonceStore = store
}

func currentNonceStore() NonceStore {
	nonceMu.RLock()
	defer nonceMu.RUnlock()
	return nonceStore
}

// VerifyFor verifies the token's signature, scope, binding, and requester
// without claiming its nonce. It does not establish whether the token was used.
func VerifyFor(ctx context.Context, token, tenantID, companyID string, want Binding, now time.Time) (Claims, error) {
	c, err := Verify(token, tenantID, companyID, now)
	if err != nil {
		return Claims{}, err
	}
	if c.Nonce == "" {
		return Claims{}, ErrInvalid
	}
	if !c.matches(want) {
		return Claims{}, ErrBinding
	}
	if c.Requester != "" && c.Requester != strings.TrimSpace(tenant.FromContext(ctx).UserID) {
		return Claims{}, ErrBinding
	}
	return c, nil
}

// Consume verifies the token like Verify, checks that it was issued for want,
// and then marks it used, so one approval authorizes exactly one operation.
// Tokens without a nonce or an action are rejected. The token's resource must
// equal want.ResourceID (a consumer that names a resource never accepts an
// unbound token); an amount is compared only when both sides carry one, unless
// want.AmountRequired. A token issued for a requester is consumable only by
// that user (the caller in ctx). When ctx carries a database transaction the
// nonce is claimed in that transaction (approval_token_nonces), so call Consume
// inside the transaction of the operation the approval authorizes.
func Consume(ctx context.Context, token, tenantID, companyID string, want Binding, now time.Time) (Claims, error) {
	c, err := VerifyFor(ctx, token, tenantID, companyID, want, now)
	if err != nil {
		return Claims{}, err
	}
	ttl := time.Until(time.Unix(c.ExpiresAt, 0)) + time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	store := currentNonceStore()
	if tx := db.TxFromContext(ctx); tx != nil {
		// Claim inside the operation's transaction: a rolled-back void or
		// session open/close must not spend the approval. The shared store is
		// only read here; marking it before commit would burn the token.
		if nonceAlreadyUsed(ctx, store, c.Nonce) {
			return Claims{}, ErrUsed
		}
		ok, err := claimNonceTx(ctx, tx, c, tenantID, companyID, time.Now().Add(ttl))
		if err != nil {
			return Claims{}, err
		}
		if !ok {
			return Claims{}, ErrUsed
		}
		return c, nil
	}
	ok, err := store.Claim(ctx, c.Nonce, ttl)
	if err != nil {
		return Claims{}, err
	}
	if !ok {
		return Claims{}, ErrUsed
	}
	return c, nil
}

func (c Claims) matches(want Binding) bool {
	action := normalizeAction(want.Action)
	if action == "" || c.Action != action {
		return false
	}
	resource := strings.TrimSpace(want.ResourceID)
	if (c.ResourceID != "" || resource != "") && c.ResourceID != resource {
		return false
	}
	if want.Amount != nil && c.Amount == nil && want.AmountRequired {
		return false
	}
	tolerance := amountTolerance
	if want.AmountTolerance > tolerance {
		// A small epsilon keeps "exactly one minor unit apart" inside the
		// tolerance despite float representation.
		tolerance = want.AmountTolerance + 1e-9
	}
	if c.Amount != nil && want.Amount != nil && math.Abs(*c.Amount-*want.Amount) > tolerance {
		return false
	}
	return true
}

// amountTolerance absorbs float rounding between the client's figure and the
// server's; anything a cent or more apart is a different amount.
const amountTolerance = 0.005

func normalizeAction(action string) string {
	return strings.ToLower(strings.TrimSpace(action))
}

type memoryNonceStore struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func newMemoryNonceStore() *memoryNonceStore {
	return &memoryNonceStore{seen: map[string]time.Time{}}
}

func (m *memoryNonceStore) Claim(_ context.Context, nonce string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for n, exp := range m.seen {
		if now.After(exp) {
			delete(m.seen, n)
		}
	}
	if _, used := m.seen[nonce]; used {
		return false, nil
	}
	m.seen[nonce] = now.Add(ttl)
	return true, nil
}

func (m *memoryNonceStore) Used(_ context.Context, nonce string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	exp, used := m.seen[nonce]
	return used && time.Now().Before(exp), nil
}

func sign(k []byte, body string) []byte {
	mac := hmac.New(sha256.New, k)
	mac.Write([]byte(body))
	return mac.Sum(nil)
}
