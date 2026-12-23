package audit

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// computeDiff returns a ChangeSet for every field of after that differs from
// before. after is what an update wrote: a patch names only the fields it
// sets, so a stored field it does not name was not touched and is not a
// change. (Listing those as "changed to nothing" copied the whole stored row,
// an employee's pay included, into the log on every edit.) Internal fields
// like updated_at are skipped.
func computeDiff(before, after map[string]any) []ChangeSet {
	skipFields := map[string]bool{
		"updated_at": true,
	}

	var changes []ChangeSet

	for key, newVal := range after {
		if skipFields[key] {
			continue
		}
		oldVal, existed := before[key]
		if !existed || !jsonEqual(oldVal, newVal) {
			changes = append(changes, ChangeSet{
				Field:    key,
				OldValue: oldVal,
				NewValue: newVal,
			})
		}
	}

	return changes
}

// jsonEqual does a deep comparison by marshalling both values to JSON. This
// handles type mismatches between float64/int etc. that arise from
// JSON round-tripping.
func jsonEqual(a, b any) bool {
	aj, err1 := json.Marshal(a)
	bj, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return bytes.Equal(aj, bj)
}

func redactSensitive(data map[string]any) map[string]any {
	if data == nil {
		return nil
	}
	// Key-based redaction first: covers structured sensitive fields (token,
	// password, secret, etc.) regardless of value shape.
	out := logging.RedactMap(data)
	// Value-pattern redaction: audit metadata/diffs carry free-form payloads,
	// so sensitive values stored under benign keys (note, description, value)
	// would otherwise be persisted verbatim. Redact the matched spans only so
	// the surrounding text stays useful for audit review.
	return redactValuePatterns(out).(map[string]any)
}

// RedactEntry protects raw entries at every audit persistence boundary.
func RedactEntry(entry Entry) Entry {
	private := privateFieldsOf(entry.EntityType)
	entry.EntityName = redactPatternsInString(entry.EntityName)
	entry.Metadata = redactPrivateFields(redactSensitive(entry.Metadata), private)
	if entry.Changes != nil {
		changes := make([]ChangeSet, len(entry.Changes))
		for i, change := range entry.Changes {
			changes[i] = ChangeSet{
				Field:    change.Field,
				OldValue: redactSensitive(map[string]any{change.Field: change.OldValue})[change.Field],
				NewValue: redactSensitive(map[string]any{change.Field: change.NewValue})[change.Field],
			}
			if private[strings.ToLower(change.Field)] {
				changes[i].OldValue = redactedUnlessEmpty(changes[i].OldValue)
				changes[i].NewValue = redactedUnlessEmpty(changes[i].NewValue)
			}
		}
		entry.Changes = changes
	}
	return entry
}

// redactedValue stands in the log for a value that is not kept.
const redactedValue = "[redacted]"

// payAmountFields are the figures of a payroll record that tell what a person
// is paid or owes the company.
var payAmountFields = []string{
	"amount", "rate", "max_base", "base_salary", "gross_pay", "net_pay", "taxable_pay", "tax_amount",
	"total_earnings", "total_deductions", "unpaid_leave_deduction", "employer_contributions",
	"benefit_deduction_pre_tax", "benefit_deduction_post_tax", "employer_benefit_contribution",
	"principal", "installment_amount", "outstanding",
}

// privateFieldsByEntity lists, per entity, the fields whose values the audit
// log never keeps. Audit rows are read by roles that may not see pay
// (supervisors, stock managers), and nothing scrubs them per reader, so the
// log records that the field changed, when and by whom, and not the value:
// an employee's pay, bank and government-id fields, a supplier's bank details,
// and the amounts of the payroll records.
var privateFieldsByEntity = map[string]map[string]bool{
	"employee":                fieldSet(entitypolicy.EmployeeCompensationFields),
	"employeedocument":        fieldSet([]string{"id_number"}),
	"vendor":                  fieldSet(entitypolicy.VendorBankFields),
	"salarycomponent":         fieldSet(payAmountFields),
	"employeesalarycomponent": fieldSet(payAmountFields),
	"payslip":                 fieldSet(payAmountFields),
	"payslipline":             fieldSet(payAmountFields),
	"payrollpayitem":          fieldSet(payAmountFields),
	"payrollpaidday":          fieldSet(payAmountFields),
	"payrollpayment":          fieldSet(payAmountFields),
	"employeeloan":            fieldSet(payAmountFields),
	"employeeloanentry":       fieldSet(payAmountFields),
	"finalsettlement":         fieldSet([]string{"month_pay", "day_pay", "total_pay", "total_deductions"}),
	"finalsettlementline":     fieldSet(payAmountFields),
}

func fieldSet(fields []string) map[string]bool {
	out := make(map[string]bool, len(fields))
	for _, f := range fields {
		out[f] = true
	}
	return out
}

// privateFieldsOf returns the fields of entityType the log keeps no value of.
func privateFieldsOf(entityType string) map[string]bool {
	key := strings.ToLower(strings.NewReplacer("_", "", " ", "", "-", "").Replace(strings.TrimSpace(entityType)))
	return privateFieldsByEntity[key]
}

// redactPrivateFields replaces the values of the private fields in data.
func redactPrivateFields(data map[string]any, private map[string]bool) map[string]any {
	if len(private) == 0 || data == nil {
		return data
	}
	for key, value := range data {
		if private[strings.ToLower(key)] {
			data[key] = redactedUnlessEmpty(value)
		}
	}
	return data
}

// redactedUnlessEmpty keeps "nothing was set" readable: an empty value tells
// nobody what someone earns.
func redactedUnlessEmpty(value any) any {
	if value == nil {
		return nil
	}
	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return value
	}
	return redactedValue
}

// auditValuePatterns are regexes for high-risk value shapes that may appear
// inside free-form audit payloads under non-sensitive key names.
var auditValuePatterns = []*regexp.Regexp{
	// SSN: NNN-NN-NNNN
	regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`),
	// IBAN: 2 letters, 2 check digits, 11-30 alphanumerics
	regexp.MustCompile(`\b[A-Z]{2}\d{2}[A-Z0-9]{11,30}\b`),
	// Bearer / JWT shapes: "Bearer <token>" or three base64url segments
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9\-._~+/]+=*`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9\-_]+\.[A-Za-z0-9\-_]+\.[A-Za-z0-9\-_]+\b`),
}

// panCandidate matches a run of 13-19 digits (optionally separated by spaces
// or hyphens) that is a primary account number (PAN) candidate; the match is
// only redacted when the digits pass the Luhn checksum.
var panCandidate = regexp.MustCompile(`\b(?:\d[ -]?){13,19}\b`)

// redactValuePatterns walks an arbitrary JSON-like value and redacts the
// matched spans of any string that looks like a PAN, SSN, IBAN, or bearer/JWT
// token. Only the matched substring is replaced, preserving audit usefulness.
func redactValuePatterns(v any) any {
	switch tv := v.(type) {
	case string:
		return redactPatternsInString(tv)
	case map[string]any:
		for k, val := range tv {
			// A product code is a long digit run that can pass the card
			// checksum (about one EAN-13 in ten does); it is not a card.
			if code, ok := val.(string); ok && productCodeKeys[strings.ToLower(k)] {
				tv[k] = redactTokenPatterns(code)
				continue
			}
			tv[k] = redactValuePatterns(val)
		}
		return tv
	case []any:
		for i := range tv {
			tv[i] = redactValuePatterns(tv[i])
		}
		return tv
	default:
		return v
	}
}

// productCodeKeys are the fields that hold a product code.
var productCodeKeys = map[string]bool{"barcode": true, "sku": true, "gtin": true, "ean": true, "upc": true}

// redactTokenPatterns redacts SSN, IBAN and bearer/JWT shapes.
func redactTokenPatterns(s string) string {
	for _, re := range auditValuePatterns {
		s = re.ReplaceAllString(s, "[redacted]")
	}
	return s
}

func redactPatternsInString(s string) string {
	s = redactTokenPatterns(s)
	s = panCandidate.ReplaceAllStringFunc(s, func(match string) string {
		digits := strings.NewReplacer(" ", "", "-", "").Replace(match)
		if luhnValid(digits) {
			return "[redacted]"
		}
		return match
	})
	return s
}

// luhnValid reports whether the all-digit string passes the Luhn checksum.
func luhnValid(digits string) bool {
	n := len(digits)
	if n < 13 || n > 19 {
		return false
	}
	sum := 0
	double := false
	for i := n - 1; i >= 0; i-- {
		c := digits[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}
