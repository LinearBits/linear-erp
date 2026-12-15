package entityid

import (
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
)

// idPattern is the shape of every id the platform stores: UUIDs, prefixed
// UUIDs ("sess-<uuid>") and the readable keys of seeded and platform rows
// ("cpn-noor-welcome10", "AED"). It is bounded and free of whitespace, quotes
// and path separators. An id bound to a uuid-typed column that is not a UUID
// fails in PostgreSQL as invalid_text_representation, which maps to 400.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)

// ValidateParam returns the trimmed id, or a 400 when it is empty or not a
// well-formed entity id.
func ValidateParam(field, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", apperr.BadRequest(field + " is required")
	}
	if !idPattern.MatchString(trimmed) {
		return "", apperr.BadRequest(field + " must be a valid entity ID")
	}
	return trimmed, nil
}
