// Package tender classifies POS/sales payment methods. POS session totals,
// checkout tender resolution, voids, returns and the sale journal all bucket a
// method through Classify so a tender means the same thing everywhere:
// "credit" is the customer's account (on account), and mobile wallets and
// online gateways are card-like electronic tenders settled through card
// clearing.
package tender

import "strings"

// Class is the accounting/drawer bucket of a payment method.
type Class string

const (
	Unknown     Class = ""
	Cash        Class = "cash"         // enters the physical drawer
	Card        Class = "card"         // card terminal, mobile wallet or online gateway
	Account     Class = "account"      // charged to the customer's account (receivable)
	StoreCredit Class = "store_credit" // customer store credit
	GiftCard    Class = "gift_card"
	Loyalty     Class = "loyalty"
	Bank        Class = "bank" // bank transfer, cheque
	Other       Class = "other"
)

// Canonical breakdown keys (Key).
const (
	KeyCash          = "cash"
	KeyCard          = "card"
	KeyMobile        = "mobile"
	KeyAccountCredit = "account_credit"
	KeyStoreCredit   = "store_credit"
	KeyGiftCard      = "gift_card"
	KeyLoyalty       = "loyalty_points"
	KeyBankTransfer  = "bank_transfer"
	KeyUnallocated   = "unallocated"
)

// Normalize lower-cases and trims a method and maps spaces/dashes to "_".
func Normalize(method string) string {
	m := strings.ToLower(strings.TrimSpace(method))
	m = strings.NewReplacer(" ", "_", "-", "_").Replace(m)
	return m
}

var exact = map[string]Class{
	"cash": Cash, "cash_payment": Cash,

	"card": Card, "card_payment": Card, "credit_card": Card, "debit_card": Card, "debit": Card,
	"bank_card": Card, "pos_card": Card, "visa": Card, "mastercard": Card, "amex": Card,
	"contactless": Card, "nfc": Card, "terminal": Card, "online": Card, "online_payment": Card,
	"gateway": Card, "paypal": Card,

	"mobile": Card, "mobile_payment": Card, "mobile_wallet": Card, "wallet": Card, "e_wallet": Card,
	"ewallet": Card, "apple_pay": Card, "google_pay": Card, "samsung_pay": Card, "mpesa": Card,
	"m_pesa": Card, "venmo": Card, "vodafone_cash": Card, "orange_cash": Card, "etisalat_cash": Card,

	"credit": Account, "account_credit": Account, "account": Account, "on_account": Account,
	"customer_credit": Account, "charge_account": Account, "customer_account": Account,

	"store_credit": StoreCredit,

	"gift_card": GiftCard, "giftcard": GiftCard, "gift_certificate": GiftCard,

	"loyalty": Loyalty, "loyalty_points": Loyalty, "points": Loyalty,

	"bank_transfer": Bank, "bank": Bank, "transfer": Bank, "wire": Bank, "wire_transfer": Bank,
	"cheque": Bank, "check": Bank, "instapay": Bank,
}

var mobileKeys = map[string]bool{
	"mobile": true, "mobile_payment": true, "mobile_wallet": true, "wallet": true, "e_wallet": true,
	"ewallet": true, "apple_pay": true, "google_pay": true, "samsung_pay": true, "mpesa": true,
	"m_pesa": true, "venmo": true, "vodafone_cash": true, "orange_cash": true, "etisalat_cash": true,
}

// Classify buckets a payment method. Exact names win; unknown names fall back
// to conservative markers ("gift", "loyalty", "store_credit" before "card", so
// a gift card is never card revenue). Anything unrecognised is Other, never
// cash: only a known cash tender enters the drawer.
func Classify(method string) Class {
	m := Normalize(method)
	if m == "" {
		return Unknown
	}
	if c, ok := exact[m]; ok {
		return c
	}
	switch {
	case strings.Contains(m, "gift"):
		return GiftCard
	case strings.Contains(m, "loyalty"):
		return Loyalty
	case strings.Contains(m, "store_credit"):
		return StoreCredit
	case strings.Contains(m, "account"), strings.Contains(m, "customer_credit"):
		return Account
	case strings.Contains(m, "card"), strings.Contains(m, "paypal"),
		strings.Contains(m, "gateway"), strings.Contains(m, "online"), strings.Contains(m, "wallet"):
		return Card
	case strings.Contains(m, "transfer"), strings.Contains(m, "cheque"), strings.HasPrefix(m, "bank"):
		return Bank
	}
	return Other
}

// IsCash reports a drawer-cash tender.
func IsCash(method string) bool { return Classify(method) == Cash }

// IsCard reports a card-like electronic tender (card, mobile wallet, online).
func IsCard(method string) bool { return Classify(method) == Card }

// IsMobile reports a mobile-wallet tender (still Card class, own session total).
func IsMobile(method string) bool { return Key(method) == KeyMobile }

// IsAccount reports a tender charged to the customer's account.
func IsAccount(method string) bool { return Classify(method) == Account }

// Key is the stable breakdown key for session summaries and reports. Mobile
// wallets keep their own key (they are still Card class).
func Key(method string) string {
	m := Normalize(method)
	if m == "split" {
		return KeyUnallocated
	}
	switch Classify(m) {
	case Unknown:
		return "unknown"
	case Cash:
		return KeyCash
	case Card:
		if mobileKeys[m] {
			return KeyMobile
		}
		return KeyCard
	case Account:
		return KeyAccountCredit
	case StoreCredit:
		return KeyStoreCredit
	case GiftCard:
		return KeyGiftCard
	case Loyalty:
		return KeyLoyalty
	case Bank:
		if m == "bank" || m == "transfer" || m == "bank_transfer" {
			return KeyBankTransfer
		}
	}
	return m
}
