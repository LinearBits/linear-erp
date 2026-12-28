package validation

import (
	"errors"
	"fmt"
	"net/mail"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var (
	validate *validator.Validate
	// EmailRegexp is the canonical email validation pattern shared across the
	// codebase. Prefer the Email() helper for most cases; use this directly only
	// when you need the compiled regexp (e.g. inside a larger regex match).
	EmailRegexp = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	otpRegex    = regexp.MustCompile(`^[0-9]+$`)
)

func init() {
	validate = validator.New(validator.WithRequiredStructEnabled())
	// Return JSON tag names in validation errors instead of Go struct field names.
	validate.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		return name
	})
}

// Map validates a map against a set of tags.
//
// Map (and the crud TagValidator built on it) validate only top-level, scalar
// fields: each tag is a single go-playground rule string applied to one key.
// Nested objects and slices ("dive") are NOT validated here.
func Map(data map[string]any, tags map[string]string) error {
	if len(tags) == 0 {
		return nil
	}

	// Convert tags to map[string]any for validator
	anyTags := make(map[string]any, len(tags))
	for k, v := range tags {
		anyTags[k] = v
	}

	// Numeric comparator tags (gt/gte/lt/lte/numeric/number) inspect the Go KIND of
	// the value: applied to a string, go-playground measures string LENGTH, not
	// numeric magnitude — so `gt=0` on the JSON value "-5" passes (fail-open).
	// Dynamic entity payloads routinely arrive with numbers as JSON strings, so
	// coerce numeric-looking strings to float64 before validating, and reject
	// non-numeric strings outright. (min/max are intentionally left alone — they
	// double as string-length rules and coercing them would change that meaning.)
	var ve Errors
	validateData := data
	copied := false
	for k, tag := range tags {
		if !tagHasNumericComparator(tag) {
			continue
		}
		s, isStr := data[k].(string)
		if !isStr {
			continue
		}
		f, perr := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if perr != nil {
			ve.Add(apperr.Validation(fmt.Sprintf("%s: must be a number", k)))
			continue
		}
		if !copied {
			validateData = make(map[string]any, len(data))
			for dk, dv := range data {
				validateData[dk] = dv
			}
			copied = true
		}
		validateData[k] = f
	}

	errs := validate.ValidateMap(validateData, anyTags)
	if len(errs) > 0 {
		// Map iteration order is randomized; sort field keys so error messages
		// are deterministic and reproducible across calls.
		fields := make([]string, 0, len(errs))
		for field := range errs {
			fields = append(fields, field)
		}
		sort.Strings(fields)

		for _, field := range fields {
			ve.Add(apperr.Validation(fmt.Sprintf("%s: %v", field, errs[field])))
		}
	}
	return ve.ToError()
}

// tagHasNumericComparator reports whether a go-playground tag string contains a
// rule that compares numeric magnitude (and thus fails open on string values).
func tagHasNumericComparator(tag string) bool {
	for _, rule := range strings.Split(tag, ",") {
		name := rule
		if i := strings.IndexByte(rule, '='); i >= 0 {
			name = rule[:i]
		}
		switch strings.TrimSpace(name) {
		case "gt", "gte", "lt", "lte", "numeric", "number":
			return true
		}
	}
	return false
}

func Required(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return apperr.Validation(fmt.Sprintf("%s is required", field))
	}
	return nil
}

func Email(field, value string) error {
	a, err := mail.ParseAddress(value)
	if err != nil {
		return apperr.Validation(fmt.Sprintf("%s must be a valid email address", field))
	}
	// Reject RFC 5322 display-name form (e.g. "John Doe <john@example.com>") —
	// only a bare address is acceptable for storage and sending.
	if a.Name != "" {
		return apperr.Validation(fmt.Sprintf("%s must be a plain email address without a display name", field))
	}
	return nil
}

// PasswordStrength checks that value meets the platform password policy:
// at least 12 characters, at least one uppercase letter, one lowercase letter,
// one digit, and one non-alphanumeric (special) character.
// This is the canonical password policy used by auth handlers and seed validation.
func PasswordStrength(value string) error {
	if len(value) < 12 {
		return apperr.Validation("password must be at least 12 characters")
	}
	// bcrypt rejects inputs over 72 bytes; without this the hash step 500s.
	if len(value) > 72 {
		return apperr.Validation("password must be at most 72 bytes")
	}
	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, ch := range value {
		switch {
		case ch >= 'A' && ch <= 'Z':
			hasUpper = true
		case ch >= 'a' && ch <= 'z':
			hasLower = true
		case ch >= '0' && ch <= '9':
			hasDigit = true
		default:
			hasSpecial = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit || !hasSpecial {
		return apperr.Validation(
			"password must contain at least one uppercase letter, one lowercase letter, one digit, and one special character",
		)
	}
	return nil
}

// OTPCode validates that value is a numeric string of exactly length digits.
// Use length=6 for standard TOTP codes.
func OTPCode(field, value string, length int) error {
	if len(value) != length || !otpRegex.MatchString(value) {
		return apperr.Validation(fmt.Sprintf("%s must be a %d-digit numeric code", field, length))
	}
	return nil
}

type Errors []error

func (ve *Errors) Add(err error) {
	if err != nil {
		*ve = append(*ve, err)
	}
}

func (ve Errors) ToError() error {
	if len(ve) == 0 {
		return nil
	}
	msgs := make([]string, len(ve))
	for i, e := range ve {
		// The joined text is shown to the user: an AppError's Error() carries
		// its "[code] kind:" prefix, so take the message alone.
		var appErr *apperr.AppError
		if errors.As(e, &appErr) {
			msgs[i] = appErr.Message
			continue
		}
		msgs[i] = e.Error()
	}
	return apperr.Validation(strings.Join(msgs, "; "))
}
