package redact

import "strings"

// Email returns a redacted email for logging (e.g. "a***@example.com").
// Use in production to avoid logging PII. Returns empty if email is empty.
func Email(email string) string {
	if email == "" {
		return ""
	}
	at := strings.Index(email, "@")
	if at <= 0 {
		return "***"
	}
	local := email[:at]
	domain := email[at:]
	if len(local) <= 2 {
		return "***" + domain
	}
	return string(local[0]) + "***" + domain
}

// Phone returns a redacted phone number for logging (e.g. "+1***4567").
// Shows the first 2 and last 4 characters for context while hiding the rest.
func Phone(phone string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}
	if len(phone) <= 6 {
		return "***"
	}
	return phone[:2] + "***" + phone[len(phone)-4:]
}
