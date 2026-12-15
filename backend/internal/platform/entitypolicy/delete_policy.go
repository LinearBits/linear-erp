package entitypolicy

// DeleteStrategy describes how the generic delete path must handle an entity,
// derived from its registered Behavior. It exists so callers (e.g. the entity
// repository) enforce the archive-not-delete / void-only policy at a single
// chokepoint instead of branching on individual traits and silently
// hard-deleting voidable financial records.
type DeleteStrategy int

const (
	// DeleteHard permanently removes the row (entity has no lifecycle traits).
	DeleteHard DeleteStrategy = iota
	// DeleteSoft sets deleted_at (entity is SoftDeletable).
	DeleteSoft
	// DeleteRejectVoid means the entity is transactional and must be voided,
	// never deleted.
	DeleteRejectVoid
	// DeleteRejectArchive means the entity must be archived, never deleted.
	DeleteRejectArchive
)

// DeleteStrategyFor returns the policy-mandated delete strategy for an entity.
//
// Precedence: voidable transactional entities (sales, invoices, journals,
// payments, purchase orders) must NEVER be hard-deleted, so they take priority.
// Archivable-only entities (customer, tenant, company, taxrule, role) redirect
// to archive. Soft-deletable entities use deleted_at. Everything else may be
// hard-deleted.
func DeleteStrategyFor(entity string) DeleteStrategy {
	b := GetBehavior(entity)
	switch {
	case b.Voidable:
		return DeleteRejectVoid
	case b.Archivable && !b.SoftDeletable:
		return DeleteRejectArchive
	case b.SoftDeletable:
		return DeleteSoft
	default:
		return DeleteHard
	}
}
