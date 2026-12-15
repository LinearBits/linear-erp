package types

import "github.com/LinearBits/linear-erp/internal/pkg/phone"

// NormalizePhone is the stored form of a customer phone: its digits, with a
// leading + kept. "+1 (555) 010-3" and "+15550103" are the same phone.
func NormalizePhone(p string) string {
	return phone.Normalize(p)
}
