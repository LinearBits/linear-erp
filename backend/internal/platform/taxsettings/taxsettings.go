// Package taxsettings is the company's tax settings (Settings > Tax):
// system_settings rows of the "tax" category. Every key here has a reader;
// Validate refuses any other key and any value it cannot use, so a saved
// setting can never break invoicing. Readers use Load, which falls back to
// the default for a missing or unreadable value.
package taxsettings

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Category is the system_settings category of these settings.
const Category = "tax"

// Setting keys.
const (
	// KeyPurchasePricesIncludeTax: supplier prices on purchase orders and
	// bills already contain the tax, which is backed out of them.
	KeyPurchasePricesIncludeTax = "purchase_prices_include_tax"
	// KeyFilingFrequency is how often the company files VAT: the VAT report
	// opens on, and a new return covers, the last full month or quarter (read
	// by the tenant app's TaxReportList and Generate tax return dialog).
	KeyFilingFrequency = "filing_frequency"
	// KeyTaxOnDeposits: the tax in a deposit is booked when the deposit comes
	// in, and taken off again when its invoice books the whole tax. Off, tax is
	// booked by the invoice only.
	KeyTaxOnDeposits = "tax_on_deposits"
)

// Filing frequencies.
const (
	FilingQuarterly = "quarterly"
	FilingMonthly   = "monthly"
)

// Settings are a company's tax settings.
type Settings struct {
	PurchasePricesIncludeTax bool
	FilingFrequency          string
	TaxOnDeposits            bool
}

// Defaults are the settings of a company that never saved any: today's
// behaviour (supplier prices before tax, quarterly VAT returns).
func Defaults() Settings {
	return Settings{FilingFrequency: FilingQuarterly}
}

// Lister lists settings rows (plugincaps.CRUDPort satisfies it).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Load reads the company's tax settings. A missing company reads the
// defaults; a bad saved value keeps its default.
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

// PurchasePricesIncludeTax reports whether the company's supplier prices
// include tax (false unless saved).
func PurchasePricesIncludeTax(ctx context.Context, crud Lister, companyID string) (bool, error) {
	s, err := Load(ctx, crud, companyID)
	return s.PurchasePricesIncludeTax, err
}

func (s *Settings) apply(key string, value any) {
	if Validate(key, value) != nil {
		return
	}
	switch key {
	case KeyPurchasePricesIncludeTax:
		s.PurchasePricesIncludeTax, _ = boolValue(value)
	case KeyFilingFrequency:
		s.FilingFrequency = strings.TrimSpace(value.(string))
	case KeyTaxOnDeposits:
		s.TaxOnDeposits, _ = boolValue(value)
	}
}

// Validate refuses an unknown tax setting or a value its reader cannot use.
func Validate(key string, value any) error {
	text, isText := value.(string)
	text = strings.TrimSpace(text)
	switch key {
	case KeyPurchasePricesIncludeTax:
		if _, ok := boolValue(value); !ok {
			return apperr.Validation("supplier prices include tax must be true or false")
		}
	case KeyFilingFrequency:
		if !isText || (text != FilingQuarterly && text != FilingMonthly) {
			return apperr.Validation("the filing frequency must be quarterly or monthly")
		}
	case KeyTaxOnDeposits:
		if _, ok := boolValue(value); !ok {
			return apperr.Validation("booking tax on deposits must be true or false")
		}
	default:
		return apperr.Validation(fmt.Sprintf("%q is not a tax setting", key))
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass, tax rows must hold a known key and a valid value.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(strings.ToLower(category)) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), DecodeValue(raw))
}

func boolValue(value any) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case string:
		switch strings.TrimSpace(v) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

// DecodeValue decodes a setting_value (jsonb, or the JSON text the settings
// page sends) to a Go value: "true" reads as true, "\"monthly\"" and
// "monthly" both as monthly.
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
			if _, isBool := inner.(bool); isBool {
				return inner
			}
			if _, isText := inner.(string); isText {
				return inner
			}
		}
		return s
	}
	return decoded
}
