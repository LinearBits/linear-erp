package entitypolicy

// SecretFields are stored secrets that never leave the server in an entity
// response: credential hashes, one-time tokens and secret material. Plugin
// entities define their own tables, so names that no core table uses are
// listed too.
var SecretFields = append(append([]string{}, CredentialFields...),
	"pin",
	"pin_code",
	"password_reset_token",
	"password_reset_expires",
	"invitation_token",
	"invitation_expires",
	"secret",
	"secret_key",
	"client_secret",
	"webhook_secret",
	"signing_secret",
	"totp_secret",
	"totp_secret_pending",
	"oidc_client_secret_enc",
	"auth",
	"auth_token",
	"approval_token",
	"token",
	"access_token",
	"refresh_token",
	// user_sessions.session_token is revoked as a JWT when a session ends.
	"session_token",
	"api_key",
	"otp",
	"salt",
	"ssn",
	// An appointment's manage link token reschedules or cancels the booking.
	"manage_token",
)

// IsSecretField reports whether field is one of SecretFields.
func IsSecretField(field string) bool {
	for _, f := range SecretFields {
		if f == field {
			return true
		}
	}
	return false
}

// IsSecretInput reports whether a field of a request holds what a person proves
// who they are or pays with. Requests name these more freely than tables do:
// owner_pos_pin, cash_refund_approval_token, card_number.
func IsSecretInput(field string) bool { return isOutboundSecretKey(field) }

// StripSecretInput removes such fields from a decoded request in place, at any
// depth.
func StripSecretInput(request map[string]any) {
	for name, value := range request {
		if IsSecretInput(name) {
			delete(request, name)
			continue
		}
		stripSecretInputIn(value)
	}
}

func stripSecretInputIn(value any) {
	switch v := value.(type) {
	case map[string]any:
		StripSecretInput(v)
	case []any:
		for _, item := range v {
			stripSecretInputIn(item)
		}
	}
}

// StripSecretFields removes SecretFields from an entity row in place.
func StripSecretFields(row map[string]any) {
	for _, field := range SecretFields {
		delete(row, field)
	}
}

// WithoutSecretFields returns a copy of row without SecretFields, leaving row
// (which may be shared with a repository or cache) untouched.
func WithoutSecretFields(row map[string]any) map[string]any {
	if row == nil {
		return nil
	}
	clean := make(map[string]any, len(row))
	for k, v := range row {
		clean[k] = v
	}
	StripSecretFields(clean)
	return clean
}

// StripSecretFieldsList returns copies of rows without SecretFields, leaving
// the input rows (which may be shared, e.g. cached) untouched. Nil rows are
// dropped.
func StripSecretFieldsList(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		clean := make(map[string]any, len(row))
		for k, v := range row {
			clean[k] = v
		}
		StripSecretFields(clean)
		out = append(out, clean)
	}
	return out
}
