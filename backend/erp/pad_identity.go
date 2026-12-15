package erp

import (
	"strings"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// PadIdentity and PadSessionResolver are aliased to shared/erpcontract.
type (
	PadIdentity        = erpcontract.PadIdentity
	PadSessionResolver = erpcontract.PadSessionResolver
)

// normalizeEmail is the form ERP compares member emails in.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
