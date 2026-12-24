package authcore

// ResetUserStatusCache lets the external test package drop every cached
// decision, so the next check reads the database.
func ResetUserStatusCache() {
	userStatusDecisionCache = newUserStatusCache()
}
