package workspacedata

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// leftOutTables are not part of a copy: they hold sign-in material or the
// server's own bookkeeping, and nothing of the business.
var leftOutTables = map[string]string{
	"approval_token_nonces":            "one-time approval links",
	"auth_tokens":                      "sign-in tokens",
	"auth_totp_used_steps":             "sign-in codes",
	"calendly_calendar_oauth_states":   "calendar connections being set up",
	"document_locks":                   "who has a record open right now",
	"event_outbox":                     "messages between parts of the server",
	"event_outbox_dead":                "messages between parts of the server",
	"event_outbox_deliveries":          "messages between parts of the server",
	"gift_card_pins":                   "gift card PINs",
	"http_idempotency_keys":            "repeated requests the server recognises",
	"idempotency_records":              "repeated requests the server recognises",
	"notification_email_outbox":        "emails waiting to be sent",
	"user_sessions":                    "sign-in sessions",
	"webhook_delivery_queue":           "webhook calls waiting to be sent",
	"workspace_exports":                "the list of these copies",
	"plugin_webhook_dead_letters":      "webhook calls that failed",
	"admin_feedback_digest_deliveries": "emails waiting to be sent",
}

var (
	// secretColumn matches the names secrets are stored under, whole words
	// only: "pin_code" and not "pinned".
	secretColumn = regexp.MustCompile(`(^|_)(password|passcode|secret|token|pin|otp|totp|hash|fingerprint|credentials?|nonce|encrypted|enc|salt|verifier|api_key|private_key|signing_key|current_session)(_|$)`)

	// plainColumns match secretColumn and hold no secret.
	plainColumns = map[string]bool{
		"credential_id":         true, // the number printed on an employee's certificate
		"fingerprint_required":  true,
		"is_encrypted":          true,
		"monthly_token_limit":   true,
		"must_change_password":  true,
		"password_last_changed": true,
		"pos_pin_set_at":        true,
		"token_expires_at":      true,
		"token_type":            true,
	}

	// searchTypes are derived from other columns and mean nothing outside the
	// database.
	searchTypes = map[string]bool{"tsvector": true, "vector": true, "public.vector": true}
)

func isSecretColumn(name string) bool {
	name = strings.ToLower(name)
	if plainColumns[name] {
		return false
	}
	return entitypolicy.IsSecretField(name) || secretColumn.MatchString(name)
}

// secretTableColumns are secrets whose column name does not say so.
var secretTableColumns = map[string]bool{
	"workflow_credentials.data": true,
	// A mail can carry the link that changes a booking, for whoever holds it.
	"outbound_emails.html_body":       true,
	"outbound_emails.text_body":       true,
	"outbound_emails.unsubscribe_url": true,
}

// copiedColumns splits the columns of a table into those a copy holds and the
// names of the secrets it leaves out.
func copiedColumns(t table) (kept []column, secrets []string) {
	for _, col := range t.Columns {
		switch {
		case isSecretColumn(col.Name) || secretTableColumns[t.Name+"."+col.Name]:
			secrets = append(secrets, col.Name)
		case searchTypes[strings.TrimSuffix(col.Type, "[]")]:
		default:
			kept = append(kept, col)
		}
	}
	return kept, secrets
}

// removedSecret stands in a copy for a secret found inside a value.
const removedSecret = "[removed]"

// secretWords are parts of the keys secrets are stored under in settings,
// connections and workflow steps, compared without case and separators.
var secretWords = []string{
	"password", "passwd", "passcode", "secret", "token", "apikey", "accesskey", "privatekey", "signingkey",
	"authorization", "credential", "pinhash", "keyhash",
}

func isSecretKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
	for _, word := range secretWords {
		if strings.Contains(key, word) {
			return true
		}
	}
	return key == "pin" || key == "otp"
}

// withoutSecrets returns value with the secrets inside it replaced: a value the
// server sealed, and in JSON the texts stored under a secret's name.
func withoutSecrets(value, columnType string) string {
	if secretbox.IsSealed(value) {
		return removedSecret
	}
	if columnType != "jsonb" && columnType != "json" {
		return value
	}
	dec := json.NewDecoder(strings.NewReader(value))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return removedSecret
	}
	clean, changed := removeSecrets(doc)
	if !changed {
		return value
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(clean); err != nil {
		return removedSecret
	}
	return strings.TrimRight(out.String(), "\n")
}

func removeSecrets(doc any) (any, bool) {
	changed := false
	switch v := doc.(type) {
	case map[string]any:
		for key, child := range v {
			if text, ok := child.(string); ok && text != "" && isSecretKey(key) {
				v[key], changed = removedSecret, true
				continue
			}
			clean, did := removeSecrets(child)
			v[key], changed = clean, changed || did
		}
	case []any:
		for i, child := range v {
			clean, did := removeSecrets(child)
			v[i], changed = clean, changed || did
		}
	case string:
		if secretbox.IsSealed(v) {
			return removedSecret, true
		}
		// Some records keep JSON as text inside JSON (a workflow's flow data).
		if trimmed := strings.TrimSpace(v); strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			if json.Valid([]byte(trimmed)) {
				if clean := withoutSecrets(trimmed, "json"); clean != trimmed {
					return clean, true
				}
			}
		}
	}
	return doc, changed
}
