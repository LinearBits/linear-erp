// Package customfields lets a company keep fields of its own on the standard
// records (customers, products, orders and so on). A field is a definition, a
// row of custom_field_definitions; its value is a key of the record's
// custom_fields column. A definition is never SQL: its key is checked here and
// reaches a query only as a bound parameter.
package customfields

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	// Column is the column a record keeps its custom values in.
	Column = "custom_fields"
	// Prefix names one custom value where a field name is expected: a filter,
	// a sort, a role's field rule, an import or export heading.
	Prefix = Column + "."

	// MaxFields is how many fields in use one record type may have.
	MaxFields = 50

	maxLabel    = 80
	maxHelp     = 200
	maxText     = 2000
	maxOptions  = 100
	maxOption   = 100
	maxAbsolute = 1e15
)

// Type is what a field holds.
type Type string

const (
	Text   Type = "text"
	Number Type = "number"
	Date   Type = "date"
	YesNo  Type = "yes_no"
	Choice Type = "choice"
)

var types = []Type{Text, Number, Date, YesNo, Choice}

// records are the record types that take custom fields, by their canonical
// entity name. Each one's table has the custom_fields column.
var records = []string{
	"Customer", "Vendor", "Product", "Employee", "SalesOrder", "PurchaseOrder", "Invoice", "Project", "FixedAsset",
	"Quotation", "SalesDelivery", "Return", "RmaRequest", "Payment", "Expense", "JournalEntry", "LeaveRequest", "PurchaseRequest",
}

// Records lists the record types that take custom fields.
func Records() []string { return slices.Clone(records) }

// RecordName is the canonical name of a record type that takes custom fields.
func RecordName(entity string) (string, bool) {
	key := entitypolicy.NormalizeEntity(entity)
	for _, name := range records {
		if entitypolicy.NormalizeEntity(name) == key {
			return name, true
		}
	}
	return "", false
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// KeyOf is the key of a name that means one custom value
// ("custom_fields.delivery_area").
func KeyOf(name string) (string, bool) {
	key, ok := strings.CutPrefix(strings.TrimSpace(name), Prefix)
	return key, ok && keyPattern.MatchString(key)
}

// Field is one definition.
type Field struct {
	ID string `json:"id"`
	// CompanyID is the one company that has the field; empty means every
	// company of the workspace.
	CompanyID string   `json:"company_id"`
	Entity    string   `json:"entity"`
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Type      Type     `json:"type"`
	Options   []string `json:"options"`
	Help      string   `json:"help"`
	// Required is asked of whoever fills the record's custom fields in; a
	// record made without them (a sale's invoice, a customer added at the till)
	// is not held to it.
	Required bool `json:"required"`
	InList   bool `json:"in_list"`
	Position int  `json:"position"`
	// Retired fields are off the screens and take no new value. The records
	// keep what they hold.
	Retired bool `json:"retired"`
}

// Name is the field's name where a field name is expected.
func (f Field) Name() string { return Prefix + f.Key }

func fieldError(field, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": field})
}

// Check tidies a definition before it is saved and refuses one that is not
// complete. The key is not checked: NewKey makes it.
func (f Field) Check() (Field, error) {
	name, ok := RecordName(f.Entity)
	if !ok {
		return f, fieldError("entity", fmt.Sprintf("%q cannot have fields of your own", f.Entity))
	}
	f.Entity = name
	f.Label = oneLine(f.Label)
	if f.Label == "" || utf8.RuneCountInString(f.Label) > maxLabel {
		return f, fieldError("label", fmt.Sprintf("give the field a name of up to %d characters", maxLabel))
	}
	f.Help = oneLine(f.Help)
	if utf8.RuneCountInString(f.Help) > maxHelp {
		return f, fieldError("help", fmt.Sprintf("keep the hint within %d characters", maxHelp))
	}
	if !slices.Contains(types, f.Type) {
		return f, fieldError("type", "choose text, number, date, yes or no, or a list of choices")
	}
	options := make([]string, 0, len(f.Options))
	if f.Type == Choice {
		for _, option := range f.Options {
			option = oneLine(option)
			if option == "" {
				continue
			}
			if utf8.RuneCountInString(option) > maxOption {
				return f, fieldError("options", fmt.Sprintf("keep each choice within %d characters", maxOption))
			}
			if slices.ContainsFunc(options, func(have string) bool { return strings.EqualFold(have, option) }) {
				return f, fieldError("options", fmt.Sprintf("the choice %q is listed twice", option))
			}
			options = append(options, option)
		}
		if len(options) == 0 || len(options) > maxOptions {
			return f, fieldError("options", fmt.Sprintf("list between 1 and %d choices", maxOptions))
		}
	}
	f.Options = options
	return f, nil
}

// oneLine is s without control characters and with single spaces.
func oneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

// NewKey is the key a new field named label gets: its Latin letters and
// digits, or field_1, field_2 where it has none (an Arabic name). A key
// already taken, also by a retired field, gets a number.
func NewKey(label string, taken func(string) bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	base := b.String()
	base = strings.TrimRight(base[:min(len(base), 34)], "_")
	if base == "" || base[0] < 'a' {
		base = strings.TrimRight("field_"+base, "_")
	}
	if base != "field" && !taken(base) {
		return base
	}
	for n := 1; ; n++ {
		if key := fmt.Sprintf("%s_%d", base, n); !taken(key) {
			return key
		}
	}
}
