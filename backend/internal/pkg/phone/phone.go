// Package phone holds the stored form of a phone number, shared by every
// place that writes a customer's phone.
package phone

import "strings"

// Normalize is the stored form of a phone: its digits, with a leading +
// kept. "+1 (555) 010-3" and "+15550103" are the same phone.
func Normalize(phone string) string {
	s := strings.TrimSpace(phone)
	if s == "" {
		return ""
	}
	var b strings.Builder
	if strings.HasPrefix(s, "+") {
		b.WriteByte('+')
	}
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 1 && strings.HasPrefix(s, "+") {
		return ""
	}
	return b.String()
}
