package types

import (
	"strings"
	"time"

	"golang.org/x/text/currency"

	"github.com/LinearBits/linear-erp/internal/platform/countrydefaults"
	"github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// Document lock actions.
const (
	DocumentLockActionLock    = "lock"
	DocumentLockActionRefresh = "refresh"
	DocumentLockActionUnlock  = "unlock"
	DocumentLockActionCheck   = "check"
)

// Lockable document types.
var documentLockTypes = map[string]bool{"Document": true}

const (
	defaultDocumentLockTTL = 5 * time.Minute
	maxDocumentLockTTL     = 60 * time.Minute
)

// DocumentLockRequest takes, refreshes, releases or checks an edit lock.
type DocumentLockRequest struct {
	Action       string `json:"action"`
	DocumentID   string `json:"document_id"`
	DocumentType string `json:"document_type"`
	TTLMinutes   int    `json:"ttl_minutes"`
}

func (r *DocumentLockRequest) Validate() error {
	switch r.Action {
	case DocumentLockActionLock, DocumentLockActionRefresh, DocumentLockActionUnlock, DocumentLockActionCheck:
	default:
		return errors.Validation("action must be lock, refresh, unlock or check")
	}
	if strings.TrimSpace(r.DocumentID) == "" {
		return errors.Validation("document_id is required")
	}
	if !documentLockTypes[r.DocumentType] {
		return errors.Validation("document_type is not lockable")
	}
	if r.TTLMinutes < 0 || time.Duration(r.TTLMinutes)*time.Minute > maxDocumentLockTTL {
		return errors.Validation("ttl_minutes must be between 1 and 60")
	}
	return nil
}

// TTL is the requested lock lifetime, or the default when none was given.
func (r DocumentLockRequest) TTL() time.Duration {
	if r.TTLMinutes == 0 {
		return defaultDocumentLockTTL
	}
	return time.Duration(r.TTLMinutes) * time.Minute
}

// DocumentLockResponse reports a lock. Locked is true when the caller holds the
// lock after lock/refresh, or when anyone holds it after unlock/check.
type DocumentLockResponse struct {
	Locked       bool       `json:"locked"`
	DocumentType string     `json:"document_type"`
	DocumentID   string     `json:"document_id"`
	LockedBy     string     `json:"locked_by,omitempty"`
	LockedAt     *time.Time `json:"locked_at,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	Error        string     `json:"error,omitempty"`
}

// PublicRegisterCustomerRequest is an anonymous signup. On a tenant host it
// creates a customer account for the store named by CompanyID; on the apex
// domain it creates a workspace owner (setup_admin) who then onboards a tenant.
type PublicRegisterCustomerRequest struct {
	FullName       string `json:"full_name"`
	Email          string `json:"email"`
	Password       string `json:"password"`
	Phone          string `json:"phone"`
	CompanyID      string `json:"company_id"`
	TurnstileToken string `json:"turnstile_token"`
}

func (r *PublicRegisterCustomerRequest) Normalize() {
	r.FullName = strings.TrimSpace(r.FullName)
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Phone = strings.TrimSpace(r.Phone)
	r.CompanyID = strings.TrimSpace(r.CompanyID)
}

func (r *PublicRegisterCustomerRequest) Validate() error {
	if r.FullName == "" || len(r.FullName) > 200 {
		return errors.Validation("name is required (at most 200 characters)")
	}
	if err := validation.Email("email", r.Email); err != nil {
		return err
	}
	if r.Password == "" {
		return errors.Validation("password is required")
	}
	if len(r.Phone) > 40 {
		return errors.Validation("phone is too long")
	}
	return nil
}

// PublicRegisterCustomerResponse reports a completed signup.
type PublicRegisterCustomerResponse struct {
	UserID               string `json:"user_id"`
	Email                string `json:"email"`
	VerificationRequired bool   `json:"verification_required"`
}

// ProvisionTenantRequest is the workspace a signed-up owner sets up: the store,
// its web address and what the till needs on day one.
type ProvisionTenantRequest struct {
	// StoreName names the workspace and its first company.
	StoreName string `json:"store_name"`
	// Host is the workspace subdomain label, e.g. "spicehouse".
	Host string `json:"host"`
	// Currency is the company's base currency (ISO 4217); empty means the
	// country's currency.
	Currency string `json:"currency"`
	// Timezone is the company's IANA time zone; empty means the country's
	// (Africa/Cairo for Egypt), else UTC.
	Timezone string `json:"timezone"`
	// Industry is the kind of shop, e.g. "retail" or "clothing".
	Industry string `json:"industry"`
	// Country is the company's country (English name, e.g. "Egypt"); optional.
	Country string `json:"country"`
	Phone   string `json:"phone"`
	// SalesTaxRate is the percentage the shop charges on sales; 0 when it
	// charges none. A positive rate becomes the company's default tax zone.
	// Omitted, it is the country's standard rate (14% VAT in Egypt, and for
	// an EGP shop naming no country; localepack.StandardSalesTax).
	SalesTaxRate *float64 `json:"sales_tax_rate"`
	// PricesIncludeTax is whether the shop's prices already include that tax;
	// omitted, it follows the country's custom (included in Egypt).
	PricesIncludeTax *bool `json:"prices_include_tax"`
	// OwnerPOSPIN is the till PIN (4 to 8 digits) of the owner's employee
	// record; empty leaves it to be set later.
	OwnerPOSPIN string `json:"owner_pos_pin"`
	// OwnerEmail is who owns a workspace a platform operator provisions:
	// they sign in with LinearBits under this address. Required from an
	// operator, ignored from anyone else (the caller is the owner).
	OwnerEmail string `json:"owner_email"`
	// EnabledModules optionally specifies the optional ERP modules to activate
	// at workspace creation (overriding the industry preset defaults when
	// non-nil).
	EnabledModules []string `json:"enabled_modules,omitempty"`

	salesTaxRateDefaulted bool
	// currencyGuessed: the country is not one we know and no currency came with it.
	currencyGuessed bool
}

func (r *ProvisionTenantRequest) Normalize() {
	r.StoreName = strings.TrimSpace(r.StoreName)
	r.Host = strings.ToLower(strings.TrimSpace(r.Host))
	r.Currency = strings.ToUpper(strings.TrimSpace(r.Currency))
	r.Timezone = strings.TrimSpace(r.Timezone)
	r.Industry = strings.ToLower(strings.TrimSpace(r.Industry))
	r.Country = strings.TrimSpace(r.Country)
	r.Phone = strings.TrimSpace(r.Phone)
	r.OwnerPOSPIN = strings.TrimSpace(r.OwnerPOSPIN)
	r.OwnerEmail = strings.ToLower(strings.TrimSpace(r.OwnerEmail))
	r.applyCountryDefaults()
}

// applyCountryDefaults fills what the owner left out from the country's
// usual currency, time zone and sales tax.
func (r *ProvisionTenantRequest) applyCountryDefaults() {
	d, known := countrydefaults.Lookup(r.Country)
	if !known && r.Country == "" && r.Currency != "" {
		d, known = countrydefaults.LookupByCurrency(r.Currency)
	}
	if known {
		r.Country = d.Name
	}
	if r.Currency == "" {
		if known {
			r.Currency = d.Currency
		} else {
			r.currencyGuessed = r.Country != ""
			r.Currency = "USD"
		}
	}
	if r.Timezone == "" {
		if known {
			r.Timezone = d.Timezone
		} else {
			r.Timezone = "UTC"
		}
	}
	if r.SalesTaxRate == nil {
		rate, _, _ := localepack.StandardSalesTax(r.Country, r.Currency)
		r.SalesTaxRate = &rate
		r.salesTaxRateDefaulted = true
	}
	if r.PricesIncludeTax == nil {
		include := d.PricesIncludeTax
		r.PricesIncludeTax = &include
	}
}

// SalesTaxName is what the country calls the sales tax ("VAT" in Egypt), for
// the default tax rule; "" when unknown.
func (r *ProvisionTenantRequest) SalesTaxName() string {
	_, name, _ := localepack.StandardSalesTax(r.Country, r.Currency)
	return name
}

// SalesTaxRateChosen reports whether the owner gave the sales tax rate, as
// opposed to Normalize filling in the country's standard rate.
func (r *ProvisionTenantRequest) SalesTaxRateChosen() bool {
	return !r.salesTaxRateDefaulted
}

func (r *ProvisionTenantRequest) Validate() error {
	if n := len([]rune(r.StoreName)); n < 2 || n > 120 {
		return errors.Validation("store_name must be 2 to 120 characters")
	}
	if r.currencyGuessed {
		return errors.Validation("we don't know the currency of " + r.Country + "; choose one")
	}
	unit, err := currency.ParseISO(r.Currency)
	if err != nil || unit == currency.XXX || r.Currency == "XTS" {
		return errors.Validation("currency must be a valid ISO 4217 currency code")
	}
	if r.Timezone != "" {
		if _, err := time.LoadLocation(r.Timezone); err != nil || r.Timezone == "Local" {
			return errors.Validation("timezone is not a known time zone")
		}
	}
	if len(r.Industry) > 40 {
		return errors.Validation("industry is too long")
	}
	if len([]rune(r.Country)) > 80 {
		return errors.Validation("country is too long")
	}
	if len(r.Phone) > 40 {
		return errors.Validation("phone is too long")
	}
	if r.SalesTaxRate != nil && (*r.SalesTaxRate < 0 || *r.SalesTaxRate >= 100) {
		return errors.Validation("sales_tax_rate must be a percentage from 0 to below 100")
	}
	if r.OwnerEmail != "" {
		if err := validation.Email("owner_email", r.OwnerEmail); err != nil {
			return err
		}
	}
	return nil
}

// CheckTenantHostAvailabilityRequest carries the workspace subdomain to check.
type CheckTenantHostAvailabilityRequest struct {
	Host string `json:"host"`
}

// CheckTenantHostAvailabilityResponse reports subdomain availability.
// Reason is one of "invalid", "reserved", "taken" when Available is false.
type CheckTenantHostAvailabilityResponse struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type PlatformIntegrationStatusResponse struct {
	EmailConfigured          bool   `json:"email_configured"`
	SmsConfigured            bool   `json:"sms_configured"`
	OidcConfigured           bool   `json:"oidc_configured"`
	AiConfigured             bool   `json:"ai_configured"`
	BillingConfigured        bool   `json:"billing_configured"`
	StripeWebhooksConfigured bool   `json:"stripe_webhooks_configured"`
	EmailMessage             string `json:"email_message,omitempty"`
	OidcMessage              string `json:"oidc_message,omitempty"`
	AiMessage                string `json:"ai_message,omitempty"`
	BillingMessage           string `json:"billing_message,omitempty"`
}
