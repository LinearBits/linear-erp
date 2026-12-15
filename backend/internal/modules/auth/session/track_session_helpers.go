package session

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func isTrackSessionHeartbeatAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "", "heartbeat", "track_session", "tracksession":
		return true
	default:
		return false
	}
}

func employeeIDMatchingTenant(item map[string]any, tenantID string) string {
	itemTenantID := strings.TrimSpace(conv.AsString(item["tenant_id"]))
	if itemTenantID != "" && itemTenantID != strings.TrimSpace(tenantID) {
		return ""
	}
	id, _ := item["id"].(string)
	return strings.TrimSpace(id)
}
