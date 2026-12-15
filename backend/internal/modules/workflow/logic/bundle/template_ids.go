package bundle

import "strings"

// PlatformTemplateID returns the catalog template id for a platform default logic key.
func PlatformTemplateID(logicKey string) string {
	return "platform:" + logicKey
}

// TenantTemplateID returns the template id for a tenant-shared bundle template row.
func TenantTemplateID(id string) string {
	return "tenant:" + id
}

// ParseTenantTemplateID extracts the row id from a tenant template id.
func ParseTenantTemplateID(templateID string) (string, bool) {
	const prefix = "tenant:"
	if !strings.HasPrefix(templateID, prefix) {
		return "", false
	}
	id := strings.TrimPrefix(templateID, prefix)
	if id == "" {
		return "", false
	}
	return id, true
}
