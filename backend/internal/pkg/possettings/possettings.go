// Package possettings reads a company's till rules, saved in Settings → POS
// as system_settings rows of the "pos" category. The POS module (sessions,
// cash drops) and the sales module (manual discount caps at checkout) read
// the same rows through Read, so one saved value decides everywhere.
package possettings

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Category is the system_settings category of the POS module.
const Category = "pos"

// Setting keys (system_settings.setting_key, category "pos").
const (
	KeyVarianceReasonThreshold   = "variance_reason_threshold"
	KeyVarianceApprovalThreshold = "variance_approval_threshold"
	KeyBlindClose                = "blind_close"
	KeyCashOutApprovalThreshold  = "cash_out_approval_threshold"
	KeyOpeningFloatApprovalAbove = "opening_float_approval_above"
	KeyMaxDiscountPctCashier     = "max_discount_pct_cashier"
	KeyMaxDiscountPctSupervisor  = "max_discount_pct_supervisor"
	KeyMaxDiscountPctManager     = "max_discount_pct_manager"

	KeyReturnWindowDays         = "return_window_days"
	KeyReturnFeeFreeDays        = "return_fee_free_days"
	KeyReturnChangeOfMindFeePct = "return_change_of_mind_fee_pct"

	KeyVoidPinAboveCashier    = "void_pin_above_cashier"
	KeyVoidPinAboveSupervisor = "void_pin_above_supervisor"
	KeyPriceOverridePinAbove  = "price_override_pin_above"

	KeyAcceptCash = "accept_cash"
	KeyAcceptCard = "accept_card"
	//nolint:gosec // G101: setting key name, not credentials.
	KeyAcceptStoreCredit   = "accept_store_credit"
	KeyAcceptAccountCredit = "accept_account_credit"

	KeyOfferMobilePayment = "offer_mobile_payment"
	KeyOfferBankTransfer  = "offer_bank_transfer"
	KeyOfferCheck         = "offer_check"
)

// MaxReturnWindowDays bounds the return window (ten years).
const MaxReturnWindowDays = 3650

// Till tiers a role's manual discount cap is set for (authcore
// RoleLimits.DiscountTier).
const (
	TierCashier    = "cashier"
	TierSupervisor = "supervisor"
	TierManager    = "manager"
)

// Percent is a saved percentage; Set is false when the company never saved
// one (or saved garbage), and the built-in value applies.
type Percent struct {
	Value float64
	Set   bool
}

// Settings are in major units of the company currency. A counted cash
// difference of more than ReasonThreshold needs a note, and more than
// ApprovalThreshold a supervisor's approval. BlindClose hides the expected
// cash from the closer. A drop of more than CashOutApprovalThreshold needs a
// supervisor (0: no limit). A cashier opening with more than
// OpeningFloatApprovalAbove needs a supervisor (0: never; each register's
// usual float is the register's own opening_balance). The discount caps
// are the largest manual discount, in percent of the sale, a role of that
// till tier gives without approval.
type Settings struct {
	ReasonThreshold           float64
	ApprovalThreshold         float64
	BlindClose                bool
	CashOutApprovalThreshold  float64
	OpeningFloatApprovalAbove float64
	MaxDiscountCashier        Percent
	MaxDiscountSupervisor     Percent
	MaxDiscountManager        Percent

	// Returns (the pos.return.policy rule reads them as inputs): a sale older
	// than ReturnWindowDays cannot be returned; a change-of-mind return after
	// ReturnFeeFreeDays carries ReturnChangeOfMindFeePct restocking fee.
	ReturnWindowDays         int
	ReturnFeeFreeDays        int
	ReturnChangeOfMindFeePct float64

	// Voids and price overrides (pos.overring.policy inputs): voiding a sale
	// of more than this needs a manager's PIN, for a cashier and for a
	// supervisor; a cashier's price cut of more than PriceOverridePinAbove too,
	// once the company saved that limit (PriceOverridePinSaved).
	VoidPinAboveCashier    float64
	VoidPinAboveSupervisor float64
	PriceOverridePinAbove  float64
	PriceOverridePinSaved  bool

	// Accepted tenders at checkout; a refused tender fails the sale. Gift
	// cards are switched with the till's gift-card feature (pos_gift_cards).
	AcceptCash, AcceptCard, AcceptStoreCredit, AcceptAccountCredit bool

	// Payments the till shows a button for. They never refuse a sale:
	// checkout has always taken these tenders from API callers.
	OfferMobilePayment, OfferBankTransfer, OfferCheck bool

	// Tables and kitchen (hospitality.go). KitchenPaperNarrow says the kitchen
	// printers on the network print on 58 mm paper instead of 80 mm.
	KitchenPrinters    KitchenPrinters
	KitchenPaperNarrow bool
	ServiceCharge      ServiceCharge
}

// Defaults are what a company that never saved anything gets: today's
// behaviour, including the numbers the shipped return and void rules carried.
var Defaults = Settings{
	ReasonThreshold: 5, ApprovalThreshold: 20,
	ReturnWindowDays: 60, ReturnFeeFreeDays: 14, ReturnChangeOfMindFeePct: 15,
	VoidPinAboveCashier: 500, VoidPinAboveSupervisor: 2000, PriceOverridePinAbove: 100,
	AcceptCash: true, AcceptCard: true, AcceptStoreCredit: true, AcceptAccountCredit: true,
	ServiceCharge: ServiceCharge{Taxed: true, DineIn: true},
}

// TenderAccepted reports whether the company takes a tender class
// ("cash", "card", "store_credit", "account"); other classes (gift cards,
// loyalty points, exchange credit, bank) are not switched here.
func (s Settings) TenderAccepted(class string) bool {
	switch class {
	case "cash":
		return s.AcceptCash
	case "card":
		return s.AcceptCard
	case "store_credit":
		return s.AcceptStoreCredit
	case "account":
		return s.AcceptAccountCredit
	}
	return true
}

type ctxKey struct{}

// WithContext carries a company's settings to code that has no repository
// (the logic-rule evaluators), so the rules see the saved values.
func WithContext(ctx context.Context, s Settings) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// FromContext is the settings WithContext attached, else the defaults.
func FromContext(ctx context.Context) Settings {
	if s, ok := ctx.Value(ctxKey{}).(Settings); ok {
		return s
	}
	return Defaults
}

// DiscountCap is the manual discount cap of a till tier: the company's saved
// value, else builtIn (the role's cap from authcore/rbac_catalog.generated.go). A role
// outside the till tiers keeps builtIn.
func (s Settings) DiscountCap(tier string, builtIn float64) float64 {
	var p Percent
	switch tier {
	case TierCashier:
		p = s.MaxDiscountCashier
	case TierSupervisor:
		p = s.MaxDiscountSupervisor
	case TierManager:
		p = s.MaxDiscountManager
	}
	if p.Set {
		return p.Value
	}
	return builtIn
}

// Lister lists entity rows (plugincaps.CRUDPort and the POS CRUD port both are).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Read reads the company's POS settings. A missing, negative or unreadable
// value keeps its default; an approval threshold below the reason threshold
// pulls the reason threshold down with it, so a close that needs a
// supervisor always carries a reason.
func Read(ctx context.Context, repo Lister, tenantID, companyID string) (Settings, error) {
	out := Defaults
	companyID = strings.TrimSpace(companyID)
	if companyID == "" || repo == nil {
		return out, nil
	}
	filters := map[string]any{"category": Category, "company_id": companyID, "__skip_total": true}
	if tenantID = strings.TrimSpace(tenantID); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	const pageSize int32 = 100
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := repo.List(ctx, "SystemSetting", filters, pageSize, offset)
		if err != nil {
			return Defaults, err
		}
		for _, row := range rows {
			key, _ := row["setting_key"].(string)
			out.apply(strings.TrimSpace(key), JSONValue(row["setting_value"]))
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	if out.ReasonThreshold > out.ApprovalThreshold {
		out.ReasonThreshold = out.ApprovalThreshold
	}
	return out, nil
}

func (s *Settings) apply(key string, value any) {
	amount := func(dst *float64) {
		if n, ok := Amount(value); ok {
			*dst = n
		}
	}
	percent := func(dst *Percent) {
		if n, ok := Amount(value); ok && n <= 100 {
			*dst = Percent{Value: n, Set: true}
		}
	}
	if s.applyHospitality(key, value) {
		return
	}
	switch key {
	case KeyVarianceReasonThreshold:
		amount(&s.ReasonThreshold)
	case KeyVarianceApprovalThreshold:
		amount(&s.ApprovalThreshold)
	case KeyCashOutApprovalThreshold:
		amount(&s.CashOutApprovalThreshold)
	case KeyOpeningFloatApprovalAbove:
		amount(&s.OpeningFloatApprovalAbove)
	case KeyBlindClose:
		if b, ok := value.(bool); ok {
			s.BlindClose = b
		}
	case KeyMaxDiscountPctCashier:
		percent(&s.MaxDiscountCashier)
	case KeyMaxDiscountPctSupervisor:
		percent(&s.MaxDiscountSupervisor)
	case KeyMaxDiscountPctManager:
		percent(&s.MaxDiscountManager)
	case KeyReturnWindowDays:
		if n, ok := wholeDays(value); ok && n >= 1 {
			s.ReturnWindowDays = n
		}
	case KeyReturnFeeFreeDays:
		if n, ok := wholeDays(value); ok {
			s.ReturnFeeFreeDays = n
		}
	case KeyReturnChangeOfMindFeePct:
		if n, ok := Amount(value); ok && n <= 100 {
			s.ReturnChangeOfMindFeePct = n
		}
	case KeyVoidPinAboveCashier:
		amount(&s.VoidPinAboveCashier)
	case KeyVoidPinAboveSupervisor:
		amount(&s.VoidPinAboveSupervisor)
	case KeyPriceOverridePinAbove:
		if n, ok := Amount(value); ok {
			s.PriceOverridePinAbove, s.PriceOverridePinSaved = n, true
		}
	case KeyAcceptCash, KeyAcceptCard, KeyAcceptStoreCredit, KeyAcceptAccountCredit:
		if b, ok := value.(bool); ok {
			*s.tenderField(key) = b
		}
	case KeyOfferMobilePayment, KeyOfferBankTransfer, KeyOfferCheck:
		if b, ok := value.(bool); ok {
			*s.offerField(key) = b
		}
	}
}

func (s *Settings) offerField(key string) *bool {
	switch key {
	case KeyOfferMobilePayment:
		return &s.OfferMobilePayment
	case KeyOfferBankTransfer:
		return &s.OfferBankTransfer
	}
	return &s.OfferCheck
}

func (s *Settings) tenderField(key string) *bool {
	switch key {
	case KeyAcceptCash:
		return &s.AcceptCash
	case KeyAcceptCard:
		return &s.AcceptCard
	case KeyAcceptStoreCredit:
		return &s.AcceptStoreCredit
	}
	return &s.AcceptAccountCredit
}

// wholeDays reads a whole number of days from 0 to MaxReturnWindowDays.
func wholeDays(value any) (int, bool) {
	n, ok := Amount(value)
	if !ok || n != float64(int(n)) || n > MaxReturnWindowDays {
		return 0, false
	}
	return int(n), true
}

// JSONValue decodes a setting_value column (jsonb) to a Go value. Rows saved
// from the settings page hold JSON text, so "2" and 2 both read as 2.
func JSONValue(raw any) any {
	var text []byte
	switch v := raw.(type) {
	case json.RawMessage:
		text = v
	case []byte:
		text = v
	case string:
		text = []byte(v)
	default:
		return raw
	}
	var decoded any
	if err := json.Unmarshal(text, &decoded); err != nil {
		return strings.TrimSpace(string(text))
	}
	if s, ok := decoded.(string); ok {
		// A value stored as a JSON string of JSON ("\"2\"" or "\"true\"").
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			return inner
		}
	}
	return decoded
}

// Amount reads a non-negative finite number (at most 1e12) from a decoded
// setting value.
func Amount(value any) (float64, bool) {
	var n float64
	switch v := value.(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		n = f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		n = f
	default:
		return 0, false
	}
	if n < 0 || n != n || n > 1e12 {
		return 0, false
	}
	return n, true
}

// MaxAmount bounds a till amount (numeric(14,4) holds less than 1e10).
const MaxAmount = 1e9

// ValidateRow refuses a "pos" setting the till cannot use: an unknown key, an
// amount that is not a number from 0 to MaxAmount, a percentage outside 0 to
// 100, or a switch that is not true/false. Other categories pass.
func ValidateRow(category, key string, raw any) error {
	if strings.ToLower(strings.TrimSpace(category)) != Category {
		return nil
	}
	value := JSONValue(raw)
	if known, err := validateHospitality(strings.TrimSpace(key), value); known {
		return err
	}
	switch strings.TrimSpace(key) {
	case KeyVarianceReasonThreshold, KeyVarianceApprovalThreshold, KeyCashOutApprovalThreshold,
		KeyOpeningFloatApprovalAbove:
		if n, ok := Amount(value); !ok || n > MaxAmount {
			return fmt.Errorf("%s must be an amount from 0 to %.0f", key, MaxAmount)
		}
	case KeyMaxDiscountPctCashier, KeyMaxDiscountPctSupervisor, KeyMaxDiscountPctManager:
		if n, ok := Amount(value); !ok || n > 100 {
			return fmt.Errorf("%s must be a percentage from 0 to 100", key)
		}
	case KeyVoidPinAboveCashier, KeyVoidPinAboveSupervisor, KeyPriceOverridePinAbove:
		if n, ok := Amount(value); !ok || n > MaxAmount {
			return fmt.Errorf("%s must be an amount from 0 to %.0f", key, MaxAmount)
		}
	case KeyReturnWindowDays:
		if n, ok := wholeDays(value); !ok || n < 1 {
			return fmt.Errorf("%s must be a whole number of days from 1 to %d", key, MaxReturnWindowDays)
		}
	case KeyReturnFeeFreeDays:
		if _, ok := wholeDays(value); !ok {
			return fmt.Errorf("%s must be a whole number of days from 0 to %d", key, MaxReturnWindowDays)
		}
	case KeyReturnChangeOfMindFeePct:
		if n, ok := Amount(value); !ok || n > 100 {
			return fmt.Errorf("%s must be a percentage from 0 to 100", key)
		}
	case KeyBlindClose, KeyAcceptCash, KeyAcceptCard, KeyAcceptStoreCredit, KeyAcceptAccountCredit,
		KeyOfferMobilePayment, KeyOfferBankTransfer, KeyOfferCheck:
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be true or false", key)
		}
	default:
		return fmt.Errorf("%q is not a POS setting", key)
	}
	return nil
}

// otherDrawerTender pairs the two tenders a till cannot do without both: with
// cash and card both off it has no way to be paid.
var otherDrawerTender = map[string]string{KeyAcceptCash: KeyAcceptCard, KeyAcceptCard: KeyAcceptCash}

// OtherDrawerTender is the key that must stay on when key (accept_cash or
// accept_card) is switched off; ok is false for any other key.
func OtherDrawerTender(key string) (other string, ok bool) {
	other, ok = otherDrawerTender[strings.TrimSpace(key)]
	return other, ok
}

// SettingOn reads a saved switch value; a missing or unreadable one is on
// (every tender's default).
func SettingOn(raw any) bool {
	b, ok := JSONValue(raw).(bool)
	return !ok || b
}

// ErrNoDrawerTender refuses settings that turn off both cash and card.
var ErrNoDrawerTender = fmt.Errorf("keep cash or card on: the till needs a way to be paid")
