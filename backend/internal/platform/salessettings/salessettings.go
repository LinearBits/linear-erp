// Package salessettings is the company's Sales & CRM settings (Settings >
// Sales & CRM): system_settings rows of the "sales" category. Every key here
// has a reader; Validate refuses any other key and any value out of range, so
// a saved setting can never break invoicing. Readers use Load, which falls back
// to the default for a missing or unreadable value.
package salessettings

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Category is the system_settings category of these settings.
const Category = "sales"

// Setting keys.
const (
	KeyPaymentTerms          = "default_payment_terms"
	KeyQuotationValidityDays = "quotation_validity_days"
	KeyQuotationTerms        = "quotation_terms"
	KeyQuotationPrefix       = "quotation_prefix"
	KeySalesOrderPrefix      = "sales_order_prefix"
	KeyCreditLimitAction     = "credit_limit_action"
	KeyOverdueHoldDays       = "overdue_hold_days"
	KeyOrderInvoiceStatus    = "order_invoice_status"
	KeyDefaultWarehouseID    = "default_warehouse_id"
	KeyInvoiceFooter         = "invoice_footer"
	KeyCreditNoteWindowDays  = "credit_note_window_days"
	KeyCreditCheckInvoices   = "credit_check_invoices"
	KeyGiftCardValidity      = "gift_card_validity_months"
	KeyGiftCardAutoBreakage  = "gift_card_auto_breakage"
	KeyAllowBackorders       = "allow_backorders"
	KeyShareLinks            = "share_links_enabled"
	KeyShareLinkDays         = "share_link_days"
	KeyPaymentInstructions   = "payment_instructions"
	KeyLayaway               = "layaway"
	KeyLayawayDays           = "layaway_days"
	KeyLayawayFirstPercent   = "layaway_first_percent"
	KeyLayawayKeepPercent    = "layaway_keep_percent"
	KeyLayawayKeepAccountID  = "layaway_keep_account_id"
	KeyInvoiceQR             = "invoice_qr"
	KeyEInvoiceAttach        = "einvoice_attach"
)

// DefaultPaymentTerms is what an invoice falls due by when neither the
// invoice, its order nor its customer names terms and the company never chose.
const DefaultPaymentTerms = "net_30"

// PaymentTerms are the terms a company default or a customer may hold, with
// the days until due.
var PaymentTerms = map[string]int{
	"immediate": 0,
	"net_7":     7,
	"net_15":    15,
	"net_30":    30,
	"net_45":    45,
	"net_60":    60,
	"net_90":    90,
}

// IsPaymentTerms reports whether v is one of PaymentTerms.
func IsPaymentTerms(v string) bool {
	_, ok := PaymentTerms[strings.TrimSpace(v)]
	return ok
}

// PaymentTermsLabel is how stored terms read on a document: "Net 30".
func PaymentTermsLabel(terms string) string {
	if days, ok := strings.CutPrefix(terms, "net_"); ok {
		return "Net " + days
	}
	if terms == "immediate" {
		return "Due on receipt"
	}
	return terms
}

// Credit limit actions: an order past the customer's limit waits for
// approval, or is refused.
const (
	CreditActionApproval = "approval"
	CreditActionBlock    = "block"
)

// Statuses an invoice made from a sales order starts in.
const (
	OrderInvoiceSent  = "sent"
	OrderInvoiceDraft = "draft"
)

// Limits on the values.
const (
	MaxQuotationValidityDays = 365
	MaxHoldDays              = 365
	MaxCreditNoteWindowDays  = 3650
	MaxTextLength            = 2000
	MaxPrefixLength          = 10
	MaxGiftCardValidity      = 120
	MaxShareLinkDays         = 365
	MaxLayawayDays           = 730
)

// Settings are one company's Sales & CRM settings.
type Settings struct {
	PaymentTerms string
	// QuotationValidityDays: a new quotation is valid this many days; 0 means
	// it never expires.
	QuotationValidityDays int
	QuotationTerms        string
	QuotationPrefix       string
	SalesOrderPrefix      string
	CreditLimitAction     string
	// OverdueHoldDays: an order for a customer with an invoice more than this
	// many days overdue is held like one past the credit limit; 0 is off.
	OverdueHoldDays    int
	OrderInvoiceStatus string
	DefaultWarehouseID string
	InvoiceFooter      string
	// CreditNoteWindowDays: a credit note may credit an invoice no older than
	// this many days; 0 is no limit.
	CreditNoteWindowDays int
	// CreditCheckInvoices: issuing a sales invoice that is not from an order
	// checks the customer's credit limit like confirming an order does.
	CreditCheckInvoices bool
	// GiftCardValidityMonths: a gift card issued or sold without an expiry
	// expires this many months after its issue day; 0 means it never expires.
	GiftCardValidityMonths int
	// GiftCardAutoBreakage: a daily run takes the value left on expired gift
	// cards to gift card breakage income.
	GiftCardAutoBreakage bool
	// AllowBackorders: a sales order short of stock can be confirmed. It holds
	// what there is and waits for the rest, which is set aside for it when it
	// arrives.
	AllowBackorders bool
	// ShareLinks: quotations, orders, invoices and statements can be opened by
	// a link, without an account, and their emails carry one.
	ShareLinks bool
	// ShareLinkDays: such a link works this many days, and at least until the
	// document's own date (a quotation's validity, an invoice's due day).
	ShareLinkDays int
	// PaymentInstructions is how to pay, shown on an unpaid invoice opened by
	// its link: the company's bank details and a note.
	PaymentInstructions string
	// Layaway: the till may set goods aside for a customer who pays for them in
	// parts and collects them once they are paid in full.
	Layaway bool
	// LayawayDays is how long the customer has to pay, and LayawayFirstPercent
	// the least part of the total that sets the goods aside.
	LayawayDays         int
	LayawayFirstPercent int
	// LayawayKeepPercent of what was paid stays with the company when a layaway
	// is cancelled, as income on LayawayKeepAccountID; 0 pays all of it back.
	LayawayKeepPercent   int
	LayawayKeepAccountID string
	// InvoiceQR: invoices and credit notes carry a QR code with the seller,
	// its tax number, the time, the total and the tax.
	InvoiceQR bool
	// EInvoiceAttach: an emailed invoice or credit note has its electronic form
	// attached beside the PDF.
	EInvoiceAttach bool
}

// Defaults are the settings of a company that never saved any; they are how
// the module behaved before the settings existed.
func Defaults() Settings {
	return Settings{
		PaymentTerms:          DefaultPaymentTerms,
		QuotationValidityDays: 30,
		QuotationPrefix:       "QT",
		SalesOrderPrefix:      "SO",
		CreditLimitAction:     CreditActionApproval,
		OrderInvoiceStatus:    OrderInvoiceSent,
		ShareLinkDays:         30,
		LayawayDays:           30,
		LayawayFirstPercent:   20,
	}
}

// Lister reads system_settings rows (plugincaps.CRUDPort satisfies it).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Load reads the company's settings. A missing company reads the defaults.
// Each value that is missing or fails Validate keeps its default.
func Load(ctx context.Context, crud Lister, companyID string) (Settings, error) {
	out := Defaults()
	companyID = strings.TrimSpace(companyID)
	if companyID == "" || crud == nil {
		return out, nil
	}
	filters := map[string]any{"category": Category, "company_id": companyID, "__skip_total": true}
	const pageSize int32 = 100
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := crud.List(ctx, "SystemSetting", filters, pageSize, offset)
		if err != nil {
			return Defaults(), err
		}
		for _, row := range rows {
			out.apply(strings.TrimSpace(conv.AsString(row["setting_key"])), DecodeValue(row["setting_value"]))
		}
		if len(rows) < int(pageSize) {
			return out, nil
		}
	}
}

func (s *Settings) apply(key string, value any) {
	if Validate(key, value) != nil {
		return
	}
	switch key {
	case KeyPaymentTerms:
		s.PaymentTerms = strings.TrimSpace(value.(string))
	case KeyQuotationValidityDays:
		s.QuotationValidityDays, _ = intValue(value)
	case KeyQuotationTerms:
		s.QuotationTerms = strings.TrimSpace(value.(string))
	case KeyQuotationPrefix:
		s.QuotationPrefix = strings.TrimSpace(value.(string))
	case KeySalesOrderPrefix:
		s.SalesOrderPrefix = strings.TrimSpace(value.(string))
	case KeyCreditLimitAction:
		s.CreditLimitAction = strings.TrimSpace(value.(string))
	case KeyOverdueHoldDays:
		s.OverdueHoldDays, _ = intValue(value)
	case KeyOrderInvoiceStatus:
		s.OrderInvoiceStatus = strings.TrimSpace(value.(string))
	case KeyDefaultWarehouseID:
		s.DefaultWarehouseID = strings.TrimSpace(value.(string))
	case KeyInvoiceFooter:
		s.InvoiceFooter = strings.TrimSpace(value.(string))
	case KeyCreditNoteWindowDays:
		s.CreditNoteWindowDays, _ = intValue(value)
	case KeyCreditCheckInvoices:
		s.CreditCheckInvoices = value.(bool)
	case KeyGiftCardValidity:
		s.GiftCardValidityMonths, _ = intValue(value)
	case KeyGiftCardAutoBreakage:
		s.GiftCardAutoBreakage = value.(bool)
	case KeyAllowBackorders:
		s.AllowBackorders = value.(bool)
	case KeyShareLinks:
		s.ShareLinks = value.(bool)
	case KeyShareLinkDays:
		s.ShareLinkDays, _ = intValue(value)
	case KeyPaymentInstructions:
		s.PaymentInstructions = strings.TrimSpace(value.(string))
	case KeyLayaway:
		s.Layaway = value.(bool)
	case KeyLayawayDays:
		s.LayawayDays, _ = intValue(value)
	case KeyLayawayFirstPercent:
		s.LayawayFirstPercent, _ = intValue(value)
	case KeyLayawayKeepPercent:
		s.LayawayKeepPercent, _ = intValue(value)
	case KeyLayawayKeepAccountID:
		s.LayawayKeepAccountID = strings.TrimSpace(value.(string))
	case KeyInvoiceQR:
		s.InvoiceQR = value.(bool)
	case KeyEInvoiceAttach:
		s.EInvoiceAttach = value.(bool)
	}
}

var prefixRe = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// Validate checks one setting's decoded value (DecodeValue). A key this
// package does not know is refused: a sales setting nothing reads is a bug.
func Validate(key string, value any) error {
	text, isText := value.(string)
	switch key {
	case KeyPaymentTerms:
		if !isText || !IsPaymentTerms(text) {
			return apperr.Validation("default payment terms must be one of: immediate, net_7, net_15, net_30, net_45, net_60, net_90")
		}
	case KeyQuotationValidityDays:
		return intInRange("quotation validity", value, 0, MaxQuotationValidityDays)
	case KeyOverdueHoldDays:
		return intInRange("overdue hold", value, 0, MaxHoldDays)
	case KeyCreditNoteWindowDays:
		return intInRange("credit note window", value, 0, MaxCreditNoteWindowDays)
	case KeyShareLinkDays:
		return intInRange("share link", value, 1, MaxShareLinkDays)
	case KeyQuotationTerms, KeyInvoiceFooter, KeyPaymentInstructions:
		if !isText {
			return apperr.Validation(key + " must be text")
		}
		if len([]rune(text)) > MaxTextLength {
			return apperr.Validation(fmt.Sprintf("%s must be at most %d characters", key, MaxTextLength))
		}
	case KeyQuotationPrefix, KeySalesOrderPrefix:
		t := strings.TrimSpace(text)
		if !isText || t == "" || len(t) > MaxPrefixLength || !prefixRe.MatchString(t) {
			return apperr.Validation(fmt.Sprintf("a number prefix must be 1 to %d letters or digits", MaxPrefixLength))
		}
	case KeyCreditLimitAction:
		if !isText || (text != CreditActionApproval && text != CreditActionBlock) {
			return apperr.Validation("credit limit action must be approval or block")
		}
	case KeyOrderInvoiceStatus:
		if !isText || (text != OrderInvoiceSent && text != OrderInvoiceDraft) {
			return apperr.Validation("order invoice status must be sent or draft")
		}
	case KeyDefaultWarehouseID:
		if !isText {
			return apperr.Validation("default warehouse must be a warehouse id")
		}
		if t := strings.TrimSpace(text); t != "" {
			if _, err := uuid.Parse(t); err != nil {
				return apperr.Validation("default warehouse must be a warehouse id")
			}
		}
	case KeyCreditCheckInvoices:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("credit check on invoices must be on or off")
		}
	case KeyGiftCardValidity:
		if n, ok := intValue(value); !ok || n < 0 || n > MaxGiftCardValidity {
			return apperr.Validation(fmt.Sprintf("gift card validity must be a whole number of months from 0 to %d (0: cards never expire)", MaxGiftCardValidity))
		}
	case KeyGiftCardAutoBreakage:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("recognising expired gift card balances automatically must be on or off")
		}
	case KeyAllowBackorders:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("confirming orders that wait for stock must be on or off")
		}
	case KeyShareLinks:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("links to documents must be on or off")
		}
	case KeyLayaway:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("setting goods aside at the till must be on or off")
		}
	case KeyLayawayDays:
		return intInRange("time to pay for goods set aside", value, 1, MaxLayawayDays)
	case KeyLayawayFirstPercent, KeyLayawayKeepPercent:
		if n, ok := intValue(value); !ok || n < 0 || n > 100 {
			return apperr.Validation("a percentage of goods set aside must be a whole number from 0 to 100")
		}
	case KeyLayawayKeepAccountID:
		if !isText || len(strings.TrimSpace(text)) > 64 {
			return apperr.Validation("the account for deposits kept must be an account id")
		}
	case KeyInvoiceQR:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("the QR code on invoices must be on or off")
		}
	case KeyEInvoiceAttach:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("attaching the electronic invoice must be on or off")
		}
	default:
		return apperr.Validation(fmt.Sprintf("%q is not a Sales & CRM setting", key))
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass, sales rows must hold a known key and a valid value.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(strings.ToLower(category)) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), DecodeValue(raw))
}

func intInRange(label string, value any, lo, hi int) error {
	n, ok := intValue(value)
	if !ok || n < lo || n > hi {
		return apperr.Validation(fmt.Sprintf("%s days must be a whole number from %d to %d", label, lo, hi))
	}
	return nil
}

func intValue(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		if v != float64(int(v)) {
			return 0, false
		}
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	case json.Number:
		n, err := strconv.Atoi(v.String())
		return n, err == nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	}
	return 0, false
}

// DecodeValue decodes a setting_value (jsonb, or the JSON text the settings
// page sends) to a Go value: "\"net_30\"" and "net_30" both read as net_30,
// "30" as 30.
func DecodeValue(raw any) any {
	var text []byte
	switch v := raw.(type) {
	case nil:
		return nil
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
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			if _, isText := inner.(string); isText {
				return inner
			}
		}
		return s
	}
	return decoded
}

// Reader reads a customer and the settings rows (plugincaps.CRUDPort
// satisfies it).
type Reader interface {
	Lister
	Get(ctx context.Context, entity string, id string) (map[string]any, error)
}

// ResolvePaymentTerms is the one precedence order for a sales invoice's
// terms when the invoice (or its order) names none: the customer's own terms,
// else the company default, else DefaultPaymentTerms.
func ResolvePaymentTerms(ctx context.Context, crud Reader, companyID, customerID string) (string, error) {
	if customerID = strings.TrimSpace(customerID); customerID != "" && crud != nil {
		customer, err := crud.Get(ctx, "Customer", customerID)
		if err != nil && !apperr.IsNotFound(err) {
			return "", err
		}
		if terms := strings.TrimSpace(conv.AsString(customer["payment_terms"])); terms != "" {
			return terms, nil
		}
	}
	settings, err := Load(ctx, crud, companyID)
	if err != nil {
		return "", err
	}
	return settings.PaymentTerms, nil
}
