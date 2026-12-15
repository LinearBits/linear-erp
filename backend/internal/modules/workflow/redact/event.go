package redact

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// Record events carry the row as the database returned it, so an ERP event
// holds every column of its record: credential hashes, government ids, bank
// and card numbers. EventPayload is the one place such an event becomes a
// workflow payload; what it drops never reaches a node, a run log, a webhook
// or an email.

// eventSecretKeys are dropped wherever they appear, compared once lower-cased
// with "-", "_" and " " removed.
var eventSecretKeys = map[string]bool{
	"ssn": true, "socialsecuritynumber": true, "socialsecurity": true, "socialinsurancenumber": true,
	"nationalid": true, "nationalidnumber": true, "nationalidentitynumber": true,
	"passportnumber": true, "passportno": true,
	"bankaccount": true, "bankaccountnumber": true, "bankaccountno": true, "iban": true, "routingnumber": true,
	"cardnumber": true, "creditcardnumber": true, "pan": true, "cvc": true, "cvv": true, "cvv2": true,
	"pincode": true, "salt": true, "auth": true,
	// A badge signs a cashier in at the till by itself.
	"badgeid": true,
}

// eventSecretSuffixes drop a key ending in one of them: pos_pin, pos_pin_hash,
// key_hash, card_cvc.
var eventSecretSuffixes = []string{"pin", "pinhash", "keyhash", "cvc", "cvv", "ssn"}

func normalizeKey(key string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(key)))
}

// IsEventSecretKey reports whether an ERP event field must not reach a
// workflow: a credential (IsSecretKey), a stored secret of any entity
// (entitypolicy.SecretFields), a POS badge, a government id, or a bank or
// card number.
func IsEventSecretKey(key string) bool {
	if IsSecretKey(key) || entitypolicy.IsSecretField(strings.ToLower(strings.TrimSpace(key))) {
		return true
	}
	k := normalizeKey(key)
	if eventSecretKeys[k] {
		return true
	}
	for _, suffix := range eventSecretSuffixes {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	return false
}

var employeeCompensation = func() map[string]bool {
	out := make(map[string]bool, len(entitypolicy.EmployeeCompensationFields))
	for _, f := range entitypolicy.EmployeeCompensationFields {
		out[normalizeKey(f)] = true
	}
	return out
}()

// EventPayload returns a copy of an ERP event payload without the fields
// IsEventSecretKey names, at any depth. An employee record (the payload, or a
// nested object, whose entity_type is Employee, or one held under an
// "employee" key) also loses its pay, bank and tax fields
// (entitypolicy.EmployeeCompensationFields): only holders of
// employeecompensation:view may read them, and a workflow's author, steps and
// recipients are not checked for it.
func EventPayload(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	return eventMap(payload, false)
}

func eventMap(m map[string]any, employee bool) map[string]any {
	if !employee {
		for _, k := range []string{"entity_type", "entity_name"} {
			if s, ok := m[k].(string); ok && entitypolicy.NormalizeEntity(s) == "employee" {
				employee = true
				break
			}
		}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		nk := normalizeKey(k)
		if IsEventSecretKey(k) || (employee && employeeCompensation[nk]) {
			continue
		}
		out[k] = eventValue(v, nk == "employee" || nk == "employees")
	}
	return out
}

func eventValue(v any, employee bool) any {
	switch t := v.(type) {
	case map[string]any:
		return eventMap(t, employee)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = eventValue(item, employee)
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(t))
		for i, item := range t {
			out[i] = eventMap(item, employee)
		}
		return out
	default:
		return v
	}
}

// EventPayloadWithoutPay is EventPayload for a consumer that was not checked
// for the pay permissions (employeecompensation, payslip, payrollrun view): it
// also drops pay figures wherever they appear and, inside a payslip or
// payroll-run record, that record's amounts and totals. The rule is the one
// events leave the server by (entitypolicy.OutboundEventPayload), so a
// workflow owner without those grants and an outside webhook see the same.
func EventPayloadWithoutPay(eventType string, payload map[string]any) map[string]any {
	return entitypolicy.OutboundEventPayload(eventType, EventPayload(payload))
}
