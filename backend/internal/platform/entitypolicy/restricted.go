package entitypolicy

// CredentialFields are credential hashes kept on records; they are never
// written through generic paths nor read out (exports strip them).
// pos_pin_fingerprint is the keyed digest that keeps till PINs unique.
var CredentialFields = []string{"password_hash", "pin_hash", "pos_pin_hash", "pos_pin_fingerprint", "key_hash"}

// StripRestrictedPayloadFields removes system-managed fields from the incoming payload
// before they are written via generic CRUD paths. This prevents Mass Assignment vulnerabilities.
func StripRestrictedPayloadFields(entity string, payload map[string]any) {
	if payload == nil {
		return
	}

	// Globally restricted fields across all entities
	restrictedGlobal := []string{
		"tenant_id", "company_id", "created_at", "updated_at",
		"created_by", "created_by_id", "updated_by", "updated_by_id",
		"deleted_at", "archived", "archived_at", "archived_by_id", "archive_reason",
		"voided_at", "voided_by_id", "void_reason",
		"version", "is_service", "is_verified",
		"last_login_at", "current_session",
	}

	for _, field := range restrictedGlobal {
		delete(payload, field)
	}
	for _, field := range CredentialFields {
		delete(payload, field)
	}
	// Re-linking an employee to another account through a generic write
	// would let the editor PIN-approve as that account; links go through
	// the auth user/employee services.
	if NormalizeEntity(entity) == "employee" {
		delete(payload, "user_id")
	}

	behavior := GetBehavior(entity)
	for _, field := range behavior.RestrictedFields {
		delete(payload, field)
	}
}
