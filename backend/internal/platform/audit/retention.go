package audit

// How long audit entries are kept, in days. A workspace may choose its own
// period between the two bounds; the database holds the same ones
// (tenants_audit_retention_days_check and purge_audit_logs).
const (
	// DefaultRetentionDays is seven years, two leap days included.
	DefaultRetentionDays = 2557
	MinRetentionDays     = 365
	MaxRetentionDays     = 36500
)

// EffectiveRetentionDays is the period AUDIT_RETENTION_DAYS gives a workspace
// that chose none.
func EffectiveRetentionDays(configured int) int {
	if configured <= 0 {
		return DefaultRetentionDays
	}
	return max(configured, MinRetentionDays)
}
