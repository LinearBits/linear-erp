package entitypolicy

import (
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// lifecycleStatusRule declares how a generic (non-workflow) write may touch
// the status of an entity whose lifecycle is driven by named functions
// (approve, post, launch, dispatch, ...). Every status not listed in free can
// only be set by those functions, so a new status added to a module is
// action-only until someone decides otherwise (fail closed).
type lifecycleStatusRule struct {
	// free lists the statuses a generic create or update may set.
	free map[string]struct{}
	// leavable lists non-free statuses a generic update may still move a
	// record out of (into a free status), e.g. withdrawing a pending request
	// or reworking a rejected one. Statuses in neither set are sealed.
	// leaveTo, when set, limits that move to those free statuses.
	leavable map[string]struct{}
	// leaveTo limits a leavable status to these free targets.
	leaveTo map[string]struct{}
	// sealed lists free statuses that are final once reached.
	sealed map[string]struct{}
	// initial lists extra statuses a generic create may start in.
	initial map[string]struct{}
	// starts, when set, is the only status set a generic create may use.
	// Updates still follow free.
	starts map[string]struct{}
	// lockedHint replaces the generic refusal for a record that is in the
	// keyed status, so the user learns what to do instead.
	lockedHint map[string]string
	// cancellableWhen lets a record in a status no generic write may leave
	// still be cancelled when it holds for the stored record.
	cancellableWhen func(existing map[string]any) bool
	// archiveAnyStatus marks master data (a vendor, a member) that may be archived in
	// any status: archiving only hides it, and a restore brings it back as it was.
	archiveAnyStatus bool
	// removable lists statuses no generic write may set that a generic
	// archive or delete may still take (a closed register may be retired).
	removable map[string]struct{}
	// removalHint replaces the generic archive/delete refusal for a record
	// in the keyed status.
	removalHint map[string]string
	// archivable lists final statuses no generic write may set in which a
	// record may still be archived (hidden), though not deleted: a terminated
	// contract leaves the working list and keeps its history.
	archivable map[string]struct{}
}

func statusSet(values ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(values))
	for _, v := range values {
		out[v] = struct{}{}
	}
	return out
}

// HasLifecycleStatusRule reports whether entity's status is lifecycle-managed.
func HasLifecycleStatusRule(entity string) bool {
	_, ok := lifecycleStatusRules[NormalizeEntity(entity)]
	return ok
}

// CheckGenericStatusChange rejects a generic (non-workflow) create or update
// that sets a lifecycle-managed entity's status to one only its functions may
// set, or moves it out of a sealed status. existing is the stored row (nil on
// create); patch is the client payload. An unchanged, echoed status passes.
func CheckGenericStatusChange(entity string, existing, patch map[string]any) error {
	rule, ok := lifecycleStatusRules[NormalizeEntity(entity)]
	if !ok || patch == nil {
		return nil
	}
	raw, present := patch["status"]
	if !present {
		return nil
	}
	if _, isString := raw.(string); raw != nil && !isString {
		return apperr.BadRequest("status must be a string")
	}
	next := strings.ToLower(strings.TrimSpace(asString(raw)))
	if existing == nil {
		if next == "" {
			// Let the entity's default status apply.
			delete(patch, "status")
			return nil
		}
		if len(rule.starts) > 0 {
			if _, ok := rule.starts[next]; ok {
				return nil
			}
			return apperr.Forbidden("a new record cannot start in status " + next + "; use its workflow action")
		}
		if _, ok := rule.free[next]; ok {
			return nil
		}
		if _, ok := rule.initial[next]; ok {
			return nil
		}
		return apperr.Forbidden("a new record cannot start in status " + next + "; use its workflow action")
	}
	current := strings.ToLower(strings.TrimSpace(asString(existing["status"])))
	if next == current {
		return nil
	}
	_, currentFree := rule.free[current]
	_, currentLeavable := rule.leavable[current]
	_, currentSealed := rule.sealed[current]
	if current != "" && !currentSealed && !currentFree && !currentLeavable && next == "cancelled" &&
		rule.cancellableWhen != nil && rule.cancellableWhen(existing) {
		return nil
	}
	if current != "" && (currentSealed || !currentFree && !currentLeavable) {
		if hint := rule.lockedHint[current]; hint != "" {
			// A conflict, not a 403: the client shows a conflict message as written,
			// and a 403 as "no permission".
			return apperr.Conflict(hint)
		}
		return apperr.Forbidden("status " + current + " cannot be changed by a direct update")
	}
	if _, ok := rule.free[next]; !ok {
		return apperr.Forbidden("status " + next + " can only be set through its workflow action")
	}
	if !currentFree && currentLeavable && len(rule.leaveTo) > 0 {
		if _, ok := rule.leaveTo[next]; !ok {
			return apperr.Forbidden("status " + current + " cannot move to " + next + " by a direct update")
		}
	}
	return nil
}

// CheckGenericDelete rejects a generic delete of a lifecycle entity that a
// workflow action has already moved (approved, posted, paid, ...): only a
// record in a non-sealed status the generic API could set itself may go.
func CheckGenericDelete(entity string, existing map[string]any) error {
	return checkGenericRemoval(entity, existing, "deleted")
}

// CheckGenericArchive rejects archiving a lifecycle record a workflow action
// has already moved, like a delete, unless the entity is master data that may
// be archived in any status.
func CheckGenericArchive(entity string, existing map[string]any) error {
	if rule, ok := lifecycleStatusRules[NormalizeEntity(entity)]; ok {
		if rule.archiveAnyStatus {
			return nil
		}
		current := strings.ToLower(strings.TrimSpace(asString(existing["status"])))
		if _, final := rule.archivable[current]; final {
			return nil
		}
	}
	return checkGenericRemoval(entity, existing, "archived")
}

func checkGenericRemoval(entity string, existing map[string]any, verb string) error {
	rule, ok := lifecycleStatusRules[NormalizeEntity(entity)]
	if !ok || existing == nil {
		return nil
	}
	current := strings.ToLower(strings.TrimSpace(asString(existing["status"])))
	if current == "" {
		return nil
	}
	if _, ok := rule.removable[current]; ok {
		return nil
	}
	_, free := rule.free[current]
	_, sealed := rule.sealed[current]
	if !free || sealed {
		if hint := rule.removalHint[current]; hint != "" {
			return apperr.Conflict(hint)
		}
		// A conflict, not a 403: the client shows it as written instead of "no permission".
		return apperr.Conflict("a record in status " + current + " cannot be " + verb + "; use its workflow action")
	}
	return nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// isCreditNote reports an invoice that is a customer or supplier credit note.
func isCreditNote(existing map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(asString(existing["invoice_type"]))) {
	case "credit_note", "purchase_credit_note":
		return true
	}
	return false
}
