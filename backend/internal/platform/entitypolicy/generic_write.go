package entitypolicy

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// PrepareGenericCreate applies the generic-write policy to a client-supplied
// create payload (entity API, bulk create, workflow entity nodes): system
// fields are dropped, managed balances start at zero, and a lifecycle entity
// may only start in one of its initial statuses.
func PrepareGenericCreate(entity string, payload map[string]any) error {
	// A client may name the new record's id (offline queues do), but only an
	// id the record routes accept: "a/b c" could be created and never read,
	// updated or deleted again.
	if raw, ok := payload["id"]; ok && raw != nil {
		id, isString := raw.(string)
		if !isString {
			return apperr.BadRequest("id must be a string")
		}
		if strings.TrimSpace(id) == "" {
			delete(payload, "id")
		} else if _, err := entityid.ValidateParam("id", id); err != nil {
			return err
		}
	}
	StripRestrictedPayloadFields(entity, payload)
	StripProtectedCreateFields(entity, payload)
	if err := checkClientNotification(entity, payload); err != nil {
		return err
	}
	return CheckGenericStatusChange(entity, nil, payload)
}

// checkClientNotification limits the notifications a client writes for a
// colleague (task assigned, mention): every role may, so a viewer could
// otherwise post a "system" message whose action opens another site. A
// client notification is never a system one, and its action is a route or
// path inside the app.
func checkClientNotification(entity string, payload map[string]any) error {
	if NormalizeEntity(entity) != "notification" {
		return nil
	}
	delete(payload, "is_system")
	if t, _ := payload["type"].(string); strings.EqualFold(strings.TrimSpace(t), "system") {
		return apperr.Validation("type system is reserved for notifications the server sends")
	}
	if raw, ok := payload["action_url"]; ok && raw != nil {
		u, _ := raw.(string)
		u = strings.TrimSpace(u)
		if strings.Contains(u, "://") || strings.HasPrefix(u, "//") || strings.HasPrefix(u, `/\`) ||
			strings.HasPrefix(strings.ToLower(u), "javascript:") || strings.HasPrefix(strings.ToLower(u), "data:") {
			return apperr.Validation("action_url must be a page of the app, not another site")
		}
	}
	return nil
}

// PrepareGenericUpdate applies the generic-write policy to a client-supplied
// patch of the stored row existing: system fields are dropped, a lifecycle
// entity's status cannot move, and protected money fields cannot change.
// existing must be read under the same row lock the write runs under (see
// HasStateDependentWriteRules), or a concurrent lifecycle action can land
// between the check and the write.
func PrepareGenericUpdate(entity string, existing, patch map[string]any) error {
	StripRestrictedPayloadFields(entity, patch)
	if err := checkClientNotification(entity, patch); err != nil {
		return err
	}
	if err := CheckGenericStatusChange(entity, existing, patch); err != nil {
		return err
	}
	return CheckProtectedFieldChange(entity, existing, patch)
}

// HasStateDependentWriteRules reports whether the generic-write policy for
// entity depends on the stored row (lifecycle status or protected fields), so
// the row must be locked while the policy is checked and the write applied.
func HasStateDependentWriteRules(entity string) bool {
	key := NormalizeEntity(entity)
	if _, ok := lifecycleStatusRules[key]; ok {
		return true
	}
	return len(protectedFieldRules[key]) > 0
}
